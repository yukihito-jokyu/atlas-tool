// Package gosource は、Go のリポジトリのソースコードを読み、解析結果を作る。
package gosource

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const loadMode = packages.NeedName |
	packages.NeedFiles |
	packages.NeedCompiledGoFiles |
	packages.NeedImports |
	packages.NeedForTest |
	packages.NeedSyntax |
	packages.NeedTypes |
	packages.NeedTypesInfo

var (
	errSyntax       = errors.New("syntax error")
	errType         = errors.New("type error")
	errList         = errors.New("go list cannot load the package")
	errNoDefinition = errors.New("function has no type information")
)

// Load は、dir にある Go のモジュールを、テストも含めて解析する。
// dir の直下に go.mod がなければ domain.ErrNoGoMod を、dir がなければ fs.ErrNotExist を包んで返す。
// 読めないパッケージが 1 つでもあれば、エラーを返す。
func Load(ctx context.Context, dir string) (*domain.Analysis, error) {
	root, err := moduleRoot(dir)
	if err != nil {
		return nil, err
	}

	flags, err := buildFlags(ctx, root)
	if err != nil {
		return nil, err
	}

	pkgs, err := packages.Load(&packages.Config{
		Context:    ctx,
		Mode:       loadMode,
		Dir:        root,
		Tests:      true,
		BuildFlags: flags,
	}, "./...")
	if err != nil {
		return nil, fmt.Errorf("load packages: %w", err)
	}

	if err := findError(root, pkgs); err != nil {
		return nil, err
	}

	c := collector{root: root, seen: map[string]bool{}}
	for _, pkg := range pkgs {
		if err := c.addPackage(pkg); err != nil {
			return nil, err
		}
	}

	return c.sorted(), nil
}

func moduleRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve folder: %w", err)
	}

	root, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("open folder: %w", err)
	}

	_, err = os.Stat(filepath.Join(root, "go.mod"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w in %s", domain.ErrNoGoMod, dir)
	}

	if err != nil {
		return "", fmt.Errorf("open go.mod: %w", err)
	}

	return root, nil
}

// buildFlags は、利用者の GOFLAGS に -mod=mod があっても、go.mod と go.sum が書き換わらないようにする。
// modules.txt のない vendor は go mod vendor が作ったものではないので、使わない。go の既定に任せると、使おうとして止まる。
// modules.txt があれば、使うかどうかを go の既定に任せる。-mod=mod は既定より優先されるので、そのときは使うと決める。
func buildFlags(ctx context.Context, root string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "go", "env", "GOWORK", "GOFLAGS")
	cmd.Dir = root

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}

	work, goflags, _ := strings.Cut(string(out), "\n")

	vendor := filepath.Join(root, "vendor")
	if filepath.IsAbs(work) && exists(vendor) {
		// go.work があると、go はモジュールの vendor ではなく、go.work の隣の vendor を使う。
		// モジュールに vendor がなければ、隣の vendor を調べず、いつも -mod=readonly にする
		vendor = filepath.Join(filepath.Dir(work), "vendor")
	}

	if !exists(filepath.Join(vendor, "modules.txt")) {
		return []string{"-mod=readonly"}, nil
	}

	if strings.Contains(goflags, "-mod=mod") {
		return []string{"-mod=vendor"}, nil
	}

	return nil, nil
}

func exists(name string) bool {
	_, err := os.Stat(name)

	return err == nil
}

// findError は、最も原因に近いエラーを 1 つ返す。
// go の出した文にはコードの中身が入ることがあるので、場所と種類だけを伝える。
func findError(root string, pkgs []*packages.Package) error {
	reasons := []struct {
		kind packages.ErrorKind
		err  error
	}{
		{packages.ParseError, errSyntax},
		{packages.TypeError, errType},
		{packages.ListError, errList},
		{packages.UnknownError, errList},
	}

	for _, reason := range reasons {
		for _, pkg := range pkgs {
			i := slices.IndexFunc(pkg.Errors, func(e packages.Error) bool { return e.Kind == reason.kind })
			if i < 0 {
				continue
			}

			place := strings.TrimPrefix(pkg.Errors[i].Pos, root+string(filepath.Separator))

			return fmt.Errorf("read package %s: %w (%s)", pkg.PkgPath, reason.err, cmp.Or(place, "no position"))
		}
	}

	return nil
}

type collector struct {
	root     string
	seen     map[string]bool
	analysis domain.Analysis
}

// addPackage は、まだ見ていないファイルの中身だけを足す。
// テストがあると、go/packages は同じファイルを、テストなしとテスト込みの 2 つのパッケージで返す。
func (c *collector) addPackage(pkg *packages.Package) error {
	path := pkg.PkgPath
	if path == pkg.ForTest+"_test" {
		path = pkg.ForTest
	}

	files := map[string]string{}

	for _, name := range pkg.GoFiles {
		// go が自動で作るテストの main は、ビルドのキャッシュにある
		if filepath.Dir(name) != pkg.Dir || c.seen[name] {
			continue
		}

		file, err := c.relative(name)
		if err != nil {
			return err
		}

		c.seen[name] = true
		files[name] = file
		c.analysis.Files = append(c.analysis.Files, domain.File{Path: file, Package: path})
	}

	if len(files) == 0 {
		return nil
	}

	dir, err := c.relative(pkg.Dir)
	if err != nil {
		return err
	}

	c.analysis.Packages = append(c.analysis.Packages, domain.Package{Path: path, Dir: dir})

	for _, syntax := range pkg.Syntax {
		src, ok := locate(pkg.Fset, syntax, files)
		if !ok {
			continue
		}

		if err := c.addDecls(src, syntax, pkg.TypesInfo); err != nil {
			return err
		}
	}

	return nil
}

func (c *collector) relative(name string) (string, error) {
	rel, err := filepath.Rel(c.root, name)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}

	return filepath.ToSlash(rel), nil
}

func (c *collector) addDecls(src source, syntax *ast.File, info *types.Info) error {
	for _, decl := range syntax.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			fn, ok := info.Defs[decl.Name].(*types.Func)
			if !ok {
				return fmt.Errorf("%w: %s:%d", errNoDefinition, src.file, src.line(decl.Pos()))
			}

			c.analysis.Functions = append(c.analysis.Functions, newFunction(src, decl, fn))

		case *ast.GenDecl:
			c.analysis.Types = append(c.analysis.Types, newTypes(src, decl)...)
		}
	}

	return nil
}

func (c *collector) sorted() *domain.Analysis {
	a := &c.analysis

	slices.SortFunc(a.Packages, func(x, y domain.Package) int { return cmp.Compare(x.Path, y.Path) })

	a.Packages = slices.Compact(a.Packages)

	slices.SortFunc(a.Files, func(x, y domain.File) int { return cmp.Compare(x.Path, y.Path) })
	slices.SortStableFunc(a.Functions, func(x, y domain.Function) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.StartLine, y.StartLine))
	})
	slices.SortStableFunc(a.Types, func(x, y domain.Type) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line))
	})

	return a
}

// source は、構文木の位置を、リポジトリのファイルと行に直す。
type source struct {
	fset     *token.FileSet
	file     string
	adjusted bool
}

// locate は、syntax が files のどれかを調べる。
// 生成されたファイルの //line は生成元を指すので、ふだんは従わない。
// cgo を使うファイルだけは、書き換えた写しがキャッシュにあるので、//line に従って元のファイルへ戻す。
func locate(fset *token.FileSet, syntax *ast.File, files map[string]string) (source, bool) {
	for _, adjusted := range []bool{false, true} {
		if file, ok := files[fset.PositionFor(syntax.Package, adjusted).Filename]; ok {
			return source{fset: fset, file: file, adjusted: adjusted}, true
		}
	}

	return source{}, false
}

func (s source) line(pos token.Pos) int {
	return s.fset.PositionFor(pos, s.adjusted).Line
}

func newFunction(src source, decl *ast.FuncDecl, fn *types.Func) domain.Function {
	receiver := ""
	if decl.Recv != nil {
		receiver = types.ExprString(decl.Recv.List[0].Type)
	}

	return domain.Function{
		FullName:  fn.FullName(),
		Name:      decl.Name.Name,
		Receiver:  receiver,
		File:      src.file,
		StartLine: src.line(decl.Pos()),
		EndLine:   src.line(decl.End()),
		Comment:   comment(decl.Doc),
	}
}

func newTypes(src source, decl *ast.GenDecl) []domain.Type {
	var found []domain.Type

	for _, spec := range decl.Specs {
		spec, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}

		doc := spec.Doc
		if !decl.Lparen.IsValid() {
			doc = decl.Doc
		}

		found = append(found, domain.Type{
			Name:    spec.Name.Name,
			File:    src.file,
			Line:    src.line(spec.Pos()),
			Comment: comment(doc),
		})
	}

	return found
}

func comment(doc *ast.CommentGroup) string {
	return strings.TrimSuffix(doc.Text(), "\n")
}
