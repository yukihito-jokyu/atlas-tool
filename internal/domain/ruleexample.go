package domain

import (
	"maps"
	"slices"
)

// 例に書くルールの名前。layer-order の名前は画面案 Fin-RulesEmpty に、has-test の名前は 7 章の例に合わせる。
const (
	exampleLayerRule = "下の層から上の層を使わない"
	exampleTestRule  = "どのパッケージにもテストを置く"
)

// ExampleRuleFile は、atlas.yml がないときに出す例を、a の読めたパッケージと import から作る（RUL-07）。
// 層に入れるのは、atlas.yml に書けるフォルダ（IsRuleFolder）のパッケージで、リポジトリの一番上のパッケージは入らない。
// 層に入れるパッケージを import しないパッケージを一番下の層に置き、ほかのパッケージは、import した先で最も上の層の
// 1 つ上に置いて、kind: layer-order のルールを 1 つ書く。CheckRules と同じ import で並べるので、例をそのまま置けば
// layer-order の違反は出ない。入れるパッケージがなければ、layers のいらない kind: has-test のルールだけにする。
func ExampleRuleFile(a *Analysis) RuleFile {
	imported := map[string][]string{}

	for _, pkg := range a.Packages {
		if IsRuleFolder(pkg.Dir) {
			imported[pkg.Dir] = nil
		}
	}

	for _, imp := range packageImportLines(a) {
		from, to := imp.Package.Dir, imp.Imported.Dir
		_, ok := imported[from]
		_, found := imported[to]

		if ok && found && from != to {
			imported[from] = append(imported[from], to)
		}
	}

	if len(imported) == 0 {
		return RuleFile{Rules: []Rule{{Name: exampleTestRule, Kind: RuleHasTest}}}
	}

	heights := map[string]int{}

	var heightOf func(dir string) int

	heightOf = func(dir string) int {
		if h, ok := heights[dir]; ok {
			return h
		}

		// Go はパッケージの import の輪を許さないので、輪は来ないはずだが、来ても止まるように、たどる前に 0 を入れる
		heights[dir] = 0

		h := 0
		for _, to := range imported[dir] {
			h = max(h, heightOf(to)+1)
		}

		heights[dir] = h

		return h
	}

	top := 0
	for _, dir := range slices.Sorted(maps.Keys(imported)) {
		top = max(top, heightOf(dir))
	}

	layers := make([][]string, top+1)
	for _, dir := range slices.Sorted(maps.Keys(imported)) {
		layers[top-heights[dir]] = append(layers[top-heights[dir]], dir)
	}

	// 輪があると、どのパッケージも入らない層ができることがある。空の層は atlas.yml に書けない
	layers = slices.DeleteFunc(layers, func(layer []string) bool { return len(layer) == 0 })

	return RuleFile{Layers: layers, Rules: []Rule{{Name: exampleLayerRule, Kind: RuleLayerOrder}}}
}
