package git

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ChangeCounts は、dir があるリポジトリで、since から HEAD までにファイルを変えたコミットの数を、今のパスごとに返す（HOT-03、HOT-10）。
// マージコミットは数えない。名前を変えたファイルは、変える前のコミットも今のパスで数える。
// パスは dir から数え、dir の外のファイルと、HEAD にないファイルは返さない。
// 作業中のフォルダ、ブランチ、索引、.git の中は変えない。
func ChangeCounts(ctx context.Context, dir string, since time.Time) (map[string]int, error) {
	prefix, err := output(dir, readCommand(ctx, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	// 読む間に HEAD が動いても、履歴とファイルの一覧を同じコミットから読む
	head, err := output(dir, readCommand(ctx, "rev-parse", "--verify", "HEAD"))
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	tip := string(bytes.TrimSpace(head))

	// 期間は秒で渡すので、始まりより前のコミットを入れないよう、秒を切り上げる
	from := since.Unix()
	if since.Nanosecond() > 0 {
		from++
	}

	list := []string{"rev-list", "--parents", "--topo-order"}
	// --since は、8 桁までの数を秒ではなく日付として読むので、秒をそのまま受ける --max-age を使う。1970 年より前は、付けない
	if from > 0 {
		list = append(list, "--max-age="+strconv.FormatInt(from, 10))
	}

	revs, err := output(dir, readCommand(ctx, append(list, tip, "--")...))
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	commits := parseCommits(revs)

	// マージコミットは数えないので、diff-tree に渡さない
	var singles bytes.Buffer

	for _, c := range commits {
		if !c.merge() {
			singles.WriteString(c.id + "\n")
		}
	}

	// diff-tree は、git log と違い、利用者の log.* と diff.renames などの設定を使わない。名前を変えたかは、ここで決める
	cmd := readCommand(ctx, "diff-tree", "--stdin", "-r", "-z", "--root", "--name-status", "-M50%", "-l1000")
	cmd.Dir = dir
	cmd.Stdin = &singles

	out, err := cmd.Output()
	if err != nil {
		return nil, gitError(ctx, "change counts", fmt.Errorf("diff-tree: %w", err))
	}

	files, err := output(dir, readCommand(ctx, "ls-tree", "-r", "-z", "--name-only", "--full-tree", tip))
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	inHead := map[string]bool{}
	for path := range strings.SplitSeq(strings.TrimSuffix(string(files), "\x00"), "\x00") {
		inHead[path] = true
	}

	folder := strings.TrimSuffix(string(prefix), "\n")
	counts := map[string]int{}

	for path, count := range countChanges(commits, out, inHead) {
		if shown := relativePath(folder, path); !strings.HasPrefix(shown, "../") {
			counts[shown] = count
		}
	}

	return counts, nil
}

// commit は、rev-list --parents の 1 行。
type commit struct {
	id      string
	parents []string
}

func (c commit) merge() bool {
	return len(c.parents) > 1
}

func parseCommits(out []byte) []commit {
	var commits []commit

	for line := range strings.Lines(string(out)) {
		if fields := strings.Fields(line); len(fields) > 0 {
			commits = append(commits, commit{id: fields[0], parents: fields[1:]})
		}
	}

	return commits
}

// change は、コミットが親から変えたファイル。from は、名前を変えたときの前のパス。
type change struct {
	status byte
	from   string
	path   string
}

// parseChanges は、diff-tree --stdin -z --name-status の出力を、コミットごとに分ける。
// 出力は、コミットごとに、コミットの名前と、変わったファイルの「状態、パス」が NUL で区切られて続く。名前を変えたときは、前と後のパスが続く。
func parseChanges(out []byte) map[string][]change {
	changes := map[string][]change{}
	id := ""
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")

	for i := 0; i < len(fields); i++ {
		status := fields[i]
		if status == "" || status[0] < 'A' || status[0] > 'Z' {
			id = status

			continue
		}

		c := change{status: status[0], path: fields[i+1]}
		i++

		if c.status == 'R' {
			c.from, c.path = c.path, fields[i+1]
			i++
		}

		changes[id] = append(changes[id], c)
	}

	return changes
}

// headPaths は、あるコミットでのパスから、HEAD でのパスの候補への対応。対応がなければ、同じパス。空は、HEAD にないファイル。
// ブランチが分かれる前のコミットは、ブランチごとに対応が違うことがあるので、候補を複数持つ。
type headPaths struct {
	of map[string][]string
	// holders は、この対応をまだ読んでいないコミットの数。1 のときだけ、写さずに書き換える
	holders int
}

func newHeadPaths() *headPaths {
	return &headPaths{of: map[string][]string{}, holders: 1}
}

func (h *headPaths) lookup(path string) []string {
	if now, ok := h.of[path]; ok {
		return now
	}

	return []string{path}
}

// parent は、親から changes だけ変えたコミットの対応から、親の対応を作る。
func (h *headPaths) parent(changes []change) *headPaths {
	type move struct {
		from string
		now  []string
	}

	var (
		gone  []string
		moves []move
	)

	for _, c := range changes {
		switch c.status {
		case 'R':
			// 前のパスは、親より古いコミットでは、後のパスのファイルを指す
			moves = append(moves, move{c.from, h.lookup(c.path)})
			gone = append(gone, c.path)

		case 'A':
			// 親より古いコミットの同じパスは、別のファイル
			gone = append(gone, c.path)
		}
	}

	if len(gone) == 0 {
		return h
	}

	parent := h
	if h.holders > 1 {
		h.holders--
		parent = &headPaths{of: maps.Clone(h.of), holders: 1}
	}

	for _, path := range gone {
		parent.of[path] = nil
	}

	for _, m := range moves {
		parent.of[m.from] = m.now
	}

	return parent
}

// join は、同じ親を持つ 2 つの子から来た対応を、1 つにする。
func join(a, b *headPaths) *headPaths {
	if a == b {
		a.holders--

		return a
	}

	joined := newHeadPaths()

	for _, side := range []*headPaths{a, b} {
		for path := range side.of {
			if _, done := joined.of[path]; done {
				continue
			}

			now := slices.Concat(a.lookup(path), b.lookup(path))
			slices.Sort(now)

			joined.of[path] = slices.Compact(now)
		}
	}

	a.holders--
	b.holders--

	return joined
}

// countChanges は、子が親より先に並んだ commits と、そのうちマージでないコミットの diff-tree の出力を読み、
// inHead にある、HEAD でのパスごとに、変えたコミットの数を返す。
func countChanges(commits []commit, out []byte, inHead map[string]bool) map[string]int {
	changes := parseChanges(out)

	listed := map[string]bool{}
	for _, c := range commits {
		listed[c.id] = true
	}

	// pending は、まだ読んでいないコミットごとの、読んだ子から見た対応
	pending := map[string]*headPaths{}
	// renamed は、前のパスから、名前を変えた後のパスへの対応
	renamed := map[string]string{}
	// touched は、マージでないコミットごとの、変えたファイルの HEAD でのパスの候補。renamed がそろってから数える
	var touched [][]string

	for _, c := range commits {
		paths, ok := pending[c.id]
		if !ok {
			paths = newHeadPaths()
		}

		delete(pending, c.id)

		if !c.merge() {
			touched = append(touched, touch(paths, changes[c.id], renamed))
			paths = paths.parent(changes[c.id])
		}

		paths.holders--

		for _, p := range c.parents {
			if listed[p] {
				pending[p] = pass(pending[p], paths)
			}
		}
	}

	return tally(touched, renamed, inHead)
}

// tally は、コミットごとに、touched の候補を renamed でたどった先の、inHead にあるパスを 1 回ずつ数える。
func tally(touched [][]string, renamed map[string]string, inHead map[string]bool) map[string]int {
	counts := map[string]int{}

	for _, now := range touched {
		counted := map[string]bool{}

		for _, path := range now {
			if path = followRenames(path, renamed, inHead); inHead[path] && !counted[path] {
				counted[path] = true
				counts[path]++
			}
		}
	}

	return counts
}

// touch は、paths から見た、changes で変えたファイルの HEAD でのパスの候補を返し、名前の変更を renamed に足す。
func touch(paths *headPaths, changes []change, renamed map[string]string) []string {
	var now []string

	for _, c := range changes {
		now = append(now, paths.lookup(c.path)...)

		if c.status == 'R' {
			renamed[c.from] = c.path
		}
	}

	return now
}

// pass は、子から見た対応 paths を、親がもう持っている対応 prev に加える。
func pass(prev, paths *headPaths) *headPaths {
	paths.holders++
	if prev == nil {
		return paths
	}

	return join(prev, paths)
}

// followRenames は、HEAD にないパスを、renamed をたどった先のパスにする。
// 名前を変えたブランチをマージすると、もう片方のブランチのコミットからは、前の名前しか分からない。マージの中の名前の変更は読まないため。
func followRenames(path string, renamed map[string]string, inHead map[string]bool) string {
	for seen := map[string]bool{}; !inHead[path] && renamed[path] != "" && !seen[path]; path = renamed[path] {
		seen[path] = true
	}

	return path
}
