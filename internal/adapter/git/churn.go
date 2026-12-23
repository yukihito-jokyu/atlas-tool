package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ChangeCounts は、dir があるリポジトリで、since から tip までにファイルを変えたコミットの数を、tip のパスごとに返す（HOT-03、HOT-10）。
// tip が空なら、HEAD にする。
// コミットがまだないリポジトリでは、空を返す。
// マージコミットと、今より後の日付のコミットは数えない。名前を変えたファイルは、変える前のコミットも今のパスで数える。
// パスは dir から数え、dir の外のファイルと、tip にないファイルは返さない。
// 作業中のフォルダ、ブランチ、索引、.git の中は変えない。
func ChangeCounts(ctx context.Context, dir, tip string, since time.Time) (map[string]int, error) {
	prefix, err := output(dir, readCommand(ctx, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	// 読む間に HEAD が動いても、履歴とファイルの一覧を同じコミットから読む
	if tip == "" {
		if tip, err = headCommit(ctx, dir); err != nil {
			return nil, gitError(ctx, "change counts", err)
		}
	}

	if tip == "" {
		return map[string]int{}, nil
	}

	// 期間は秒で渡すので、始まりより前のコミットを入れないよう、秒を切り上げる
	from := since.Unix()
	if since.Nanosecond() > 0 {
		from++
	}

	// --max-age と --since は、期間より古い日付のコミットに続けて当たると、その先をたどらない。
	// 日付が履歴の順に並んでいなくても数えるよう、履歴をすべて読み、期間はここで決める
	revs, err := output(dir, readCommand(ctx, "rev-list", "--timestamp", "--parents", "--topo-order", tip, "--"))
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	listed, err := parseCommits(revs)
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	// 今より後の日付は、時計の狂ったコミット。期間の中としない
	commits := inPeriod(listed, from, time.Now().Unix())
	if len(commits) == 0 {
		return map[string]int{}, nil
	}

	// diff-tree は、git log と違い、利用者の log.* と diff.renames などの設定を使わない。名前を変えたかは、ここで決める
	// --always は、親と同じ中身の行にも、コミットの名前を出す。出力を行に合わせるため
	cmd := readCommand(ctx, "diff-tree", "--stdin", "--always", "-r", "-z", "--root",
		"--name-status", "-M50%", "-l1000")
	cmd.Dir = dir
	cmd.Stdin = edgeLines(commits)

	out, err := cmd.Output()
	if err != nil {
		return nil, gitError(ctx, "change counts", fmt.Errorf("diff-tree: %w", err))
	}

	changes, err := parseEdges(commits, out)
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	inHead, earlier, err := pathsAround(ctx, dir, tip, commits)
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	folder := folderIn(strings.TrimSuffix(string(prefix), "\n"), maps.Keys(inHead))
	counts := map[string]int{}

	for path, count := range countChanges(commits, changes, tip, inHead, earlier) {
		if shown := relativePath(folder, path); !strings.HasPrefix(shown, "../") {
			counts[shown] = count
		}
	}

	return counts, nil
}

// headCommit は、dir があるリポジトリの HEAD のコミットを返す。コミットがまだなければ、空を返す。
func headCommit(ctx context.Context, dir string) (string, error) {
	// -q は、HEAD がまだどのコミットも指していないときだけ、終了コード 1 を返す
	head, err := output(dir, readCommand(ctx, "rev-parse", "--verify", "-q", "HEAD"))
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	return string(bytes.TrimSpace(head)), nil
}

// commit は、rev-list --timestamp --parents の 1 行。recent は、日付が期間の中にあるか。
type commit struct {
	id      string
	parents []string
	date    int64
	recent  bool
}

func (c commit) merge() bool {
	return len(c.parents) > 1
}

// pathsAround は、tip にあるファイルのパスと、期間の手前のコミットにあったパスを返す。
func pathsAround(ctx context.Context, dir, tip string, commits []commit) (map[string]bool, map[string]bool, error) {
	inHead := map[string]bool{}
	if err := addPaths(ctx, dir, tip, inHead); err != nil {
		return nil, nil, err
	}

	earlier := map[string]bool{}

	for _, rev := range outside(commits) {
		if err := addPaths(ctx, dir, rev, earlier); err != nil {
			return nil, nil, err
		}
	}

	return inHead, earlier, nil
}

// addPaths は、rev にあるファイルのパスを、paths に足す。
func addPaths(ctx context.Context, dir, rev string, paths map[string]bool) error {
	out, err := output(dir, readCommand(ctx, "ls-tree", "-r", "-z", "--name-only", "--full-tree", rev))
	if err != nil {
		return err
	}

	for path := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		paths[path] = true
	}

	return nil
}

// outside は、commits の親で、commits にないコミット。期間の手前のコミット。
func outside(commits []commit) []string {
	listed := map[string]bool{}
	for _, c := range commits {
		listed[c.id] = true
	}

	var revs []string

	for _, c := range commits {
		for _, p := range c.parents {
			if !listed[p] {
				listed[p] = true
				revs = append(revs, p)
			}
		}
	}

	return revs
}

// edgeLines は、diff-tree --stdin に渡す、コミットと親を 1 つずつ書いた行。
// マージコミットも、親ごとに読む。マージの中で何が起きたかで、どのファイルがつながるかが決まるため。
func edgeLines(commits []commit) *bytes.Buffer {
	var lines bytes.Buffer

	for _, c := range commits {
		if len(c.parents) == 0 {
			lines.WriteString(c.id + "\n")
		}

		for _, p := range c.parents {
			lines.WriteString(c.id + " " + p + "\n")
		}
	}

	return &lines
}

func parseCommits(out []byte) ([]commit, error) {
	var commits []commit

	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		date, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || len(fields) < 2 {
			return nil, errUnexpectedRevs
		}

		commits = append(commits, commit{id: fields[1], parents: fields[2:], date: date})
	}

	return commits, nil
}

var errUnexpectedRevs = errors.New("rev-list: output is not a timestamp and commits")

// inPeriod は、子が親より先に並んだ commits から、日付が from から until までのコミットと、その子孫を返す。
// 子孫も読むのは、期間の中のファイルが、日付の古いコミットで名前を変えてもつながるようにするため。
// 返すコミットの親で、返さないものは、どれも期間の中のコミットを先祖に持たない。
// 数えるのは期間の中のマージでないコミットだけなので、それがなければ、子孫の差分も読まないよう、何も返さない。
func inPeriod(commits []commit, from, until int64) []commit {
	kept := map[string]bool{}
	counted := false

	for i := len(commits) - 1; i >= 0; i-- {
		c := &commits[i]
		c.recent = from <= c.date && c.date <= until
		counted = counted || c.recent && !c.merge()
		kept[c.id] = c.recent || slices.ContainsFunc(c.parents, func(p string) bool { return kept[p] })
	}

	if !counted {
		return nil
	}

	return slices.DeleteFunc(commits, func(c commit) bool { return !kept[c.id] })
}

// change は、コミットが親から変えたファイル。from は、名前を変えたときの前のパス。
type change struct {
	status byte
	from   string
	path   string
}

// parseEdges は、diff-tree --stdin --always -z --name-status の出力を、commits のコミットごと、親ごとの変更に分ける。
func parseEdges(commits []commit, out []byte) ([][][]change, error) {
	ids, blocks, err := parseBlocks(out)
	if err != nil {
		return nil, err
	}

	edges := make([][][]change, len(commits))
	next := 0

	for k, c := range commits {
		for range max(len(c.parents), 1) {
			if next >= len(ids) || ids[next] != c.id {
				return nil, errUnexpectedDiff
			}

			edges[k] = append(edges[k], blocks[next])
			next++
		}
	}

	if next != len(ids) {
		return nil, errUnexpectedDiff
	}

	return edges, nil
}

// parseBlocks は、diff-tree の出力を、入れた行ごとに、コミットの名前と変更に分ける。
// 出力は、行ごとに、コミットの名前と、変わったファイルの「状態、パス」が NUL で区切られて続く。名前を変えたときは、前と後のパスが続く。
func parseBlocks(out []byte) ([]string, [][]change, error) {
	var (
		ids    []string
		blocks [][]change
	)

	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		status := fields[i]
		if status == "" || status[0] < 'A' || status[0] > 'Z' {
			ids = append(ids, status)
			blocks = append(blocks, nil)

			continue
		}

		if len(blocks) == 0 || i+1 >= len(fields) || (status[0] == 'R' && i+2 >= len(fields)) {
			return nil, nil, errUnexpectedDiff
		}

		c := change{status: status[0], path: fields[i+1]}
		i++

		if c.status == 'R' {
			c.from, c.path = c.path, fields[i+1]
			i++
		}

		blocks[len(blocks)-1] = append(blocks[len(blocks)-1], c)
	}

	return ids, blocks, nil
}

var errUnexpectedDiff = errors.New("diff-tree: output does not match the commits")

// files は、ファイルの組。名前を変えても、ブランチで分かれても、同じファイルは同じ番号の組にする。組は union-find でまとめる。
type files struct {
	parent []int
	// before は、期間の始まりより前からあるファイルの、パスごとの番号。tree にないパスは、このファイル
	before map[string]int
	// earlier は、期間の手前のコミットにあったパス。期間の前のファイルは、ここにあるパスにしかない
	earlier map[string]bool
	// first は、パスごとの、最初にそのパスにあったファイル。shared は、そのあとで別のファイルもあったパス。
	// どの親とも同じ中身なのに、親ごとに違うファイルがあるのは、shared のパスだけ
	first  map[string]int
	shared map[string]bool
}

func newFiles(earlier map[string]bool) *files {
	return &files{before: map[string]int{}, earlier: earlier, first: map[string]int{}, shared: map[string]bool{}}
}

// place は、id のファイルが path にあったことを覚え、id を返す。
// 期間の手前にあったパスなら、だれも変えていなくても、期間の前のファイルもあったものとする。
func (f *files) place(path string, id int) int {
	if f.earlier[path] {
		f.at(nil, path)
	}

	f.record(path, id)

	return id
}

func (f *files) record(path string, id int) {
	if first, ok := f.first[path]; !ok {
		f.first[path] = id
	} else if f.find(first) != f.find(id) {
		f.shared[path] = true
	}
}

func (f *files) add() int {
	f.parent = append(f.parent, len(f.parent))

	return len(f.parent) - 1
}

func (f *files) find(id int) int {
	for f.parent[id] != id {
		f.parent[id] = f.parent[f.parent[id]]
		id = f.parent[id]
	}

	return id
}

// unite は、a と b を同じファイルにする。a が負なら、b を返す。
func (f *files) unite(a, b int) int {
	if a < 0 {
		return b
	}

	a, b = f.find(a), f.find(b)
	f.parent[b] = a

	return a
}

// at は、t のコミットで path にあるファイルの番号。
func (f *files) at(t tree, path string) int {
	if id, ok := t[path]; ok {
		return id
	}

	id, ok := f.before[path]
	if !ok {
		id = f.add()
		f.before[path] = id
		f.record(path, id)
	}

	return id
}

// tree は、あるコミットにあるファイルの、パスから番号への対応。期間の中で足したか、名前を変えたか、マージで決めたパスだけを持つ。
type tree map[string]int

// countChanges は、子が親より先に並んだ commits と、コミットごと、親ごとの変更 changes を、古いコミットから読み、
// inHead にある、tip でのパスごとに、変えたコミットの数を返す。earlier は、期間の手前のコミットにあったパス。
func countChanges(commits []commit, changes [][][]change, tip string, inHead, earlier map[string]bool) map[string]int {
	f := newFiles(earlier)
	h := newHistory(commits)
	// touched は、マージでないコミットごとの、変えたファイルの番号。組がそろってから数える
	var touched [][]int

	for k, c := range slices.Backward(commits) {
		parents := h.parents(c)

		var paths map[string]int

		if c.merge() {
			paths = merged(f, parents, changes[k])
		} else {
			var ids []int

			paths, ids = changed(f, parents[0], changes[k][0])
			if c.recent {
				touched = append(touched, ids)
			}
		}

		t := h.release(c)
		for path := range sources(changes[k][0]) {
			delete(t, path)
		}

		maps.Copy(t, paths)

		h.trees[c.id] = t
	}

	return tally(f, touched, h.trees[tip], inHead)
}

// history は、古いコミットから読むときの、子がまだ読んでいないコミットの対応。
type history struct {
	trees map[string]tree
	// readers は、期間の中の親ごとの、まだ読んでいない子の数
	readers map[string]int
}

func newHistory(commits []commit) *history {
	listed := map[string]bool{}
	for _, c := range commits {
		listed[c.id] = true
	}

	h := &history{trees: map[string]tree{}, readers: map[string]int{}}

	for _, c := range commits {
		for _, p := range c.parents {
			if listed[p] {
				h.readers[p]++
			}
		}
	}

	return h
}

// parents は、c の親ごとの対応。期間の外の親は nil。親のないコミットは、空の親を 1 つ持つ。
func (h *history) parents(c commit) []tree {
	parents := make([]tree, max(len(c.parents), 1))
	for i, p := range c.parents {
		parents[i] = h.trees[p]
	}

	return parents
}

// release は、c が親の対応を読み終えたことにし、c の対応の元にする、最初の親の対応を返す。
// 最初の親を最後に読む子は、写さずに受け取る。
func (h *history) release(c commit) tree {
	t := tree{}

	for i, p := range c.parents {
		n, listed := h.readers[p]
		if !listed {
			continue
		}

		if n > 1 {
			h.readers[p] = n - 1

			if i == 0 {
				t = maps.Clone(h.trees[p])
			}

			continue
		}

		if i == 0 {
			t = h.trees[p]
		}

		delete(h.readers, p)
		delete(h.trees, p)
	}

	return t
}

// sources は、changes で、コミットにはもうない、親のパス。
func sources(changes []change) map[string]bool {
	gone := map[string]bool{}

	for _, c := range changes {
		switch c.status {
		case 'D':
			gone[c.path] = true
		case 'R':
			gone[c.from] = true
		}
	}

	return gone
}

// changed は、親の対応 parent から changes だけ変えたコミットで、足したか名前を変えたファイルのパスと番号と、変えたファイルの番号を返す。
func changed(f *files, parent tree, changes []change) (map[string]int, []int) {
	paths := map[string]int{}
	ids := make([]int, 0, len(changes))

	for _, c := range changes {
		switch c.status {
		case 'A':
			// 親より古いコミットの同じパスは、別のファイル
			paths[c.path] = f.place(c.path, f.add())
			ids = append(ids, paths[c.path])
		case 'R':
			paths[c.path] = f.place(c.path, f.at(parent, c.from))
			ids = append(ids, paths[c.path])
		default:
			ids = append(ids, f.at(parent, c.path))
		}
	}

	return paths, ids
}

// merged は、親の対応 parents と、親ごとの変更 edges から、マージコミットで親と違うファイルのパスと番号を返す。
// マージのファイルは、同じパスに同じ中身がある親から来たものとする。git log が TREESAME の親だけをたどるのと同じ考え方。
// そのパスへ名前を変えた親からも来たものとする。同じ中身の親がなければ、そのパスを変えた親からも来たものとする。
func merged(f *files, parents []tree, edges [][]change) map[string]int {
	diff := make([]map[string]change, len(edges))
	gone := make([]map[string]bool, len(edges))

	for i, e := range edges {
		diff[i] = map[string]change{}
		gone[i] = sources(e)

		for _, c := range e {
			if c.status != 'D' {
				diff[i][c.path] = c
			}
		}
	}

	paths := map[string]int{}

	for _, d := range diff {
		for path := range d {
			if _, done := paths[path]; !done {
				paths[path] = f.place(path, arrived(f, parents, diff, path))
			}
		}
	}

	uniteShared(f, parents, gone, paths)

	return paths
}

// uniteShared は、マージで変わらなかったパスで、親ごとに違うファイルを 1 つにする。ブランチごとに同じファイルを足したときに起きる。
func uniteShared(f *files, parents []tree, gone []map[string]bool, changed map[string]int) {
	for path := range f.shared {
		if _, done := changed[path]; done || !present(parents, gone, path) {
			continue
		}

		id := -1
		for _, p := range parents {
			id = f.unite(id, f.at(p, path))
		}
	}
}

// present は、マージで変わらなかった path が、マージコミットにあるか。ないパスは、どの親にも、その対応がないか、消えている。
func present(parents []tree, gone []map[string]bool, path string) bool {
	for i, t := range parents {
		if _, ok := t[path]; ok && !gone[i][path] {
			return true
		}
	}

	return false
}

// arrived は、マージで親のどれかと違う path のファイルの番号を返す。
// 同じ中身の親があれば、その親の path のファイルが読んだ範囲より前からあるときだけ、path へ名前を変えた親の前のパスもつなぐ。
// その親の側の名前の変更は読んでいないため。読んだ範囲で path に来たファイルなら、ほかの親との違いは名前の変更ではない。
func arrived(f *files, parents []tree, diff []map[string]change, path string) int {
	id := -1
	same, unread := false, false

	for i, p := range parents {
		if _, changed := diff[i][path]; changed {
			continue
		}

		_, read := p[path]
		same, unread = true, unread || !read
		id = f.unite(id, f.at(p, path))
	}

	for i, p := range parents {
		switch c, changed := diff[i][path]; {
		case !changed:
		case c.status == 'R' && (!same || unread):
			id = f.unite(id, f.at(p, c.from))
		case c.status != 'A' && c.status != 'R' && !same:
			id = f.unite(id, f.at(p, path))
		}
	}

	if id < 0 {
		return f.add()
	}

	return id
}

// tally は、コミットごとに、touched のファイルの組を 1 回ずつ数え、head にある、inHead のパスごとの数を返す。
func tally(f *files, touched [][]int, head tree, inHead map[string]bool) map[string]int {
	byFile := map[int]int{}

	for _, ids := range touched {
		counted := map[int]bool{}

		for _, id := range ids {
			if root := f.find(id); !counted[root] {
				counted[root] = true
				byFile[root]++
			}
		}
	}

	counts := map[string]int{}

	for path := range inHead {
		id, ok := head[path]
		if !ok {
			id, ok = f.before[path]
		}

		if !ok {
			continue
		}

		if n := byFile[f.find(id)]; n > 0 {
			counts[path] = n
		}
	}

	return counts
}
