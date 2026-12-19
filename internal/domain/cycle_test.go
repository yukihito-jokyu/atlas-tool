package domain

import (
	"crypto/sha256"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFolderCycles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		imports []string
		want    [][]string
	}{
		{
			"循環なし",
			[]string{"a/x/x.go > b/y", "b/y/y.go > c", "a/x/x.go > c", "a/x/x.go > a/z", "c/c.go > fmt"},
			nil,
		},
		{
			"2 つのフォルダ",
			[]string{"b/x/x.go > a/y", "a/z/z.go > b/w", "b/v/v.go > a/y"},
			[][]string{{"a", "b", "a"}},
		},
		{
			"4 つのフォルダ",
			[]string{"a/x/x.go > d/y", "d/z/z.go > b", "b/b.go > c/y", "c/z/z.go > a/y"},
			[][]string{{"a", "d", "b", "c", "a"}},
		},
		{
			"深い階層",
			[]string{"in/app/a/x/x.go > in/app/b/y", "in/app/b/z/z.go > in/app/a/w"},
			[][]string{{"in/app/a", "in/app/b", "in/app/a"}},
		},
		{
			"別の階層に 2 つ",
			[]string{"b/x/x.go > c/y", "c/z/z.go > b/w", "a/m/x/x.go > a/n/y", "a/n/z/z.go > a/m/w"},
			[][]string{{"a/m", "a/n", "a/m"}, {"b", "c", "b"}},
		},
		{
			"同じフォルダを通る 2 つ",
			[]string{"a/x/x.go > b/x", "b/y/y.go > a/y", "b/y/y.go > c/x", "c/y/y.go > b/x"},
			[][]string{{"a", "b", "a"}, {"b", "c", "b"}},
		},
		{
			"逆回り",
			[]string{
				"a/1/a.go > b/2",
				"b/1/b.go > c/2",
				"c/1/c.go > a/2",
				"a/3/a.go > c/4",
				"c/3/c.go > b/4",
				"b/3/b.go > a/4",
			},
			[][]string{{"a", "b", "a"}, {"a", "c", "a"}, {"b", "c", "b"}},
		},
		{
			"同じ長さの経路は、行き先が文字の順で先のほうを通る",
			[]string{"a/x/x.go > b/x", "a/x/x.go > c/x", "b/y/y.go > d/x", "c/y/y.go > d/x", "d/y/y.go > a/y"},
			[][]string{{"a", "b", "d", "a"}, {"a", "c", "d", "a"}},
		},
		{
			"テストのファイルの import だけで循環する",
			[]string{"a/x/x.go > b/y", "b/y/y_test.go > a/x", "b/y/y_test.go > b/y"},
			nil,
		},
		{
			"子のフォルダと並ぶパッケージ",
			[]string{"a/a.go > a/b/x", "a/b/y/y.go > a", "root.go > c/x", "c/y/y.go > ."},
			[][]string{{".", "c", "."}, {"a", "a/b", "a"}},
		},
		{
			"子のフォルダと並ぶパッケージは、子のフォルダと別に数える",
			[]string{"a/a.go > a/b", "a/c/c.go > a"},
			nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a := importing(tc.imports)

			for range 20 {
				if got := FolderCycles(a); !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("FolderCycles() = %v, want %v", got, tc.want)
				}

				slices.Reverse(a.Imports)
			}
		})
	}
}

// 800 の機能フォルダが互いの型を参照する形で、経路の本数、経路、並びが変わらないことを、経路をつないだ文字列のハッシュで確かめる。
// ハッシュは、経路を探す手間を減らす前の FolderCycles の結果から取った。
func TestFolderCyclesOfTangledFeatures(t *testing.T) {
	t.Parallel()

	got := FolderCycles(tangledFeatures(800))

	var joined strings.Builder
	for _, way := range got {
		joined.WriteString(strings.Join(way, " > ") + "\n")
	}

	if len(got) != 7200 {
		t.Fatalf("len(FolderCycles()) = %d, want 7200", len(got))
	}

	first := []string{"features/f0000", "features/f0001", "features/shared", "features/f0000"}
	if !slices.Equal(got[0], first) {
		t.Errorf("FolderCycles()[0] = %v, want %v", got[0], first)
	}

	const want = "5cb5a062f6fb58fd058b5d8954fd4c84d87773940f46fab5c0e060d43c1a78bb"
	if sum := fmt.Sprintf("%x", sha256.Sum256([]byte(joined.String()))); sum != want {
		t.Errorf("sha256 of FolderCycles() = %s, want %s", sum, want)
	}
}

// 循環が多くても、全体の数をすぐに返せること（NFR-01）。
// 比べる仕事の何倍かかるかは、手間を減らす前は 57 倍以上、減らした後は高い負荷の下でも 25 倍以下だった。
func TestFolderCyclesOfTangledFeaturesIsFast(t *testing.T) {
	t.Parallel()

	// 壁時計の時間は、機械の負荷と -race で 10 倍以上変わるので、同じ負荷の下で、フォルダと import の数に比例する仕事と比べる。
	// それでも負荷の波で 2 倍ほどぶれるので、3 回のうち 1 回でも上限に収まればよい。
	var tries []string

	for range 3 {
		start := time.Now()
		a := tangledFeatures(800)
		newFolderGraph(a).components()

		linear := time.Since(start)

		start = time.Now()

		FolderCycles(a)

		took := time.Since(start)
		if took <= 30*linear {
			return
		}

		tries = append(tries, fmt.Sprintf("%v (%.0f times %v)", took, float64(took)/float64(linear), linear))
	}

	t.Errorf("FolderCycles() took %v, want at most 30 times making the repository", tries)
}

func importing(lines []string) *Analysis {
	a := &Analysis{}

	for _, line := range lines {
		file, dir, _ := strings.Cut(line, " > ")
		a.Imports = append(a.Imports, Import{File: file, Package: path.Join("example.com/app", dir)})

		for _, dir := range []string{path.Dir(file), dir} {
			if dir != "fmt" {
				a.Packages = append(a.Packages, Package{Path: path.Join("example.com/app", dir), Dir: dir})
			}
		}
	}

	return a
}

// tangledFeatures は、n の機能フォルダが互いの型を参照するリポジトリを作る。
// パッケージは循環しないが、フォルダでまとめると、どの機能フォルダも shared と隣の機能フォルダを通って循環する。
func tangledFeatures(n int) *Analysis {
	feature := func(i int) string { return fmt.Sprintf("features/f%04d", i%n) }

	var lines []string

	for i := range n {
		f := feature(i)
		lines = append(lines,
			"features/shared/catalog/catalog.go > "+f+"/contract",
			f+"/store/store.go > "+f+"/contract",
			f+"/store/store.go > features/shared/logging",
			f+"/handler/handler.go > "+f+"/store",
		)

		for _, step := range []int{1, 4, 9, 16, 25, 36, 49, 64} {
			lines = append(lines, f+"/handler/handler.go > "+feature(i+step)+"/contract")
		}
	}

	return importing(lines)
}
