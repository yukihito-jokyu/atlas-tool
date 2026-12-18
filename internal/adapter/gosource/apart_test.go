package gosource

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/gob"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	serveApartArg = "serve-apart"
	// stuckApartArg の子は、孫のプロセスを起動し、つながりを調べる段階に入ったと知らせて、止められるまで終わらない
	stuckApartArg = "stuck-apart"
	sleepArg      = "sleep"
)

// LoadApart の子のプロセスには、このテストの実行ファイルを使う。
func TestMain(m *testing.M) {
	var arg string
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}

	var err error

	switch arg {
	case serveApartArg:
		err = ServeApart(context.Background(), os.Stdin, os.Stdout)
	case stuckApartArg:
		err = serveStuck()
	case sleepArg:
		// select {} は、ほかに動く goroutine がないと、終わらせられる
		time.Sleep(time.Hour)
	default:
		m.Run()

		return
	}

	if err != nil {
		os.Exit(1)
	}
}

// ANA-20。子のプロセスで解析しても、同じ結果と進み具合を返す。
func TestLoadApartReturnsTheSameAnalysis(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "..", "testdata", "sample")

	var wantStages, gotStages []domain.Progress

	want, err := LoadWithProgress(t.Context(), dir, nil, func(p domain.Progress) { wantStages = append(wantStages, p) })
	if err != nil {
		t.Fatal(err)
	}

	got, err := LoadApart(os.Args[0], serveApartArg)(t.Context(), dir, nil, func(p domain.Progress) {
		gotStages = append(gotStages, p)
	})
	if err != nil {
		t.Fatal(err)
	}

	// 空の一覧は gob で nil になるので、同じく gob を通したものと比べる
	if !reflect.DeepEqual(got, throughGob(t, want)) {
		t.Error("LoadApart() differs from LoadWithProgress()")
	}

	if !reflect.DeepEqual(gotStages, wantStages) {
		t.Errorf("LoadApart() reported %+v, want %+v", gotStages, wantStages)
	}
}

// ANA-13。子のプロセスの失敗も、理由を見分けられる。
func TestLoadApartPassesTheReasons(t *testing.T) {
	t.Parallel()

	load := LoadApart(os.Args[0], serveApartArg)

	for _, tt := range []struct {
		dir  string
		want error
	}{
		{t.TempDir(), domain.ErrNoGoMod},
		{filepath.Join(t.TempDir(), "missing"), fs.ErrNotExist},
	} {
		if _, err := load(t.Context(), tt.dir, nil, func(domain.Progress) {}); !errors.Is(err, tt.want) {
			t.Errorf("LoadApart(%s) error = %v, want %v", tt.dir, err, tt.want)
		}
	}
}

// ANA-20。つながりを調べる段階で止めると、その段階が終わるのを待たずに、子と孫のプロセスを止めて返る。
func TestLoadApartStopsTheProcessWhenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	mark := rand.Text()
	report := func(p domain.Progress) {
		if p.Stage == domain.StageTraceCalls {
			cancel()
		}
	}

	done := make(chan error, 1)

	go func() {
		_, err := LoadApart(os.Args[0], stuckApartArg, mark)(ctx, t.TempDir(), nil, report)
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("LoadApart() error = %v, want %v", err, context.Canceled)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("LoadApart() did not return after being stopped")
	}

	out, err := exec.CommandContext(t.Context(), "ps", "-A", "-o", "command=").Output()
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(out), mark) {
		t.Error("the analysis processes are left after being stopped")
	}
}

func throughGob(t *testing.T, analysis *domain.Analysis) *domain.Analysis {
	t.Helper()

	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(analysis); err != nil {
		t.Fatal(err)
	}

	var decoded domain.Analysis
	if err := gob.NewDecoder(&b).Decode(&decoded); err != nil {
		t.Fatal(err)
	}

	return &decoded
}

func serveStuck() error {
	var req apartRequest
	if err := gob.NewDecoder(os.Stdin).Decode(&req); err != nil {
		return fmt.Errorf("read request: %w", err)
	}

	//nolint:gosec // このテストの実行ファイルを、同じ印を付けて起動する
	if err := exec.Command(os.Args[0], append([]string{sleepArg}, os.Args[2:]...)...).Start(); err != nil {
		return fmt.Errorf("start sleeping process: %w", err)
	}

	tracing := apartMessage{Progress: &domain.Progress{Stage: domain.StageTraceCalls}}
	if err := gob.NewEncoder(os.Stdout).Encode(tracing); err != nil {
		return fmt.Errorf("write progress: %w", err)
	}

	time.Sleep(time.Hour)

	return nil
}
