package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// tour.go の定型文。数を差し込む所は \d+ にする
var tourFact = regexp.MustCompile(
	`^(入口を\d+つ登録しています|\d+つの関数を呼びます|\d+ファイルが使っています|ほかのファイルからは使われていません)$`,
)

func TestMadeOf(t *testing.T) {
	t.Parallel()

	lines := []string{"Service は注文の受付をまとめる。", "Client sends payments."}

	for reason, want := range map[string]bool{
		"Service は注文の受付をまとめる。5つの関数を呼びます":              true,
		"Client sends payments. 4ファイルが使っています":         true,
		"入口を3つ登録しています":                                true,
		"ほかのファイルからは使われていません":                          true,
		"Service は注文の受付をまとめる。注文を保存してから決済します":          false,
		"この関数は注文の合計を計算します":                            false,
		"Service は注文の受付をまとめる。5つの関数を呼びます。よく使います":       false,
		"3つの関数を呼びます。ほかのファイルからは使われていません":               true,
		"3つの関数を呼びます。3ファイルが使っています":                     true,
		"Service は注文の受付をまとめる。5つの関数を呼びます。4ファイルが使っています": true,
	} {
		if got := madeOf(reason, lines); got != want {
			t.Errorf("madeOf(%q) = %v, want %v", reason, got, want)
		}
	}
}

// tour.go の reason が作るすべての形を、madeOf が認める。reason が定型文を変えたら、ここで気づく
func TestMadeOfAcceptsEveryReason(t *testing.T) {
	t.Parallel()

	comments := []string{"", "Run は処理をまとめる。", "Run は処理をまとめる", "Run sends payments.", "Run sends payments!"}

	for _, comment := range comments {
		for _, callees := range []int{0, manyThreshold - 1, manyThreshold} {
			for _, users := range []int{0, 1, manyThreshold} {
				tr := &tour{
					comment: map[string]string{"s.go": comment},
					users:   map[string]int{"s.go": users},
					callees: map[string]int{"s.go": callees},
				}

				if reason := tr.reason("s.go"); !madeOf(reason, []string{comment}) {
					t.Errorf("madeOf(%q) = false。コメント %q、呼ぶ関数 %d、使うファイル %d", reason, comment, callees, users)
				}
			}
		}
	}
}

// NFR-04。読む順番の理由は、そのファイルの関数か型のコメントの 1 行目と、定型文だけでできている。
// expected.json の tour は、TestLoadSample がサンプルを解析した結果と比べている
func TestTourReasonsAreMadeOfCommentsAndFixedTexts(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample", "expected.json"))
	if err != nil {
		t.Fatal(err)
	}

	type commented struct{ File, Comment string }

	type tourFile struct{ Path, Reason string }

	var sample struct {
		Functions []commented
		Types     []commented
		Tour      []tourFile
	}
	if err := json.Unmarshal(raw, &sample); err != nil {
		t.Fatal(err)
	}

	lines := map[string][]string{}

	for _, c := range append(sample.Functions, sample.Types...) {
		if first, _, _ := strings.Cut(c.Comment, "\n"); first != "" {
			lines[c.File] = append(lines[c.File], first)
		}
	}

	if len(sample.Tour) == 0 {
		t.Fatal("expected.json に tour がない")
	}

	for _, file := range sample.Tour {
		if !madeOf(file.Reason, lines[file.Path]) {
			t.Errorf("%s の理由 %q は、コメントの 1 行目と定型文だけでできていない", file.Path, file.Reason)
		}
	}
}

// madeOf は、reason が、lines のどれか 1 つと、tour.go の定型文を「。」でつないだものだけでできているかを返す
func madeOf(reason string, lines []string) bool {
	if factsOnly(reason) {
		return true
	}

	for _, line := range lines {
		rest, found := strings.CutPrefix(reason, line)
		if !found {
			continue
		}

		rest = strings.TrimPrefix(strings.TrimPrefix(rest, "。"), " ")
		if rest == "" || factsOnly(rest) {
			return true
		}
	}

	return false
}

func factsOnly(text string) bool {
	for fact := range strings.SplitSeq(text, "。") {
		if !tourFact.MatchString(fact) {
			return false
		}
	}

	return true
}
