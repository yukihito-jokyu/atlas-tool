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
	// TestFiles は、Files のうちのテストのファイルの数。
	TestFiles int
	// TestImports は、テストのファイルが import する、解析したリポジトリのほかのパッケージ。Path の順に並べる。
	TestImports []string
}

// PackageImport は、From のパッケージが To のパッケージを import していること。
type PackageImport struct {
	From string
	To   string
}

// PackageMapOf は、a のパッケージの図を返す。
// Imports は、ImpactOfPackages がたどるものと同じく、解析したリポジトリのパッケージへの、テスト以外のファイルの import だけにする。
// テストのファイルの import は、パッケージごとの TestImports に分ける。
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

		size := byPath[file.Package]
		if size == nil {
			continue
		}

		size.Files++
		if isTestFile(file.Path) {
			size.TestFiles++
		}
	}

	for _, fn := range a.Functions {
		if size := byPath[packageOf[fn.File]]; size != nil && !fn.IsTest() {
			size.Functions++
		}
	}

	imports := splitImports(a, byPath, packageOf)

	slices.SortFunc(sizes, func(x, y PackageSize) int { return cmp.Compare(x.Package.Path, y.Package.Path) })

	return PackageMap{Packages: sizes, Imports: imports}
}

// splitImports は、テスト以外のファイルの import を返し、テストのファイルの import を byPath の TestImports に入れる。
// 自分のパッケージと、解析したリポジトリの外のパッケージへの import は除く。
func splitImports(a *Analysis, byPath map[string]*PackageSize, packageOf map[string]string) []PackageImport {
	var imports []PackageImport

	for _, imp := range a.Imports {
		from := packageOf[imp.File]
		if _, ok := byPath[imp.Package]; !ok || from == imp.Package {
			continue
		}

		if !isTestFile(imp.File) {
			imports = append(imports, PackageImport{From: from, To: imp.Package})
		} else if size := byPath[from]; size != nil {
			size.TestImports = append(size.TestImports, imp.Package)
		}
	}

	for _, size := range byPath {
		slices.Sort(size.TestImports)

		size.TestImports = slices.Compact(size.TestImports)
	}

	slices.SortFunc(
		imports,
		func(x, y PackageImport) int { return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.To, y.To)) },
	)

	return slices.Compact(imports)
}
