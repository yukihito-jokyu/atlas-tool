package git

import (
	"bytes"
	"context"
	"fmt"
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

	commits, err := output(dir, readCommand(ctx,
		"rev-list", "--no-merges", "--topo-order", "--since="+strconv.FormatInt(since.Unix(), 10), tip, "--"))
	if err != nil {
		return nil, gitError(ctx, "change counts", err)
	}

	// diff-tree は、git log と違い、利用者の log.* と diff.renames などの設定を使わない。名前を変えたかは、ここで決める
	cmd := readCommand(ctx, "diff-tree", "--stdin", "-r", "-z", "--root", "--name-status", "-M50%", "-l1000")
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(commits)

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

	for path, count := range countChanges(out, inHead) {
		if shown := relativePath(folder, path); !strings.HasPrefix(shown, "../") {
			counts[shown] = count
		}
	}

	return counts, nil
}

// countChanges は、子が親より先に並んだ diff-tree --stdin -z --name-status の出力を読み、
// inHead にある、HEAD でのパスごとに、変えたコミットの数を返す。
// 出力は、コミットごとに、コミットの名前と、変わったファイルの「状態、パス」が NUL で区切られて続く。名前を変えたときは、前と後のパスが続く。
func countChanges(out []byte, inHead map[string]bool) map[string]int {
	// current は、読んでいるコミットでのパスから、HEAD でのパスへの対応。空は、HEAD にないファイル。対応がなければ、同じパス
	current := map[string]string{}
	headPath := func(path string) string {
		if now, ok := current[path]; ok {
			return now
		}

		return path
	}

	counts := map[string]int{}
	counted := map[string]bool{}
	// renamed は、前のパスから、名前を変えた後のパスへの対応
	renamed := map[string]string{}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")

	for i := 0; i < len(fields); i++ {
		status := fields[i]
		if status == "" || status[0] < 'A' || status[0] > 'Z' {
			clear(counted)

			continue
		}

		path := fields[i+1]
		i++

		now := headPath(path)

		switch status[0] {
		case 'R':
			now = headPath(fields[i+1])
			i++
			// 前のパスは、このコミットより古いコミットでは、後のパスのファイルを指す
			current[path] = now
			current[fields[i]] = ""
			renamed[path] = fields[i]

		case 'A':
			// このコミットより古いコミットの同じパスは、別のファイル
			current[path] = ""
		}

		if now != "" && !counted[now] {
			counted[now] = true
			counts[now]++
		}
	}

	return followRenames(counts, renamed, inHead)
}

// followRenames は、HEAD にないパスの数を、renamed をたどった先の HEAD のパスに足す。
// 別のブランチで名前を変えたときは、前の名前のまま変えたコミットを、名前を変えたコミットより先に読むことがある。
func followRenames(counts map[string]int, renamed map[string]string, inHead map[string]bool) map[string]int {
	inHeadCounts := map[string]int{}

	for path, count := range counts {
		for seen := map[string]bool{}; !inHead[path] && renamed[path] != "" && !seen[path]; path = renamed[path] {
			seen[path] = true
		}

		if inHead[path] {
			inHeadCounts[path] += count
		}
	}

	return inHeadCounts
}
