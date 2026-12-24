// Package gosource は、Go のリポジトリのソースコードを読み、解析結果を作る。
package gosource

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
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

// NeedExportFile がないと、NeedDeps のときの go list は、embed などの誤りを出さない。
const loadMode = packages.NeedName |
	packages.NeedFiles |
	packages.NeedCompiledGoFiles |
	packages.NeedImports |
	packages.NeedDeps |
	packages.NeedExportFile |
	packages.NeedForTest |
	packages.NeedSyntax |
	packages.NeedTypes |
	packages.NeedTypesInfo |
	packages.NeedModule

const (
	everyPackage = "./..."
	readonly     = "-mod=readonly"
)

var (
	errSyntax       = errors.New("syntax error")
	errList         = errors.New("go list failed")
	errNoDefinition = errors.New("function has no type information")
)

// Load は、dir とその下にある Go のモジュールのすべてを、テストも含めて 1 つの結果に解析する。
// 下の skip と go の決まりで除いた残りに go.mod がなければ domain.ErrNoGoMod を、dir がなければ fs.ErrNotExist を、
// PATH に go がなければ domain.ErrNoGo を包んで返す。
// モジュールが 2 つ以上あるか、1 つでも利用者の go.work の use になければ、利用者の go.work に足りないモジュールを足した workspace として読む。
// 外の依存の版は全体で 1 つにそろい、モジュールの vendor は使わない。1 つの workspace にできなければ、エラーを返す。
// 読めないパッケージがあれば、Unreadable に入れて、残りを解析する。取得できなかった依存は、Missing に入れる。go がフォルダをたどりきれなければ、エラーを返す。
//
// skip には、解析しないフォルダを書く。途中に / のない名前（testdata/）は、どの階層のフォルダにも当たる。
// 途中か先頭に / があれば（internal/db/）、dir からの場所として読む。最後の / は、あってもなくても同じ。
// 当たるフォルダがない指定と、空の指定は、何も除かない。
// 当たるフォルダの壊れたパッケージは、残したパッケージが直接 import しているものだけを Unreadable に入れる。
// go は ./... に vendor、testdata、_ か . で始まるフォルダを含めないので、それらは skip になくても結果に入らない。
func Load(ctx context.Context, dir string, skip []string) (*domain.Analysis, error) {
	return LoadWithProgress(ctx, dir, domain.Scope{Skip: skip}, func(domain.Progress) {})
}

// LoadWithProgress は、Load と同じく scope.Skip を除いて解析し、段階に入るたびに、進み具合を report で知らせる。
// scope.SkipTests なら、テストのファイルを読まない（SET-03）。
func LoadWithProgress(
	ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
) (*domain.Analysis, error) {
	skip := scope.Skip

	report(domain.Progress{Stage: domain.StageReadFiles})

	root, err := resolveFolder(dir)
	if err != nil {
		return nil, err
	}

	modules, err := findModules(ctx, root, skip)
	if err != nil {
		return nil, err
	}

	r := repository{root: root, dir: root, modules: modules, packages: map[string]bool{}, tests: !scope.SkipTests}
	if scope.SkipTests {
		if r.overlay, err = hiddenTests(root); err != nil {
			return nil, err
		}
	}

	if len(modules) == 1 {
		r.dir = modules[0].dir
	}

	pkgs, work, err := r.load(ctx)
	if err != nil {
		return nil, err
	}

	r.work = work
	r.modules = append(r.modules, work.notAnalyzed...)

	// ここから先は、ほかのプロセスを動かさず、ctx を見ない go/ssa と vta を使う。
	// 大きなリポジトリでは数十秒かかるので、止めたら待たずに返る。残った処理は、atlas が終わるときに一緒に終わる
	type result struct {
		analysis *domain.Analysis
		err      error
	}

	done := make(chan result, 1)

	go func() {
		analysis, err := r.analyze(pkgs, modules, skip, report)
		done <- result{analysis, err}
	}()

	select {
	case res := <-done:
		if res.err != nil {
			return nil, res.err
		}

		return res.analysis, nil

	case <-ctx.Done():
		return nil, fmt.Errorf("analyze packages: %w", ctx.Err())
	}
}

func (r repository) analyze(
	pkgs []*packages.Package, modules []module, skip []string, report func(domain.Progress),
) (*domain.Analysis, error) {
	missing := r.findMissing(pkgs, skip)
	pkgs, unreadable := r.splitUnreadable(pkgs, skip)

	c := collector{
		root:       r.root,
		files:      map[string]string{},
		uses:       map[reference]bool{},
		values:     map[token.Pos]code{token.NoPos: {}},
		functions:  map[token.Position]domain.Function{},
		fields:     map[token.Position]*pendingField{},
		satisfying: methodSetsOf(pkgs).satisfying(pkgs),
	}
	c.analysis.Unreadable = unreadable
	c.analysis.Missing = missing

	progress := domain.Progress{Stage: domain.StageFindFunctions, Files: countFiles(pkgs)}
	report(progress)

	for _, pkg := range pkgs {
		if err := c.addPackage(pkg); err != nil {
			return nil, err
		}
	}

	if r.tests {
		if err := c.addExcludedTests(pkgs); err != nil {
			return nil, err
		}
	}

	progress.Stage, progress.Functions = domain.StageTraceCalls, len(c.analysis.Functions)
	report(progress)

	found := findTargets(pkgs, c.files)
	c.addCalls(found)
	c.addEntries(found)

	progress.Stage, progress.Calls = domain.StageMatchTests, len(c.analysis.Calls)
	report(progress)

	c.addRequests()

	analysis := c.sorted()
	analysis.GoVersion = newestGoVersion(analyzedModules(modules, pkgs, c.files))

	return analysis, nil
}

// addPackage と同じく、テストなしとテスト込みの 2 つのパッケージにある同じファイルは、1 つと数える。
func countFiles(pkgs []*packages.Package) int {
	files := map[string]bool{}

	for _, pkg := range pkgs {
		for _, name := range pkg.GoFiles {
			files[name] = true
		}
	}

	return len(files)
}

func resolveFolder(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve folder: %w", err)
	}

	root, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("open folder: %w", err)
	}

	return root, nil
}

func (r repository) load(ctx context.Context) ([]*packages.Package, workspace, error) {
	config := &packages.Config{
		Context: ctx, Mode: loadMode, Dir: r.dir, Tests: r.tests, Overlay: r.overlay,
		Env: append(exec.CommandContext(ctx, "go").Environ(), noTelemetryUpload),
	}

	file, goflags, err := readEnv(ctx, r.dir)
	if err != nil {
		return nil, workspace{}, err
	}

	user, err := r.readWorkspace(ctx, file)
	if err != nil {
		return nil, workspace{}, err
	}

	var work joined

	// 効いている go.work の use にないモジュールは、1 つだけでも、go がそのままでは読まない。
	if len(r.modules) == 1 && (file == "" || user.uses(r.dir)) {
		user.isReadAsIs = true

		if config.BuildFlags, err = buildFlags(r.dir, file, goflags); err != nil {
			return nil, workspace{}, err
		}
	} else {
		if work, err = writeWorkspace(r.root, r.modules, user); err != nil {
			return nil, workspace{}, err
		}
		defer os.RemoveAll(work.dir)

		config.Env = append(config.Env, "GOWORK="+work.file())
		config.BuildFlags = []string{readonly}
	}

	// -trimpath があると、go は cgo の写しを置き場所によらず使い回し、写しの //line が先に写したフォルダを指す。
	config.BuildFlags = append(config.BuildFlags, "-trimpath=false")

	patterns := make([]string, 0, len(r.modules))
	for _, m := range r.modules {
		patterns = append(patterns, "."+fromRoot(r.dir, m.dir)+"/...")
	}

	pkgs, err := packages.Load(config, patterns...)

	failed := errList
	if err != nil {
		failed = work.findStopped(ctx, r.root)
	}

	if ctx.Err() != nil {
		return nil, workspace{}, fmt.Errorf("load packages: %w", ctx.Err())
	}

	// go の出した文には go.mod やコードの中身が入ることがあるので、エラーに入れない。
	// go は、フォルダを途中までしかたどれないと、指定そのものを名前にしたパッケージを返す。
	isPattern := func(pkg *packages.Package) bool { return strings.HasSuffix(pkg.ID, "/...") }
	if err != nil || slices.ContainsFunc(pkgs, isPattern) {
		return nil, workspace{}, fmt.Errorf("load packages: %w", failed)
	}

	return pkgs, user, nil
}

// buildFlags は、利用者の GOFLAGS に -mod=mod があっても、go.mod と go.sum が書き換わらないようにする。
// modules.txt のない vendor は go mod vendor が作ったものではないので、使わない。go の既定に任せると、使おうとして止まる。
func buildFlags(root, work, goflags string) ([]string, error) {
	inWork := work != ""
	if inWork {
		// go.work があると、go はモジュールの vendor ではなく、go.work の隣の vendor を使う。
		root = filepath.Dir(work)
	}

	list := filepath.Join(root, "vendor", "modules.txt")
	if !exists(list) {
		return []string{readonly}, nil
	}

	if !strings.Contains(goflags, "-mod=mod") {
		return nil, nil
	}

	modules, err := os.ReadFile(list)
	if err != nil {
		return nil, fmt.Errorf("read vendor/modules.txt: %w", err)
	}

	// go は、go mod vendor と go work vendor のうち、今の動き方に合うほうで作った vendor だけを使う。
	if strings.HasPrefix(string(modules), "## workspace") != inWork {
		return []string{readonly}, nil
	}

	return []string{"-mod=vendor"}, nil
}

func isSkipped(fromRoot string, skip []string) bool {
	return slices.ContainsFunc(skip, func(folder string) bool {
		folder = strings.TrimSuffix(folder, "/")
		if strings.Contains(folder, "/") {
			folder = filepath.ToSlash(filepath.Clean(folder))

			return strings.HasPrefix(fromRoot+"/", "/"+strings.TrimPrefix(folder, "/")+"/")
		}

		return strings.Contains(fromRoot+"/", "/"+folder+"/")
	})
}

func exists(name string) bool {
	_, err := os.Stat(name)

	return err == nil
}

type collector struct {
	root     string
	files    map[string]string
	uses     map[reference]bool
	bodies   []body
	initials []body
	values   map[token.Pos]code
	refs     []pendingRef
	fields   map[token.Position]*pendingField
	// satisfying は、interface を満たすために型に求められるメソッドの、宣言の場所（HOT-08）。
	satisfying map[token.Position]bool
	// functions は、関数とメソッドの名前を書いた場所ごとの Function。
	functions map[token.Position]domain.Function
	analysis  domain.Analysis
}

type reference struct {
	file string
	used *token.File
}

// テストがあると、go/packages は同じファイルを、テストなしとテスト込みの 2 つのパッケージで返す。
func (c *collector) addPackage(pkg *packages.Package) error {
	path := packagePath(pkg)
	files := map[string]string{}

	for _, name := range pkg.GoFiles {
		if c.files[name] != "" {
			continue
		}

		file, err := c.relative(name)
		if err != nil {
			return err
		}

		c.files[name] = file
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
		if err := c.addSyntax(pkg, syntax, files); err != nil {
			return err
		}
	}

	return nil
}

// テストを読まないときは、テストのファイルをビルドの条件で外して読むので、呼ばない。
func (c *collector) addExcludedTests(pkgs []*packages.Package) error {
	added := map[string]bool{}

	for _, pkg := range pkgs {
		for _, name := range pkg.IgnoredFiles {
			if !strings.HasSuffix(name, "_test.go") || added[name] {
				continue
			}

			file, err := c.relative(name)
			if err != nil {
				return err
			}

			added[name] = true

			c.analysis.ExcludedTests = append(
				c.analysis.ExcludedTests, domain.File{Path: file, Package: packagePath(pkg)},
			)
		}
	}

	slices.SortFunc(c.analysis.ExcludedTests, func(x, y domain.File) int { return cmp.Compare(x.Path, y.Path) })

	return nil
}

func (c *collector) addSyntax(pkg *packages.Package, syntax *ast.File, files map[string]string) error {
	src, err := readSource(pkg.Fset, syntax, files)
	if err != nil || src.file == "" {
		return err
	}

	for _, spec := range src.syntax.Imports {
		c.analysis.Imports = append(c.analysis.Imports, domain.Import{
			File:    src.file,
			Package: strings.Trim(spec.Path.Value, "\"`"),
			Line:    src.line(spec.Pos()),
		})
	}

	for node := range ast.Preorder(syntax) {
		ident, ok := node.(*ast.Ident)
		if !ok || pkg.TypesInfo.Uses[ident] == nil {
			continue
		}

		used := pkg.Fset.File(pkg.TypesInfo.Uses[ident].Pos())
		if used == nil {
			continue
		}

		c.uses[reference{file: src.file, used: used}] = true

		// cgo の写しの構文木は、行と列が元のファイルとずれる
		if src.syntax != syntax {
			continue
		}

		c.addRef(src, ident, pkg.TypesInfo.Uses[ident], used)

		if field, ok := pkg.TypesInfo.Uses[ident].(*types.Var); ok && field.IsField() {
			c.addFieldUse(src, field, used)
		}
	}

	return c.addDecls(src, syntax, pkg.TypesInfo)
}

func (c *collector) relative(name string) (string, error) {
	rel, err := filepath.Rel(c.root, name)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}

	return filepath.ToSlash(rel), nil
}

func (c *collector) addDecls(src source, syntax *ast.File, info *types.Info) error {
	var typed []*ast.FuncDecl

	for _, decl := range syntax.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			typed = append(typed, decl)
		case *ast.GenDecl:
			c.addValues(src, decl, info)
		}
	}

	for _, decl := range src.syntax.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			var fn *types.Func
			if len(typed) > 0 {
				fn, _ = info.Defs[typed[0].Name].(*types.Func)
			}

			if fn == nil {
				return fmt.Errorf("%w: %s:%d", errNoDefinition, src.file, src.line(decl.Pos()))
			}

			function := newFunction(src, decl, fn)
			function.Satisfies = c.satisfying[src.fset.PositionFor(fn.Pos(), false)]
			c.analysis.Functions = append(c.analysis.Functions, function)
			c.functions[src.fset.PositionFor(fn.Pos(), false)] = function

			if typed[0].Body != nil {
				in := code{root: typed[0].Body, info: info}
				c.bodies = append(
					c.bodies,
					body{code: in, src: src, decl: decl, typed: typed[0], caller: fn.FullName()},
				)
			}

			typed = typed[1:]

		case *ast.GenDecl:
			c.analysis.Types = append(c.analysis.Types, newTypes(src, decl)...)
		}
	}

	return nil
}

func (c *collector) addValues(src source, decl *ast.GenDecl, info *types.Info) {
	for _, spec := range decl.Specs {
		spec, ok := spec.(*ast.ValueSpec)
		if !ok || len(spec.Values) == 0 {
			continue
		}

		for i, name := range spec.Names {
			value := spec.Values[min(i, len(spec.Values)-1)]
			c.values[name.Pos()] = code{root: value, info: info}
		}

		for _, value := range spec.Values {
			c.initials = append(c.initials, body{root: value, info: info, src: src})
		}
	}
}

func (c *collector) sorted() *domain.Analysis {
	a := &c.analysis
	c.addRefs()
	c.addFields()

	for ref := range c.uses {
		if used, _ := locate(ref.used, c.files); used != "" && used != ref.file {
			a.Uses = append(a.Uses, domain.Use{File: ref.file, UsedFile: used})
		}
	}

	slices.SortFunc(a.Packages, func(x, y domain.Package) int { return cmp.Compare(x.Path, y.Path) })

	a.Packages = slices.Compact(a.Packages)

	slices.SortFunc(a.Files, func(x, y domain.File) int { return cmp.Compare(x.Path, y.Path) })
	slices.SortStableFunc(a.Functions, func(x, y domain.Function) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.StartLine, y.StartLine))
	})
	slices.SortStableFunc(a.Types, func(x, y domain.Type) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line))
	})
	slices.SortStableFunc(a.Imports, func(x, y domain.Import) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line))
	})
	slices.SortFunc(a.Uses, func(x, y domain.Use) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.UsedFile, y.UsedFile))
	})
	slices.SortStableFunc(a.Calls, func(x, y domain.Call) int { return cmp.Compare(x.File, y.File) })
	slices.SortStableFunc(a.Entries, func(x, y domain.Entry) int { return cmp.Compare(x.File, y.File) })

	a.NameUses = domain.NameUses(a)

	return a
}

type source struct {
	fset   *token.FileSet
	file   string
	syntax *ast.File
	// text は、syntax を読んだファイルの中身。
	text []byte
}

// cgo を使うファイルの構文木は写しのもので、行が元のファイルとずれるので、元のファイルを読み直す。
func readSource(fset *token.FileSet, syntax *ast.File, files map[string]string) (source, error) {
	whole := fset.File(syntax.FileStart)
	file, name := locate(whole, files)

	if file == "" {
		return source{}, nil
	}

	if name != whole.Name() {
		var err error
		if syntax, err = parser.ParseFile(fset, name, nil, parser.ParseComments); err != nil {
			return source{}, fmt.Errorf("read %s: %w", file, errSyntax)
		}
	}

	text, err := os.ReadFile(name)
	if err != nil {
		return source{}, fmt.Errorf("read %s: %w", file, err)
	}

	return source{fset: fset, file: file, syntax: syntax, text: text}, nil
}

// cgo が書き換えた写しは、この行からが元の中身で、直前の //line が元のファイルを指す。
const cgoSourceLine = 4

func locate(whole *token.File, files map[string]string) (string, string) {
	start := whole.LineStart(min(cgoSourceLine, whole.LineCount()))

	for _, adjusted := range []bool{false, true} {
		name := whole.PositionFor(start, adjusted).Filename
		if file := files[name]; file != "" {
			return file, name
		}
	}

	return "", ""
}

// 生成されたファイルの //line は生成元を指すので、従わない。
func (s source) line(pos token.Pos) int {
	return s.fset.PositionFor(pos, false).Line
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
		Digest:    src.digest(decl),
	}
}

// digest は、func から閉じ括弧までの中身の指紋を返す。
func (s source) digest(decl *ast.FuncDecl) string {
	start, end := s.fset.PositionFor(decl.Pos(), false).Offset, s.fset.PositionFor(decl.End(), false).Offset
	if start < 0 || start > end || end > len(s.text) {
		return ""
	}

	sum := sha256.Sum256(s.text[start:end])

	return hex.EncodeToString(sum[:])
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

// hiddenTests は、root の下のテストのファイルを、ビルドしないファイルの中身に置き換えるものを返す。
// go list は、テストを読まなくてもテストのファイルを読み、名前の順で最初のファイルからパッケージの名前を決め、誤りを本体に入れるからである。
func hiddenTests(root string) (map[string][]byte, error) {
	overlay := map[string][]byte{}

	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case name != root && entry.IsDir() && isUnlisted(entry.Name()):
			return filepath.SkipDir
		case !entry.IsDir() && strings.HasSuffix(entry.Name(), "_test.go"):
			overlay[name] = []byte("//go:build ignore\n\npackage ignore\n")
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("find test files: %w", err)
	}

	return overlay, nil
}
