package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	// keptSnapshots は、比べた写しを、フォルダごとに残す数。解析している間や、差分を見ている間に、次の写しを作っても読めるように、1 つ前も残す
	keptSnapshots = 2
	// takeAttempts は、読む間にファイルが変わるか消えたときに、読む回数
	takeAttempts = 3
	// racyTime は、変えた時刻が細かくないファイルシステムで、同じ時刻のまま中身が変わりうる長さ
	racyTime = 2 * time.Second
	tempMode = 0o700
)

// copiedObjects は、command の git に、リポジトリのほかに読ませるオブジェクトの置き場所を渡す、ctx の鍵。
type copiedObjects struct{}

// Worktrees は、作業中のフォルダの中身を、temp の下に git のオブジェクトとして写し、今いるコミットと比べる（DIF-02）。
// 作業中のフォルダ、索引、ブランチ、.git の中は、更新時刻も含めて変えない。
// 写すのは、今いるコミットと違うファイルだけで、Forget か Close まで、フォルダごとに、比べた keptSnapshots 個と、ほかの 1 個を残す。
type Worktrees struct {
	temp string

	mu      sync.Mutex
	folders map[string]*takenFolder
}

// takenFolder は、1 つのフォルダの写し。
type takenFolder struct {
	mu sync.Mutex
	// compared は、Take が返したもので、新しいものを後に置く。
	compared []*takenSnapshot
	// other は、ほかのために最後に写したもので、なければ nil にする。比べたものを押し出さないように、分けて置く。
	other *takenSnapshot
}

type takenSnapshot struct {
	domain.Snapshot

	root string
	seen *worktreeState
	// reading は、読んでいる間に消されないようにする。
	reading sync.RWMutex
}

// NewWorktrees は、写しを temp の下に置く Worktrees を返す。temp は、まだ作っていなくてもよい。
// temp の親は atlas の保存先で、リポジトリの中にあれば、作業中の変更に入れない。
func NewWorktrees(temp string) *Worktrees {
	return &Worktrees{temp: temp, folders: map[string]*takenFolder{}}
}

// Take は、dir があるリポジトリの、今の作業中の中身を写す。前に写したときから変わっていなければ、前の写しを返す。
// まだコミットがなければ domain.ErrBranchNotFound を、読めないファイルがあれば domain.ErrWorktreeUnreadable を包んで返す。
func (w *Worktrees) Take(ctx context.Context, dir string) (domain.Snapshot, error) {
	folder := w.folder(dir)

	folder.mu.Lock()
	defer folder.mu.Unlock()

	taken, err := w.latest(ctx, dir, folder)
	if err != nil {
		return domain.Snapshot{}, err
	}

	folder.keepCompared(taken)

	return taken.Snapshot, nil
}

// ChangesNow は、今の作業中の中身で変わったファイルを、Changes と同じく返す。Take が返した中身は、何度呼んでも消えない。
// 返すエラーは Take と同じ。
func (w *Worktrees) ChangesNow(ctx context.Context, dir string) (domain.Changes, error) {
	folder := w.folder(dir)

	folder.mu.Lock()

	taken, err := w.latest(ctx, dir, folder)
	if err != nil {
		folder.mu.Unlock()

		return domain.Changes{}, err
	}

	folder.keepOther(taken)

	ctx, done := taken.read(ctx)
	defer done()

	folder.mu.Unlock()

	return changesOf(ctx, dir, taken.Head, taken.Tree)
}

// Changes は、taken の Head から Tree までに変わったファイルを返す。BranchChanges と同じく読む。
// taken の中身がもうなければ、domain.ErrWorktreeMoved を包んで返す。
func (w *Worktrees) Changes(ctx context.Context, dir string, taken domain.Snapshot) (domain.Changes, error) {
	ctx, done, err := w.read(ctx, dir, taken.Tree)
	if err != nil {
		return domain.Changes{}, err
	}
	defer done()

	return changesOf(ctx, dir, taken.Head, taken.Tree)
}

// Diff は、Changes のうち、ShownPath が path のファイルの差分を返す。返すエラーは、BranchDiff と Changes と同じ。
func (w *Worktrees) Diff(
	ctx context.Context, dir string, taken domain.Snapshot, path string,
) (domain.FileDiff, error) {
	ctx, done, err := w.read(ctx, dir, taken.Tree)
	if err != nil {
		return domain.FileDiff{}, err
	}
	defer done()

	return diffOfFile(ctx, dir, taken.Head, taken.Tree, path)
}

// Export は、Take が返した Tree を、Export と同じく into に書き出す。中身がもうなければ、domain.ErrWorktreeMoved を包んで返す。
func (w *Worktrees) Export(ctx context.Context, dir, tree, into string) (string, error) {
	ctx, done, err := w.read(ctx, dir, tree)
	if err != nil {
		return "", err
	}
	defer done()

	return Export(ctx, dir, tree, into)
}

// Forget は、dir の写しを消す。読んでいるものがあれば、終わるのを待つ。
func (w *Worktrees) Forget(dir string) {
	folder := w.folder(dir)

	folder.mu.Lock()
	defer folder.mu.Unlock()

	folder.clear()
}

// Close は、すべての写しを消す。
func (w *Worktrees) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()

	for _, folder := range w.folders {
		folder.mu.Lock()
		folder.clear()
		folder.mu.Unlock()
	}
}

func (w *Worktrees) folder(dir string) *takenFolder {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.folders[dir] == nil {
		w.folders[dir] = &takenFolder{}
	}

	return w.folders[dir]
}

// read は、tree の写しを読ませる ctx と、読み終えたら呼ぶものを返す。写しがなくても、今の中身が tree と同じなら、写し直す。
func (w *Worktrees) read(ctx context.Context, dir, tree string) (context.Context, func(), error) {
	folder := w.folder(dir)

	folder.mu.Lock()
	defer folder.mu.Unlock()

	found := folder.find(func(s *takenSnapshot) bool { return s.Tree == tree })
	if found == nil {
		taken, err := w.latest(ctx, dir, folder)
		if err != nil && !errors.Is(err, domain.ErrWorktreeUnreadable) {
			return nil, nil, err
		}

		if err != nil {
			return nil, nil, fmt.Errorf("read working tree: %w", domain.ErrWorktreeMoved)
		}

		if taken.Tree != tree {
			folder.keepOther(taken)

			return nil, nil, fmt.Errorf("read working tree: %w", domain.ErrWorktreeMoved)
		}

		found = taken
	}

	// 読むのは比べた結果のものだけなので、数えるために写したものでも、残す側に移す
	if !slices.Contains(folder.compared, found) {
		folder.keepCompared(found)
	}

	ctx, done := found.read(ctx)

	return ctx, done, nil
}

// read は、takenFolder の mu を持って呼ぶ。s を読ませる ctx と、読み終えたら呼ぶものを返す。
func (s *takenSnapshot) read(ctx context.Context) (context.Context, func()) {
	s.reading.RLock()

	return context.WithValue(ctx, copiedObjects{}, filepath.Join(s.root, objectsFolder)), s.reading.RUnlock
}

// latest は、folder.mu を持って呼ぶ。返したものは、keepCompared か keepOther で folder に残す。
func (w *Worktrees) latest(ctx context.Context, dir string, folder *takenFolder) (*takenSnapshot, error) {
	var err error

	for attempt := range takeAttempts {
		var taken *takenSnapshot
		// 記録を書き続けるプログラムなどで変わり続けるときは、最後に読んだものを使う
		if taken, err = w.copy(ctx, dir, folder, attempt == takeAttempts-1); err == nil {
			return taken, nil
		}

		if ctx.Err() != nil || (!errors.Is(err, domain.ErrWorktreeUnreadable) && !errors.Is(err, errEdited)) {
			break
		}
	}

	return nil, gitError(ctx, "read working tree", err)
}

// copy は、写している間に変わったら、anyway でなければ errEdited を返す。
func (w *Worktrees) copy(ctx context.Context, dir string, folder *takenFolder, anyway bool) (*takenSnapshot, error) {
	own := filepath.Dir(w.temp)

	seen, err := readState(ctx, dir, own)
	if err != nil {
		return nil, err
	}

	if same := folder.find(func(s *takenSnapshot) bool { return s.seen.isSame(seen) }); same != nil {
		return same, nil
	}

	if err = os.MkdirAll(w.temp, tempMode); err != nil {
		return nil, fmt.Errorf("make folder: %w", err)
	}

	root, err := os.MkdirTemp(w.temp, "worktree-*")
	if err != nil {
		return nil, fmt.Errorf("make folder: %w", err)
	}

	taken := &takenSnapshot{root: root, seen: seen}

	if taken.Snapshot, err = seen.copyInto(ctx, root); err != nil {
		return nil, errors.Join(err, os.RemoveAll(root))
	}

	now, err := readState(ctx, dir, own)
	if err == nil && !anyway && !now.looksSame(seen) {
		err = errEdited
	}

	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(root))
	}

	same := folder.find(func(s *takenSnapshot) bool { return s.Snapshot == taken.Snapshot })
	if same == nil {
		return taken, nil
	}

	// 読んでいるものがあるかもしれないので、前の写しを残す
	if err = os.RemoveAll(root); err != nil {
		return nil, fmt.Errorf("remove copy: %w", err)
	}

	same.seen = seen

	return same, nil
}

// takenFolder のメソッドは、どれも f.mu を持って呼ぶ。
func (f *takenFolder) all() []*takenSnapshot {
	if f.other == nil {
		return f.compared
	}

	return append(slices.Clone(f.compared), f.other)
}

// find は、なければ nil を返す。
func (f *takenFolder) find(matches func(*takenSnapshot) bool) *takenSnapshot {
	all := f.all()
	if i := slices.IndexFunc(all, matches); i >= 0 {
		return all[i]
	}

	return nil
}

// keepCompared は、taken を、最後に比べたものとする。
func (f *takenFolder) keepCompared(taken *takenSnapshot) {
	if f.other == taken {
		f.other = nil
	}

	f.compared = append(slices.DeleteFunc(f.compared, func(s *takenSnapshot) bool { return s == taken }), taken)

	for len(f.compared) > keptSnapshots {
		old := f.compared[0]
		f.compared = f.compared[1:]

		old.remove()
	}
}

// keepOther は、taken が比べたものなら、何もしない。
func (f *takenFolder) keepOther(taken *takenSnapshot) {
	if slices.Contains(f.all(), taken) {
		return
	}

	if f.other != nil {
		f.other.remove()
	}

	f.other = taken
}

func (f *takenFolder) clear() {
	for _, s := range f.all() {
		s.remove()
	}

	f.compared, f.other = nil, nil
}

// remove は、読んでいるものがあれば、終わるのを待って消す。
func (s *takenSnapshot) remove() {
	s.reading.Lock()
	defer s.reading.Unlock()

	// 消せずに残っても、次に起動したときに消す
	_ = os.RemoveAll(s.root)
}

// quotePath は、: で区切って並べる変数と、git が 1 行ずつ読む入力で、区切りに見えないように path を書く。
func quotePath(path string) string {
	var b bytes.Buffer

	b.WriteByte('"')

	for _, c := range []byte(path) {
		if c < ' ' || c == '"' || c == '\\' || c >= 0x7f {
			fmt.Fprintf(&b, `\%03o`, c)
		} else {
			b.WriteByte(c)
		}
	}

	b.WriteByte('"')

	return b.String()
}
