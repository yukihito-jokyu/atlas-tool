package git

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// DIF-01。手元と origin のブランチを、1 つの名前につき 1 つ、新しい順に返す。数と日付は、手元を先に使うコミットのもの。
func TestBranches(t *testing.T) {
	t.Parallel()

	remote := newRepository(t)
	gitOutput(t, remote, "branch", "-m", "main")
	importCommits(t, remote, `commit refs/heads/only-origin
committer A <a@example.com> 1700000300 +0000
data 1
x
from refs/heads/main

commit refs/heads/both
committer A <a@example.com> 1700000100 +0000
data 1
x
from refs/heads/main

`)

	dir := filepath.Join(t.TempDir(), "app")
	gitOutput(t, remote, "clone", "-q", remote, dir)
	importCommits(t, dir, `commit refs/heads/both
committer A <a@example.com> 1700000200 +0000
data 1
x
from refs/remotes/origin/both

`)
	gitOutput(t, dir, "tag", "only-tag")

	before := gitFiles(t, dir)
	base := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "main"))

	got, err := Branches(t.Context(), dir, base)
	if err != nil {
		t.Fatal(err)
	}

	first, err := strconv.ParseInt(strings.TrimSpace(gitOutput(t, dir, "log", "-1", "--format=%ct", "main")), 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.Branch{
		{Name: "main", Last: time.Unix(first, 0)},
		{Name: "only-origin", Commits: 1, Last: time.Unix(1_700_000_300, 0)},
		{Name: "both", Commits: 2, Last: time.Unix(1_700_000_200, 0)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Branches() = %+v, want %+v", got, want)
	}

	// 比べる先が見つからなければ、数えずに並べる
	if got, err = Branches(t.Context(), dir, ""); err != nil || len(got) != len(want) || got[2].Commits != 0 {
		t.Errorf("Branches() without a base = %+v, %v, want the same names without counts", got, err)
	}

	if after := gitFiles(t, dir); after != before {
		t.Errorf("the repository changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestBranchesOfARepositoryWithoutCommits(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")

	if got, err := Branches(t.Context(), dir, ""); err != nil || len(got) != 0 {
		t.Errorf("Branches() = %+v, %v, want none", got, err)
	}
}

const tangledBranches = 20

// 一覧の数、CommitsBetween の数、git rev-list --count は、取り込みが入り組んでいても、時計がずれていても、同じになる。
func TestCommitCountsAgreeWithGit(t *testing.T) {
	t.Parallel()

	for seed := range uint64(3) {
		dir := newRepository(t)
		//nolint:gosec // 同じ履歴を作り直せるように、種を決める
		importCommits(t, dir, tangledHistory(rand.New(rand.NewPCG(seed, 0))))

		baseHead := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "b0"))

		got, err := Branches(t.Context(), dir, baseHead)
		if err != nil || len(got) < tangledBranches {
			t.Fatalf("Branches() = %+v, %v, want at least %d", got, err, tangledBranches)
		}

		for _, branch := range got {
			want := strings.TrimSpace(gitOutput(t, dir, "rev-list", "--count", "b0.."+branch.Name))
			head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", branch.Name))

			count, last, err := CommitsBetween(t.Context(), dir, baseHead, head)
			if err != nil || strconv.Itoa(branch.Commits) != want || count != branch.Commits ||
				(count > 0) != last.Equal(branch.Last) {
				t.Errorf("seed %d, b0..%s: %+v in the list, %d until %v, %v between, want %s",
					seed, branch.Name, branch, count, last, err, want)
			}
		}
	}
}

// どんな名前のブランチも、オプション、パス、ほかの書き方と取り違えずに、一覧に出し、その名前でコミットを読める。
func TestBranchesWithConfusingNames(t *testing.T) {
	t.Parallel()

	names := []string{
		"-delete",
		"--all",
		"a/b",
		"a#b",
		"日本語",
		"a&base=main",
		"50%25",
		"a+b",
		"@",
		"refs/heads/main",
		"a　b",
		"'\"$(x)",
	}

	dir := newRepository(t)
	for i, name := range names {
		gitOutput(t, dir, "commit", "-q", "--allow-empty", "-m", strconv.Itoa(i))
		gitOutput(t, dir, "update-ref", "refs/heads/"+name, "HEAD")
	}

	got, err := Branches(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}

	listed := map[string]bool{}
	for _, branch := range got {
		listed[branch.Name] = true
	}

	for _, name := range names {
		want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/heads/"+name))

		if tip, err := BranchTip(t.Context(), dir, name); err != nil || tip != want || !listed[name] {
			t.Errorf("BranchTip(%q) = %q, %v, listed %v, want %q in the list", name, tip, err, listed[name], want)
		}
	}

	// origin だけにある、refs/heads/ で始まる名前も、縮めない
	gitOutput(t, dir, "update-ref", "refs/remotes/origin/refs/heads/x", "HEAD")

	if got, err := Branches(t.Context(), dir, ""); err != nil ||
		!slices.ContainsFunc(got, func(branch domain.Branch) bool { return branch.Name == "refs/heads/x" }) {
		t.Errorf("Branches() = %+v, %v, want refs/heads/x of origin", got, err)
	}

	for _, name := range []string{"HEAD", "a", "../heads/a/b", "a/b~0", "-", "a/b\x00", "a/b\n"} {
		if tip, err := BranchTip(t.Context(), dir, name); err == nil {
			t.Errorf("BranchTip(%q) = %q, want an error", name, tip)
		}
	}
}

// 大文字と小文字を区別しないファイルシステムでは、show-ref が、大文字と小文字だけが違う別のブランチを返す
func TestBranchTipTellsUpperAndLowerCaseApart(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	gitOutput(t, dir, "update-ref", "refs/remotes/origin/feature/Login", want)
	gitOutput(t, dir, "commit", "-q", "--allow-empty", "-m", "work")
	gitOutput(t, dir, "branch", "feature/login")
	gitOutput(t, dir, "branch", "Main")

	if got, err := BranchTip(t.Context(), dir, "feature/Login"); err != nil || got != want {
		t.Errorf("BranchTip() = %q, %v, want %q of origin", got, err, want)
	}

	for _, name := range []string{"FEATURE/login", "feature/*", "feature"} {
		if got, err := BranchTip(t.Context(), dir, name); !errors.Is(err, domain.ErrBranchNotFound) {
			t.Errorf("BranchTip(%s) = %q, %v, want %v", name, got, err, domain.ErrBranchNotFound)
		}
	}
}

// origin の下に注釈付きタグを置く設定でも、ほかのブランチは選べる
func TestBranchesSkipAnnotatedTagsUnderOrigin(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	gitOutput(t, dir, "tag", "-a", "-m", "v1", "v1")
	gitOutput(t, dir, "update-ref", "refs/remotes/origin/tags/v1", "refs/tags/v1")
	gitOutput(t, dir, "update-ref", "refs/remotes/origin/work", "HEAD")

	branches, err := Branches(t.Context(), dir, "")
	if err != nil || slices.ContainsFunc(branches, func(b domain.Branch) bool { return b.Name == "tags/v1" }) ||
		!slices.ContainsFunc(branches, func(b domain.Branch) bool { return b.Name == "work" }) {
		t.Errorf("Branches() = %v, %v, want work without the tag", branches, err)
	}
}

// 2 つのコミットの範囲と同じ名前のファイルがあっても、git がファイルの指定と迷わない
func TestCommitsBetweenWithAFileNamedLikeTheRange(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)
	base := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	gitOutput(t, dir, "commit", "-q", "--allow-empty", "-m", "work")

	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(dir, base+".."+head), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if count, last, err := CommitsBetween(t.Context(), dir, base, head); err != nil || count != 1 || last.IsZero() {
		t.Errorf("CommitsBetween() = %d, %v, %v, want 1 commit with its time", count, last, err)
	}
}

// domain.IsBranchName は、git check-ref-format --branch と同じ名前を受ける
func TestIsBranchNameAgreesWithGit(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)

	for _, name := range []string{
		"main", "feature/pay", "日本語", "a.b", "a-", "a/-b", "@", "a@b", "@/x", "a]", "a{", "HEAD/x", "x/HEAD",
		"release\nnext", "a\tb", "a\x7fb", "a b", "a..b", "a.lock", "a.lock/b", "a/b.lock", ".a", "a/.b", "a.",
		"a/", "/a", "a//b", "a@{b", "@{-1}", "a\\b", "-a", "-", "a~", "a^", "a:", "a?", "a*", "a[", "HEAD", ".", "..",
	} {
		cmd := exec.CommandContext(t.Context(), "git", "check-ref-format", "--branch", name)
		cmd.Dir = dir

		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")

		if got, want := domain.IsBranchName(name), cmd.Run() == nil; got != want {
			t.Errorf("IsBranchName(%q) = %v, git check-ref-format --branch accepts it: %v", name, got, want)
		}
	}
}

// tangledHistory は、ばらばらの所から分かれ、取り込み合い、日時が前後する履歴を、git fast-import の形で返す。
func tangledHistory(random *rand.Rand) string {
	const commits = 60

	var history strings.Builder

	for i := range commits {
		fmt.Fprintf(&history, "commit refs/heads/all\nmark :%d\ncommitter A <a@example.com> %d +0000\ndata 1\nx\n",
			i+1, 1_700_000_000+i*60+random.IntN(600))

		if i > 0 {
			fmt.Fprintf(&history, "from :%d\n", 1+random.IntN(i))
		}

		if i > 1 && random.IntN(3) == 0 {
			fmt.Fprintf(&history, "merge :%d\n", 1+random.IntN(i))
		}

		history.WriteString("\n")
	}

	for i := range tangledBranches {
		fmt.Fprintf(&history, "reset refs/heads/b%d\nfrom :%d\n\n", i, 1+random.IntN(commits))
	}

	return history.String()
}

func importCommits(t *testing.T, dir, stream string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git", "fast-import", "--quiet")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stream)

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
}
