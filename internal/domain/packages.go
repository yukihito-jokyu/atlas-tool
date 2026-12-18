package domain

import (
	"cmp"
	"slices"
)

// PackageMap は、パッケージの図に描くもの（DIR-01）。
type PackageMap struct {
	// Packages は、Path の順に並べる。
	Packages []PackageSize
	// Imports は、From、To の順に並べ、同じ組は 1 つにする。
	Imports []PackageImport
}

// PackageSize は、パッケージと、その中の数。
type PackageSize struct {
	Package Package
	// Files は、テストのファイルも含めたファイルの数。
	Files int
	// Functions は、テスト以外の関数とメソッドの数。
	Functions int
}

// PackageImport は、From のパッケージが To のパッケージを import していること。
type PackageImport struct {
	From string
	To   string
}

// PackageMapOf は、a のパッケージの図を返す。
// import は、ImpactOfPackages がたどるものと同じく、解析したリポジトリのパッケージへの、テスト以外のファイルの import だけにする。
func PackageMapOf(a *Analysis) PackageMap {
	byPath := map[string]*PackageSize{}

	sizes := make([]PackageSize, len(a.Packages))
	for i, pkg := range a.Packages {
		sizes[i].Package = pkg
		byPath[pkg.Path] = &sizes[i]
	}

	packageOf := map[string]string{}

	for _, file := range a.Files {
		packageOf[file.Path] = file.Package
		if size := byPath[file.Package]; size != nil {
			size.Files++
		}
	}

	for _, fn := range a.Functions {
		if size := byPath[packageOf[fn.File]]; size != nil && !fn.IsTest() {
			size.Functions++
		}
	}

	var imports []PackageImport

	for _, imp := range a.Imports {
		from := packageOf[imp.File]
		if _, ok := byPath[imp.Package]; ok && !isTestFile(imp.File) && from != imp.Package {
			imports = append(imports, PackageImport{From: from, To: imp.Package})
		}
	}

	slices.SortFunc(sizes, func(x, y PackageSize) int { return cmp.Compare(x.Package.Path, y.Package.Path) })
	slices.SortFunc(
		imports,
		func(x, y PackageImport) int { return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.To, y.To)) },
	)

	return PackageMap{Packages: sizes, Imports: slices.Compact(imports)}
}
