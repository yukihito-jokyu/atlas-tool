package domain

import (
	"reflect"
	"slices"
	"testing"
)

// import しないパッケージを一番下に、ほかは import した先の 1 つ上に置く。テストのファイルの import、
// 標準ライブラリへの import、一番上のフォルダのパッケージは、層に入れない。
func TestExampleRuleFileLayersPackagesByTheirImports(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Packages: []Package{
			{Path: "m", Dir: "."},
			{Path: "m/app", Dir: "app"},
			{Path: "m/api", Dir: "api"},
			{Path: "m/web", Dir: "web"},
			{Path: "m/core", Dir: "core"},
			{Path: "m/model", Dir: "model"},
		},
		Files: []File{
			{Path: "main.go", Package: "m"},
			{Path: "app/app.go", Package: "m/app"},
			{Path: "api/api.go", Package: "m/api"},
			{Path: "web/web.go", Package: "m/web"},
			{Path: "core/core.go", Package: "m/core"},
			{Path: "model/model.go", Package: "m/model"},
			{Path: "model/model_test.go", Package: "m/model"},
		},
		Imports: []Import{
			{File: "main.go", Package: "m/app", Line: 3},
			{File: "app/app.go", Package: "m/api", Line: 3},
			{File: "app/app.go", Package: "m/model", Line: 4},
			{File: "api/api.go", Package: "m/core", Line: 3},
			{File: "api/api.go", Package: "m/web", Line: 4},
			{File: "core/core.go", Package: "m/model", Line: 3},
			{File: "core/core.go", Package: "net/http", Line: 4},
			{File: "model/model_test.go", Package: "m/app", Line: 3},
		},
	}

	got := ExampleRuleFile(a)

	want := RuleFile{
		Layers: [][]string{{"app"}, {"api"}, {"core"}, {"model", "web"}},
		Rules:  []Rule{{Name: "下の層から上の層を使わない", Kind: RuleLayerOrder}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExampleRuleFile() = %+v, want %+v", got, want)
	}

	// 例をそのまま置けば、違反は出ない。確かめるのは app → api、app → model、api → core、api → web、core → model の 5 組
	results := CheckRules(a, got)
	if wantResults := []RuleResult{{Rule: want.Rules[0], Checked: 5}}; !reflect.DeepEqual(results, wantResults) {
		t.Errorf("CheckRules(example) = %+v, want %+v", results, wantResults)
	}
}

// 一番上のフォルダのパッケージしかなければ、layers を書かず、has-test のルールだけにする。
func TestExampleRuleFileWithoutFolders(t *testing.T) {
	t.Parallel()

	a := &Analysis{Packages: []Package{{Path: "m", Dir: "."}}, Files: []File{{Path: "main.go", Package: "m"}}}

	want := RuleFile{Rules: []Rule{{Name: "どのパッケージにもテストを置く", Kind: RuleHasTest}}}
	if got := ExampleRuleFile(a); !reflect.DeepEqual(got, want) {
		t.Errorf("ExampleRuleFile() = %+v, want %+v", got, want)
	}
}

// atlas.yml に書けないフォルダ（Go の import path に使えないフォルダ）のパッケージは、層に入れず、
// それを import するパッケージの層も上げない。
func TestExampleRuleFileLeavesOutFoldersThatAtlasYmlCannotName(t *testing.T) {
	t.Parallel()

	a := &Analysis{
		Packages: []Package{
			{Path: "m/app", Dir: "app"},
			{Path: "m/my lib", Dir: "my lib"},
			{Path: "m/サーバー", Dir: "サーバー"},
			{Path: "m/model", Dir: "model"},
		},
		Files: []File{
			{Path: "app/app.go", Package: "m/app"},
			{Path: "my lib/lib.go", Package: "m/my lib"},
			{Path: "サーバー/s.go", Package: "m/サーバー"},
			{Path: "model/model.go", Package: "m/model"},
		},
		Imports: []Import{
			{File: "app/app.go", Package: "m/my lib", Line: 3},
			{File: "my lib/lib.go", Package: "m/model", Line: 3},
			{File: "サーバー/s.go", Package: "m/app", Line: 3},
		},
	}

	want := RuleFile{
		Layers: [][]string{{"app", "model"}},
		Rules:  []Rule{{Name: "下の層から上の層を使わない", Kind: RuleLayerOrder}},
	}
	if got := ExampleRuleFile(a); !reflect.DeepEqual(got, want) {
		t.Errorf("ExampleRuleFile() = %+v, want %+v", got, want)
	}
}

// import が輪になっていても止まり、どのパッケージも 1 つの層にだけ入れ、空の層を作らない。
func TestExampleRuleFileStopsAtImportCycles(t *testing.T) {
	t.Parallel()

	got := ExampleRuleFile(ruleRepository())

	var dirs []string

	for _, layer := range got.Layers {
		if len(layer) == 0 {
			t.Errorf("layers = %v, want no empty layer", got.Layers)
		}

		dirs = append(dirs, layer...)
	}

	slices.Sort(dirs)

	if want := []string{"api", "app", "core", "model", "tools", "web", "web/x"}; !slices.Equal(dirs, want) {
		t.Errorf("folders in layers = %v, want %v", dirs, want)
	}
}
