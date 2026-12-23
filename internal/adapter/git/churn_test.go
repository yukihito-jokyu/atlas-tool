package git

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

func TestChangeCountsOfEachPeriod(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")

	for i, days := range []int{400, 200, 100, 60, 10} {
		file := "hot.go"
		if days == 100 {
			file = "cold.go"
		}

		writeFile(t, filepath.Join(dir, file), strings.Repeat("// change\n", i+1))
		commitAt(t, dir, now.AddDate(0, 0, -days))
	}

	cases := map[domain.ChurnPeriod]map[string]int{
		domain.Churn30Days: {"hot.go": 1},
		domain.Churn90Days: {"hot.go": 2},
		domain.Churn1Year:  {"hot.go": 3, "cold.go": 1},
	}
	for period, want := range cases {
		if got := countsSince(t, dir, period.Since(now)); !maps.Equal(got, want) {
			t.Errorf("ChangeCounts(%s) = %v, want %v", period, got, want)
		}
	}
}

// 期間の始まりが秒の途中なら、その秒の初めに作ったコミットは期間の前にある。
func TestChangeCountsFromTheMiddleOfASecond(t *testing.T) {
	t.Parallel()

	made := time.Now().AddDate(0, 0, -1).Truncate(time.Second)
	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, made)

	if got, want := countsSince(t, dir, made), map[string]int{"a.go": 1}; !maps.Equal(got, want) {
		t.Errorf("ChangeCounts(made) = %v, want %v", got, want)
	}

	if got := countsSince(t, dir, made.Add(time.Nanosecond)); len(got) != 0 {
		t.Errorf("ChangeCounts(made + 1ns) = %v, want none", got)
	}
}

func TestChangeCountsFollowRenames(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")

	body := strings.Repeat("func f() {}\n", 20)
	writeFile(t, filepath.Join(dir, "old.go"), "package a\n"+body)
	commitAt(t, dir, now.AddDate(0, 0, -10))
	writeFile(t, filepath.Join(dir, "old.go"), "package a\n"+body+"// one\n")
	commitAt(t, dir, now.AddDate(0, 0, -9))
	gitOutput(t, dir, "mv", "old.go", "mid.go")
	commitAt(t, dir, now.AddDate(0, 0, -8))
	gitOutput(t, dir, "mv", "mid.go", "new.go")
	writeFile(t, filepath.Join(dir, "new.go"), "package a\n"+body+"// one\n// two\n")
	commitAt(t, dir, now.AddDate(0, 0, -7))
	// 前の名前で作り直したファイルは、別のファイルとして数える
	writeFile(t, filepath.Join(dir, "old.go"), "package b\n")
	commitAt(t, dir, now.AddDate(0, 0, -6))

	want := map[string]int{"new.go": 4, "old.go": 1}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

// 名前を変えたブランチと、前の名前のまま変えたブランチを、どちらへマージしても、前の名前の分を数える。
func TestChangeCountsFollowRenamesOnAnotherBranch(t *testing.T) {
	t.Parallel()

	for _, into := range []string{"main", "side"} {
		t.Run("into "+into, func(t *testing.T) {
			t.Parallel()

			now := time.Now()
			dir := t.TempDir()
			body := strings.Repeat("func f() {}\n", 20)

			gitOutput(t, dir, "init", "-q", "-b", "main")
			writeFile(t, filepath.Join(dir, "old.go"), "package a\n"+body)
			commitAt(t, dir, now.AddDate(0, 0, -5))
			gitOutput(t, dir, "branch", "side")
			writeFile(t, filepath.Join(dir, "old.go"), "package a\n"+body+"// main\n")
			commitAt(t, dir, now.AddDate(0, 0, -4))
			gitOutput(t, dir, "switch", "-q", "side")
			gitOutput(t, dir, "mv", "old.go", "new.go")
			commitAt(t, dir, now.AddDate(0, 0, -3))

			other := map[string]string{"main": "side", "side": "main"}[into]
			gitOutput(t, dir, "switch", "-q", into)
			gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", other)
			commitAt(t, dir, now.AddDate(0, 0, -2))

			want := map[string]int{"new.go": 3}
			if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
				t.Errorf("ChangeCounts() = %v, want %v", got, want)
			}
		})
	}
}

// 2 つのブランチで同じように変えたファイルも、それぞれのブランチのコミットを数える。
func TestChangeCountsOfTheSameChangeOnTwoBranches(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		base   map[string]string
		change func(t *testing.T, dir string)
		want   map[string]int
	}{
		"rename": {
			base: map[string]string{"old.go": "package a\n"},
			change: func(t *testing.T, dir string) {
				t.Helper()
				gitOutput(t, dir, "mv", "old.go", "new.go")
			},
			want: map[string]int{"new.go": 3},
		},
		"addition": {
			base: map[string]string{"go.mod": "module example.com/a\n"},
			change: func(t *testing.T, dir string) {
				t.Helper()
				writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
			},
			want: map[string]int{"go.mod": 1, "a.go": 2},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			now := time.Now()
			dir := t.TempDir()

			gitOutput(t, dir, "init", "-q", "-b", "main")

			for file, body := range c.base {
				writeFile(t, filepath.Join(dir, file), body)
			}

			commitAt(t, dir, now.AddDate(0, 0, -5))
			gitOutput(t, dir, "branch", "side")
			c.change(t, dir)
			commitAt(t, dir, now.AddDate(0, 0, -4))
			gitOutput(t, dir, "switch", "-q", "side")
			c.change(t, dir)
			commitAt(t, dir, now.AddDate(0, 0, -3))
			gitOutput(t, dir, "switch", "-q", "main")
			gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
			commitAt(t, dir, now.AddDate(0, 0, -2))

			if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, c.want) {
				t.Errorf("ChangeCounts() = %v, want %v", got, c.want)
			}
		})
	}
}

// ブランチで前の名前のファイルを作り直してマージしても、作り直す前のコミットは、作り直したファイルに数えない。
func TestChangeCountsOfAFileMadeAgainOnABranch(t *testing.T) {
	t.Parallel()

	body := strings.Repeat("func f() {}\n", 20)

	cases := map[string]struct {
		remove func(t *testing.T, dir string)
		want   map[string]int
	}{
		"rename": {
			remove: func(t *testing.T, dir string) {
				t.Helper()
				gitOutput(t, dir, "mv", "old.go", "new.go")
			},
			want: map[string]int{"new.go": 3, "old.go": 1},
		},
		"delete": {
			remove: func(t *testing.T, dir string) {
				t.Helper()
				gitOutput(t, dir, "rm", "-q", "old.go")
			},
			want: map[string]int{"old.go": 1},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			now := time.Now()
			dir := t.TempDir()

			gitOutput(t, dir, "init", "-q", "-b", "main")
			writeFile(t, filepath.Join(dir, "old.go"), "package a\n"+body)
			commitAt(t, dir, now.AddDate(0, 0, -10))
			writeFile(t, filepath.Join(dir, "old.go"), "package a\n"+body+"// edit\n")
			commitAt(t, dir, now.AddDate(0, 0, -9))
			gitOutput(t, dir, "switch", "-q", "-c", "side")
			c.remove(t, dir)
			commitAt(t, dir, now.AddDate(0, 0, -8))
			writeFile(t, filepath.Join(dir, "old.go"), "package b\n")
			commitAt(t, dir, now.AddDate(0, 0, -7))
			gitOutput(t, dir, "switch", "-q", "main")
			gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
			commitAt(t, dir, now.AddDate(0, 0, -6))

			if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, c.want) {
				t.Errorf("ChangeCounts() = %v, want %v", got, c.want)
			}
		})
	}
}

// 別のブランチで名前を変えたファイルは、マージの後に前の名前でファイルを足しても、マージの前に前の名前で変えた分を数える。
func TestChangeCountsOfANameUsedAgainAfterAMergedRename(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()
	body := strings.Repeat("func f() {}\n", 20)

	gitOutput(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "old.go"), "package a\n"+body)
	commitAt(t, dir, now.AddDate(0, 0, -10))
	gitOutput(t, dir, "branch", "side")
	writeFile(t, filepath.Join(dir, "old.go"), "package a\n"+body+"// main\n")
	commitAt(t, dir, now.AddDate(0, 0, -9))
	gitOutput(t, dir, "switch", "-q", "side")
	gitOutput(t, dir, "mv", "old.go", "new.go")
	commitAt(t, dir, now.AddDate(0, 0, -8))
	gitOutput(t, dir, "switch", "-q", "main")
	gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	commitAt(t, dir, now.AddDate(0, 0, -7))
	writeFile(t, filepath.Join(dir, "old.go"), "package b\n")
	commitAt(t, dir, now.AddDate(0, 0, -6))

	want := map[string]int{"new.go": 3, "old.go": 1}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

// 同じ前の名前から、時期を変えて別の名前に変えた 2 つのファイルを、それぞれ数える。
func TestChangeCountsOfTwoFilesRenamedFromTheSameName(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()
	first := "package a\n" + strings.Repeat("func first() {}\n", 20)
	second := "package b\n" + strings.Repeat("func second() {}\n", 20)

	gitOutput(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "old.go"), first)
	commitAt(t, dir, now.AddDate(0, 0, -20))
	gitOutput(t, dir, "mv", "old.go", "first.go")
	commitAt(t, dir, now.AddDate(0, 0, -19))
	writeFile(t, filepath.Join(dir, "old.go"), second)
	commitAt(t, dir, now.AddDate(0, 0, -10))
	gitOutput(t, dir, "branch", "side")
	writeFile(t, filepath.Join(dir, "old.go"), second+"// main\n")
	commitAt(t, dir, now.AddDate(0, 0, -9))
	gitOutput(t, dir, "switch", "-q", "side")
	gitOutput(t, dir, "mv", "old.go", "second.go")
	commitAt(t, dir, now.AddDate(0, 0, -8))
	gitOutput(t, dir, "switch", "-q", "main")
	gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	commitAt(t, dir, now.AddDate(0, 0, -7))

	want := map[string]int{"first.go": 2, "second.go": 3}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

// ブランチで変えて元に戻したファイルも、そのブランチのコミットを数える。マージの結果は、もう片方のブランチと同じになる。
func TestChangeCountsOfAChangeUndoneOnABranch(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()

	gitOutput(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -10))
	gitOutput(t, dir, "branch", "side")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n\n// main\n")
	commitAt(t, dir, now.AddDate(0, 0, -9))
	gitOutput(t, dir, "switch", "-q", "side")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n\n// side\n")
	commitAt(t, dir, now.AddDate(0, 0, -8))
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -7))
	gitOutput(t, dir, "switch", "-q", "main")
	gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	commitAt(t, dir, now.AddDate(0, 0, -6))

	want := map[string]int{"a.go": 4}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

// 期間の前からあるファイルと同じファイルを、期間の中でブランチに足してマージしても、ブランチのコミットを数える。
func TestChangeCountsOfAFileAddedOnABranchAsItIsBeforeThePeriod(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()

	gitOutput(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/a\n")
	commitAt(t, dir, now.AddDate(0, 0, -60))
	gitOutput(t, dir, "branch", "side")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -50))
	gitOutput(t, dir, "switch", "-q", "side")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -10))
	gitOutput(t, dir, "switch", "-q", "main")
	gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	commitAt(t, dir, now.AddDate(0, 0, -5))

	want := map[string]int{"a.go": 1}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

// 期間より古い日付のコミットの先にある、期間の中のコミットも数える。古い日付のコミットは数えない（#227）。
func TestChangeCountsBehindAnOlderDate(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")

	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -400))
	writeFile(t, filepath.Join(dir, "store.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -10))
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n// old\n")
	commitAt(t, dir, now.AddDate(0, 0, -100))
	writeFile(t, filepath.Join(dir, "b.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -5))

	want := map[string]int{"store.go": 1, "b.go": 1}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

// 期間の中で変えたファイルを、期間より古い日付のコミットで名前を変えても、今のパスで数える。
func TestChangeCountsFollowRenamesInAnOlderDate(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")

	body := "package a\n" + strings.Repeat("func f() {}\n", 20)
	writeFile(t, filepath.Join(dir, "old.go"), body)
	commitAt(t, dir, now.AddDate(0, 0, -400))
	writeFile(t, filepath.Join(dir, "old.go"), body+"// one\n")
	commitAt(t, dir, now.AddDate(0, 0, -10))
	gitOutput(t, dir, "mv", "old.go", "new.go")
	commitAt(t, dir, now.AddDate(0, 0, -100))
	writeFile(t, filepath.Join(dir, "new.go"), body+"// one\n// two\n")
	commitAt(t, dir, now.AddDate(0, 0, -5))

	want := map[string]int{"new.go": 2}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

// 期間の前に別のブランチで名前を変えたファイルは、期間より古い日付のマージがそのブランチと同じ中身でも、期間の中で前の名前で変えた分を数える。
func TestChangeCountsFollowRenamesOnABranchBeforeThePeriod(t *testing.T) {
	t.Parallel()

	for _, into := range []string{"main", "side"} {
		t.Run("into "+into, func(t *testing.T) {
			t.Parallel()

			now := time.Now()
			dir := t.TempDir()
			body := "package a\n" + strings.Repeat("func f() {}\n", 20)

			gitOutput(t, dir, "init", "-q", "-b", "main")
			writeFile(t, filepath.Join(dir, "old.go"), body)
			commitAt(t, dir, now.AddDate(0, 0, -400))
			gitOutput(t, dir, "switch", "-q", "-c", "side")
			gitOutput(t, dir, "mv", "old.go", "new.go")
			commitAt(t, dir, now.AddDate(0, 0, -300))
			gitOutput(t, dir, "switch", "-q", "main")
			writeFile(t, filepath.Join(dir, "old.go"), body+"// edit\n")
			commitAt(t, dir, now.AddDate(0, 0, -10))
			writeFile(t, filepath.Join(dir, "old.go"), body)
			commitAt(t, dir, now.AddDate(0, 0, -9))

			other := map[string]string{"main": "side", "side": "main"}[into]
			gitOutput(t, dir, "switch", "-q", into)
			gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", other)
			commitAt(t, dir, now.AddDate(0, 0, -200))

			want := map[string]int{"new.go": 2}
			if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
				t.Errorf("ChangeCounts() = %v, want %v", got, want)
			}
		})
	}
}

// 期間の中のコミットがマージだけなら、数えるコミットがないので、差分を読まない。
func TestChangeCountsOfOnlyAMergeInThePeriodReadNoDiffs(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()

	gitOutput(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -400))
	gitOutput(t, dir, "switch", "-q", "-c", "side")
	writeFile(t, filepath.Join(dir, "b.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -300))
	gitOutput(t, dir, "switch", "-q", "main")
	writeFile(t, filepath.Join(dir, "c.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -200))
	gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	commitAt(t, dir, now.AddDate(0, 0, -5))
	writeFile(t, filepath.Join(dir, "d.go"), "package a\n")
	commitAt(t, dir, now.AddDate(0, 0, -100))

	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)

	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); len(got) != 0 {
		t.Errorf("ChangeCounts() = %v, want empty", got)
	}

	ran, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(ran), "diff-tree") {
		t.Errorf("ChangeCounts() read diffs with no commits to count:\n%s", ran)
	}
}

// 消したファイルと似た中身のファイルを、別のコミットで足したら、関係のないブランチとマージして名前の変更に見えても、つながない。
func TestChangeCountsOfAFileAddedAfterADeleteAcrossAMerge(t *testing.T) {
	t.Parallel()

	for _, into := range []string{"main", "side"} {
		t.Run("into "+into, func(t *testing.T) {
			t.Parallel()

			now := time.Now()
			dir := t.TempDir()
			body := "package a\n" + strings.Repeat("func f() {}\n", 20)

			gitOutput(t, dir, "init", "-q", "-b", "main")
			writeFile(t, filepath.Join(dir, "a.go"), body)
			commitAt(t, dir, now.AddDate(0, 0, -400))
			gitOutput(t, dir, "branch", "side")
			writeFile(t, filepath.Join(dir, "a.go"), body+"// edit\n")
			commitAt(t, dir, now.AddDate(0, 0, -10))
			gitOutput(t, dir, "rm", "-q", "a.go")
			commitAt(t, dir, now.AddDate(0, 0, -9))
			writeFile(t, filepath.Join(dir, "b.go"), body+"// edit\n")
			commitAt(t, dir, now.AddDate(0, 0, -8))

			gitOutput(t, dir, "switch", "-q", "side")
			writeFile(t, filepath.Join(dir, "c.go"), "package a\n")
			commitAt(t, dir, now.AddDate(0, 0, -7))

			other := map[string]string{"main": "side", "side": "main"}[into]
			gitOutput(t, dir, "switch", "-q", into)
			gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", other)
			commitAt(t, dir, now.AddDate(0, 0, -5))

			want := map[string]int{"b.go": 1, "c.go": 1}
			if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
				t.Errorf("ChangeCounts() = %v, want %v", got, want)
			}
		})
	}
}

// 今より後の日付のコミットは、数えず、その子孫の差分も読まない。
func TestChangeCountsSkipCommitsInTheFuture(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()

	gitOutput(t, dir, "init", "-q")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, now.AddDate(1, 0, 0))
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n// old\n")
	commitAt(t, dir, now.AddDate(0, 0, -400))

	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)

	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); len(got) != 0 {
		t.Errorf("ChangeCounts() = %v, want empty", got)
	}

	ran, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(ran), "diff-tree") {
		t.Errorf("ChangeCounts() read diffs with no commits to count:\n%s", ran)
	}
}

// 始まりがゼロ値か、1970 年より前か、1970 年代の初めなら、すべてのコミットを数える。
func TestChangeCountsSinceTheBeginning(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	commitAt(t, dir, time.Now().AddDate(0, 0, -60))

	for _, since := range []time.Time{{}, time.Date(1960, time.January, 1, 0, 0, 0, 0, time.UTC), time.Unix(1, 0)} {
		if got, want := countsSince(t, dir, since), map[string]int{"a.go": 1}; !maps.Equal(got, want) {
			t.Errorf("ChangeCounts(%v) = %v, want %v", since, got, want)
		}
	}
}

func TestChangeCountsSkipMergeCommits(t *testing.T) {
	t.Parallel()

	now := time.Now()
	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	writeFile(t, filepath.Join(dir, "b.go"), "package b\n")
	commitAt(t, dir, now.AddDate(0, 0, -5))
	gitOutput(t, dir, "switch", "-q", "-c", "side")
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n\n// side\n")
	commitAt(t, dir, now.AddDate(0, 0, -4))
	gitOutput(t, dir, "switch", "-q", "main")
	writeFile(t, filepath.Join(dir, "b.go"), "package b\n\n// main\n")
	commitAt(t, dir, now.AddDate(0, 0, -3))
	gitOutput(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	// マージで変えたファイルも、マージの分は数えない
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n\n// side\n// merged\n")
	commitAt(t, dir, now.AddDate(0, 0, -2))

	if parents := strings.Fields(gitOutput(t, dir, "log", "-1", "--format=%P")); len(parents) != 2 {
		t.Fatalf("HEAD has parents %v, want a merge", parents)
	}

	want := map[string]int{"a.go": 2, "b.go": 2}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

func TestChangeCountsOfASubfolderCountPathsFromIt(t *testing.T) {
	t.Parallel()

	dir := newRepository(t)

	want := map[string]int{"sub.go": 1}
	if got := countsSince(t, filepath.Join(dir, "sub"), time.Now().AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}
}

func TestChangeCountsIgnoreTheSettingsOfTheUser(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")

	writeFile(t, filepath.Join(dir, "old1.go"), strings.Repeat("one\n", 30))
	writeFile(t, filepath.Join(dir, "old2.go"), strings.Repeat("two\n", 30))
	commitAt(t, dir, now.AddDate(0, 0, -3))
	// 中身も変えると、git は名前を変えたかを、数を限って探す
	gitOutput(t, dir, "rm", "-q", "old1.go", "old2.go")
	writeFile(t, filepath.Join(dir, "new1.go"), strings.Repeat("one\n", 31))
	writeFile(t, filepath.Join(dir, "new2.go"), strings.Repeat("two\n", 31))
	commitAt(t, dir, now.AddDate(0, 0, -2))

	ran := filepath.Join(t.TempDir(), "ran")
	program := filepath.Join(t.TempDir(), "program")
	writeFile(t, program, "#!/bin/sh\necho ran >> '"+ran+"'\n")

	if err := os.Chmod(program, 0o700); err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), hostileConfig(program, filepath.Join(home, "order"))+
		"[log]\n\tshowRoot = false\n\tfollow = true\n\tshowSignature = true\n[gpg]\n\tprogram = "+program+"\n")
	writeFile(t, filepath.Join(dir, ".gitattributes"), "*.go diff=drv filter=drv\n")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_EXTERNAL_DIFF", program)

	files := gitFiles(t, dir)

	want := map[string]int{"new1.go": 2, "new2.go": 2}
	if got := countsSince(t, dir, now.AddDate(0, 0, -30)); !maps.Equal(got, want) {
		t.Errorf("ChangeCounts() = %v, want %v", got, want)
	}

	if after := gitFiles(t, dir); after != files {
		t.Errorf(".git changed\nbefore:\n%s\nafter:\n%s", files, after)
	}

	if _, err := os.Stat(ran); err == nil {
		t.Error("ChangeCounts() ran a program of the settings")
	}
}

// コミットがまだないリポジトリでは、どのファイルも変えていない。
func TestChangeCountsWithNoCommits(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	gitOutput(t, dir, "init", "-q")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n")

	if got := countsSince(t, dir, time.Now().AddDate(0, 0, -90)); len(got) != 0 {
		t.Errorf("ChangeCounts() = %v, want empty", got)
	}
}

func countsSince(t *testing.T, dir string, since time.Time) map[string]int {
	t.Helper()

	counts, err := ChangeCounts(t.Context(), dir, "", since)
	if err != nil {
		t.Fatal(err)
	}

	return counts
}

// commitAt は、作業中のフォルダのすべてを、when に作ったコミットにする。
func commitAt(t *testing.T, dir string, when time.Time) {
	t.Helper()
	gitOutput(t, dir, "add", "-A")

	date := when.Format(time.RFC3339)
	cmd := testGit(t, dir, "commit", "-q", "-m", "change")
	cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
}
