package gosource

import (
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 止めるように頼んでから、子が自分で終わるのを待つ長さ。ふつうはすぐに終わる。
// 子の中の gocommand は、go が割り込みで終わらなければ 5 秒で強く止めるので、それより長くする
const waitAfterStop = 7 * time.Second

// 子のプロセスから、errors.Is で見分けられるように渡すエラー。親と子は同じ実行ファイルなので、番号で渡す
var passedErrors = []error{domain.ErrNoGoMod, domain.ErrNoGo, fs.ErrNotExist}

var errNoResult = errors.New("analysis process ended without a result")

type apartRequest struct {
	Dir   string
	Scope domain.Scope
}

// apartMessage は、子のプロセスが送るもの。進み具合を段階ごとに送り、最後に結果か失敗を 1 つ送る。
type apartMessage struct {
	Progress *domain.Progress
	Analysis *domain.Analysis
	Failure  *apartFailure
}

type apartFailure struct {
	Text  string
	Kinds []int
}

// apartError は、子のプロセスの失敗。文は子のエラーの文のままで、passedErrors に当たるものは errors.Is で見分けられる。
type apartError struct {
	text  string
	kinds []error
}

func (e *apartError) Error() string {
	return e.text
}

func (e *apartError) Unwrap() []error {
	return e.kinds
}

// LoadApart は、LoadWithProgress と同じ解析を、name と args で起動する子のプロセスで動かす。子は ServeApart を動かすものにする。
// go/ssa と vta は ctx を見ないので、同じプロセスで動かすと、止めても計算とメモリが残る。
// 子のプロセスなら、ctx が切れたときに、go list などの孫も含めて止め、メモリも OS に返せる。
func LoadApart(name string, args ...string) func(
	ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
) (*domain.Analysis, error) {
	return func(
		ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
	) (*domain.Analysis, error) {
		// 子が自分で終わらなければ SIGKILL で止めるので、子が作る一時のファイル（go.work、go のビルド）は、親が消す
		temp, err := os.MkdirTemp("", "atlas-apart-")
		if err != nil {
			return nil, fmt.Errorf("start analysis process: %w", err)
		}
		defer os.RemoveAll(temp)

		//nolint:gosec // 動かすのは main.go が渡す atlas 自身で、引数も main.go が決める
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Env = append(cmd.Environ(), "TMPDIR="+temp)
		cmd.Stderr = os.Stderr
		cmd.WaitDelay = waitAfterStop
		separate(cmd)

		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, fmt.Errorf("start analysis process: %w", err)
		}

		// go は別のプロセスグループで動き、子を SIGKILL で止めると残るので、子に go を止めさせる（ServeApart）
		cmd.Cancel = in.Close

		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, fmt.Errorf("start analysis process: %w", err)
		}

		if err = cmd.Start(); err != nil {
			return nil, fmt.Errorf("start analysis process: %w", err)
		}

		analysis, err := exchange(in, out, apartRequest{Dir: dir, Scope: scope}, report)
		in.Close()

		waitErr := cmd.Wait()

		// 自分で終わった子のグループには何も残らず、同じ番号が別のプロセスに使われることがある
		if ctx.Err() != nil && !cmd.ProcessState.Exited() {
			killGroup(cmd)
		}

		switch failure := (*apartError)(nil); {
		case ctx.Err() != nil:
			return nil, fmt.Errorf("analyze packages: %w", ctx.Err())
		case errors.As(err, &failure):
			return nil, err
		case err != nil || waitErr != nil:
			return nil, fmt.Errorf("analysis process: %w", errors.Join(err, waitErr))
		}

		return analysis, nil
	}
}

// ServeApart は、LoadApart が起動した子のプロセスで、in から頼まれた解析をし、進み具合と結果を out に書く。
// in が閉じたら、親の atlas が終わったとして、解析を止めて返る。
func ServeApart(ctx context.Context, in io.Reader, out io.Writer) error {
	var req apartRequest
	if err := gob.NewDecoder(in).Decode(&req); err != nil {
		return fmt.Errorf("read analysis request: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		//nolint:errcheck // 読めなくなったことだけを使う
		io.Copy(io.Discard, in)

		// 解析を終えて返った後なら、止めるものがない
		if ctx.Err() != nil {
			return
		}

		// 止める前に調べ、go が終わった後に残るコンパイラも止める。先に go を止めると、ctx が切れる前に、ほかの go を動かす
		groups := childGroups(ctx)

		cancel()
		killGroups(groups)
	}()

	// 止めた後も、裏に残った段階が進み具合を知らせることがあるので、書くのを 1 つずつにする
	var mu sync.Mutex

	enc := gob.NewEncoder(out)
	send := func(m apartMessage) error {
		mu.Lock()
		defer mu.Unlock()

		if err := enc.Encode(m); err != nil {
			return fmt.Errorf("write analysis result: %w", err)
		}

		return nil
	}

	analysis, err := LoadWithProgress(ctx, req.Dir, req.Scope, func(p domain.Progress) {
		//nolint:errcheck // 書けないのは親が終わったときで、そのときは ctx も切れる
		send(apartMessage{Progress: &p})
	})
	if err != nil {
		return send(apartMessage{Failure: newApartFailure(err)})
	}

	return send(apartMessage{Analysis: analysis})
}

// 頼んだ後も入力は閉じずに残す。子は、入力が閉じると、atlas が終わったとして止まる
func exchange(
	in io.Writer, out io.Reader, req apartRequest, report func(domain.Progress),
) (*domain.Analysis, error) {
	if err := gob.NewEncoder(in).Encode(req); err != nil {
		return nil, fmt.Errorf("send analysis request: %w", err)
	}

	dec := gob.NewDecoder(out)

	for {
		var m apartMessage
		if err := dec.Decode(&m); err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errNoResult
			}

			return nil, fmt.Errorf("read analysis result: %w", err)
		}

		switch {
		case m.Failure != nil:
			return nil, m.Failure.err()
		case m.Analysis != nil:
			return m.Analysis, nil
		case m.Progress != nil:
			report(*m.Progress)
		}
	}
}

func newApartFailure(err error) *apartFailure {
	failure := &apartFailure{Text: err.Error()}

	for i, passed := range passedErrors {
		if errors.Is(err, passed) {
			failure.Kinds = append(failure.Kinds, i)
		}
	}

	return failure
}

func (f *apartFailure) err() error {
	e := &apartError{text: f.Text}

	for _, i := range f.Kinds {
		if i >= 0 && i < len(passedErrors) {
			e.kinds = append(e.kinds, passedErrors[i])
		}
	}

	return e
}
