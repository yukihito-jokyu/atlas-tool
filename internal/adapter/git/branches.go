package git

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var errBadList = errors.New("unexpected output of git")

// Branches は、dir があるリポジトリの、手元と origin のブランチを、最後のコミットの新しい順に返す。
// 手元と origin に同じ名前があれば、BranchTip と同じく手元のものにする。base は、BranchTip が返した比べる先のコミットで、空なら数えない。
// 作業中のフォルダ、ブランチ、索引、.git の中は変えない。
func Branches(ctx context.Context, dir, base string) ([]domain.Branch, error) {
	// 手元のものが先に並ぶ
	refs, err := output(dir, readCommand(ctx, "for-each-ref",
		"--format=%(objectname) %(committerdate:unix) %(refname)", headsPrefix, originPrefix))
	if err != nil {
		return nil, gitError(ctx, "branches", err)
	}

	var (
		branches []domain.Branch
		tips     []string
		seen     = map[string]bool{}
	)

	for line := range strings.Lines(string(refs)) {
		// 名前には、ASCII でない空白を使えるので、Fields では分けない
		fields := strings.SplitN(strings.TrimSuffix(line, "\n"), " ", 3) //nolint:mnd // コミット、日時、参照
		if len(fields) != 3 {                                            //nolint:mnd // 同じ
			return nil, fmt.Errorf("branches: %w", errBadList)
		}

		name := branchName(fields[2])
		// origin の HEAD は、ブランチでなく、origin の既定のブランチを指す名前
		// origin の下に置いた注釈付きタグには、コミットの日時がない
		if name == "HEAD" || fields[1] == "" || seen[name] {
			continue
		}

		last, err := unixTime(fields[1])
		if err != nil {
			return nil, err
		}

		seen[name] = true

		tips = append(tips, fields[0])
		branches = append(branches, domain.Branch{Name: name, Last: last})
	}

	if base != "" && len(tips) > 0 {
		counts, err := countCommits(ctx, dir, base, tips)
		if err != nil {
			return nil, err
		}

		for i, count := range counts {
			branches[i].Commits = count
		}
	}

	slices.SortFunc(branches, func(a, b domain.Branch) int {
		return cmp.Or(b.Last.Compare(a.Last), strings.Compare(a.Name, b.Name))
	})

	return branches, nil
}

// CommitsBetween は、head にあって base にないコミットの数と、その最後のコミットの日時を返す（DIF-14）。
// base と head は、BranchTip が返したコミット。1 つもなければ、日時は空にする。
func CommitsBetween(ctx context.Context, dir, base, head string) (int, time.Time, error) {
	list, err := output(dir, readCommand(ctx, "rev-list", "--timestamp", "--end-of-options", base+".."+head, "--"))
	if err != nil {
		return 0, time.Time{}, gitError(ctx, "commits", err)
	}

	if len(list) == 0 {
		return 0, time.Time{}, nil
	}

	// head から順にたどるので、時計がずれたコミットがあっても、初めの行は head になる
	first, _, _ := strings.Cut(string(list), " ")
	last, err := unixTime(first)

	return bytes.Count(list, []byte("\n")), last, err
}

// countCommits は、tips のそれぞれについて、base にないコミットの数を返す。
// ブランチごとに git を動かすと、1,000 本で 10 秒を超える。for-each-ref の ahead-behind は git 2.41 からしかなく、
// 1 回の rev-list で読んだ履歴を数えるのと速さも変わらない。
func countCommits(ctx context.Context, dir, base string, tips []string) ([]int, error) {
	cmd := readCommand(ctx, "rev-list", "--parents", "--stdin")
	cmd.Stdin = strings.NewReader(strings.Join(tips, "\n") + "\n^" + base + "\n")

	list, err := output(dir, cmd)
	if err != nil {
		return nil, gitError(ctx, "count commits", err)
	}

	index := make(map[string]int, bytes.Count(list, []byte("\n")))
	for line := range strings.Lines(string(list)) {
		commit, _, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		index[commit] = len(index)
	}

	// base から届く親は出力にないので、外す
	parents := make([][]int, 0, len(index))

	for line := range strings.Lines(string(list)) {
		var inside []int

		for _, parent := range strings.Fields(line)[1:] {
			if i, ok := index[parent]; ok {
				inside = append(inside, i)
			}
		}

		parents = append(parents, inside)
	}

	counts := make([]int, len(tips))
	// 見た印は、ブランチの番号で付け、ブランチごとに作り直さない
	seen := make([]int, len(parents))

	for i, tip := range tips {
		if at, ok := index[tip]; ok {
			counts[i] = countReached(parents, seen, at, i+1)
		}
	}

	return counts, nil
}

// countReached は、from と、そこから届くコミットの数を返す。届いたものには、seen に mark を付ける。
func countReached(parents [][]int, seen []int, from, mark int) int {
	seen[from] = mark
	waiting := []int{from}
	count := 0

	for len(waiting) > 0 {
		at := waiting[len(waiting)-1]
		waiting = waiting[:len(waiting)-1]
		count++

		for _, parent := range parents[at] {
			if seen[parent] != mark {
				seen[parent] = mark
				waiting = append(waiting, parent)
			}
		}
	}

	return count
}

// branchName は、手元か origin のどちらかを表す初めの部分だけを外す。残りも refs/heads/ で始まる名前がある。
func branchName(ref string) string {
	if name, ok := strings.CutPrefix(ref, headsPrefix); ok {
		return name
	}

	return strings.TrimPrefix(ref, originPrefix)
}

func unixTime(seconds string) (time.Time, error) {
	value, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("read commit time: %w", errBadList)
	}

	return time.Unix(value, 0), nil
}
