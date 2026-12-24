package gosource

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 利用者が go telemetry on にしていると、go は数えた値を telemetry.go.dev に送るプロセスを別に立て、その設定も取得する。
// GO_TELEMETRY_CHILD=2 は、そのプロセスから動いた go の印で、これがあると go は立てない。手元で数えるのは続く。
const noTelemetryUpload = "GO_TELEMETRY_CHILD=2"

var (
	errBroken     = errors.New("broken file")
	errNoFolder   = errors.New("no such folder")
	errSameModule = errors.New("same module path in two go.mod files")
	errReplace    = errors.New("different replace for the same module in two go.mod files")
	errRenamed    = errors.New("module replaced under another module path")
)

type module struct {
	dir     string
	path    string
	version string
	require []moduleVersion
	replace []replacement
}

type moduleVersion struct{ Path, Version string }

type replacement struct{ Old, New moduleVersion }

// FindGoMod は、Load と同じ決まりで dir とその下を探し、解析する go.mod が 1 つでもあれば nil を返す。
// なければ domain.ErrNoGoMod を、dir がなければ fs.ErrNotExist を包んで返す。go を動かさないので、go がなくても使える。
func FindGoMod(dir string, skip []string) error {
	root, err := resolveFolder(dir)
	if err != nil {
		return err
	}

	found := false

	err = walkGoMods(root, skip, func(dir string) error {
		if isMarker(dir) {
			return nil
		}

		found = true

		return fs.SkipAll
	})

	switch {
	case err != nil:
		return err
	case !found:
		return fmt.Errorf("%w in %s", domain.ErrNoGoMod, root)
	default:
		return nil
	}
}

// OutsideWorkspace は、dir からの folders（/ で区切る）のうち、そこで go を動かすと go.work を使い、
// その use にそこのモジュールがないので、go が始める前に止まるものを返す。
// どの go.work が効くかは、go がそのフォルダから上へ探し、環境の GOWORK でも変わるので、フォルダごとに go env で聞く。
// 聞けないフォルダは、返さない。
func OutsideWorkspace(ctx context.Context, dir string, folders []string) []string {
	var outside []string

	for _, folder := range folders {
		out, err := runGo(ctx, filepath.Join(dir, filepath.FromSlash(folder)), "env", "GOWORK", "GOMOD")
		if err != nil {
			continue
		}

		file, mod, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		if !filepath.IsAbs(file) || !filepath.IsAbs(mod) || mod == os.DevNull {
			continue
		}

		var work struct{ Use []usedFolder }
		if readJSON(ctx, dir, &work, "work", "edit", "-json", file) != nil {
			continue
		}

		isUsed := slices.ContainsFunc(work.Use, func(use usedFolder) bool {
			used := use.DiskPath
			if !filepath.IsAbs(used) {
				used = filepath.Join(filepath.Dir(file), used)
			}

			return isSameFolder(used, filepath.Dir(mod))
		})
		if !isUsed {
			outside = append(outside, folder)
		}
	}

	return outside
}

func findModules(ctx context.Context, root string, skip []string) ([]module, error) {
	var dirs []string

	err := walkGoMods(root, skip, func(dir string) error {
		dirs = append(dirs, dir)

		return nil
	})
	if err != nil {
		return nil, err
	}

	if len(dirs) == 0 {
		return nil, fmt.Errorf("%w in %s", domain.ErrNoGoMod, root)
	}

	first := dirs[0]

	dirs = slices.DeleteFunc(dirs, isMarker)
	if len(dirs) == 0 {
		return nil, fmt.Errorf("read %s: %w", goModFile(root, first), errBroken)
	}

	return readModules(ctx, root, dirs)
}

func walkGoMods(root string, skip []string, found func(dir string) error) error {
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case name != root && entry.IsDir() &&
			(isUnlisted(entry.Name()) || domain.IsSkipped(fromRoot(root, name), skip)):
			return filepath.SkipDir
		case err == nil && name != root && !entry.IsDir() && entry.Name() == "go.mod":
			return found(filepath.Dir(name))
		}

		return err
	})
	if err != nil {
		return fmt.Errorf("find go.mod: %w", err)
	}

	return nil
}

// 中身のない go.mod は、そのフォルダを ./... から外す印として置かれる。空白とコメントだけのものも、go は同じに扱う。
func isMarker(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}

	for line := range strings.Lines(string(raw)) {
		if line = strings.Trim(line, " \t\r\n"); line != "" && !strings.HasPrefix(line, "//") {
			return false
		}
	}

	return true
}

func isUnlisted(name string) bool {
	return name == "vendor" || name == "testdata" || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")
}

func fromRoot(root, name string) string {
	return filepath.ToSlash(strings.TrimPrefix(name, root))
}

func readModules(ctx context.Context, root string, dirs []string) ([]module, error) {
	modules := make([]module, 0, len(dirs))

	for _, dir := range dirs {
		var mod struct {
			Module  moduleVersion
			Go      string
			Require []moduleVersion
			Replace []replacement
		}

		if err := readJSON(ctx, dir, &mod, "mod", "edit", "-json", "go.mod"); err != nil {
			return nil, fmt.Errorf("read %s: %w", goModFile(root, dir), err)
		}

		if mod.Module.Path == "" {
			return nil, fmt.Errorf("read %s: %w", goModFile(root, dir), errBroken)
		}

		modules = append(modules, module{
			dir: dir, path: mod.Module.Path, version: mod.Go,
			require: mod.Require, replace: absolute(dir, mod.Replace),
		})
	}

	return modules, nil
}

// 読めなかったテストだけのパッケージのように、ファイルが 1 つも解析結果に入らなかったパッケージは数えない。
func analyzedModules(modules []module, pkgs []*packages.Package, analyzed map[string]string) []module {
	return slices.DeleteFunc(slices.Clone(modules), func(m module) bool {
		return !slices.ContainsFunc(pkgs, func(p *packages.Package) bool {
			return p.Module != nil && p.Module.Path == m.path &&
				slices.ContainsFunc(p.GoFiles, func(name string) bool { return analyzed[name] != "" })
		})
	})
}

// go の版を書いていない go.mod は、go/version が正しくない版として最も古く扱うので、ほかに版があれば選ばれない。
func newestGoVersion(modules []module) string {
	newest := ""

	for _, m := range modules {
		if version.Compare("go"+m.version, "go"+newest) > 0 {
			newest = m.version
		}
	}

	return newest
}

func readJSON(ctx context.Context, dir string, to any, args ...string) error {
	out, err := runGo(ctx, dir, args...)
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && ctx.Err() == nil {
		return errBroken
	}

	if err != nil {
		return err
	}

	if err = json.Unmarshal(out, to); err != nil {
		return fmt.Errorf("go %s: %w", args[0], err)
	}

	return nil
}

func runGo(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), noTelemetryUpload)

	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, fmt.Errorf("go %s: %w", args[0], domain.ErrNoGo)
	}

	if err != nil {
		return nil, fmt.Errorf("go %s: %w", args[0], cmp.Or(ctx.Err(), err))
	}

	return out, nil
}

func goModFile(root, dir string) string {
	return relativeName(root, filepath.Join(dir, "go.mod"))
}

func relativeName(root, name string) string {
	if rel, err := filepath.Rel(root, name); err == nil {
		return filepath.ToSlash(rel)
	}

	return name
}

func absolute(dir string, replaces []replacement) []replacement {
	for i, r := range replaces {
		if r.New.Version == "" && !filepath.IsAbs(r.New.Path) {
			replaces[i].New.Path = filepath.Join(dir, r.New.Path)
		}
	}

	return replaces
}

const ownerOnly = 0o600

type usedFolder struct{ DiskPath string }

type workspace struct {
	file        string
	version     string
	use         []string
	replace     []replacement
	sum         []byte
	notAnalyzed []module
	isReadAsIs  bool
}

func readEnv(ctx context.Context, dir string) (string, string, error) {
	out, err := runGo(ctx, dir, "env", "GOWORK", "GOFLAGS")
	if err != nil {
		return "", "", err
	}

	file, goflags, _ := strings.Cut(string(out), "\n")
	if !filepath.IsAbs(file) {
		file = ""
	}

	return file, goflags, nil
}

func (w workspace) uses(dir string) bool {
	return slices.ContainsFunc(w.use, func(used string) bool { return isSameFolder(used, dir) })
}

func (r repository) readWorkspace(ctx context.Context, file string) (workspace, error) {
	if file == "" {
		return workspace{}, nil
	}

	var work struct {
		Go      string
		Use     []usedFolder
		Replace []replacement
	}

	if err := readJSON(ctx, r.dir, &work, "work", "edit", "-json", file); err != nil {
		return workspace{}, fmt.Errorf("read go.work: %w", err)
	}

	dir := filepath.Dir(file)
	found := workspace{file: file, version: work.Go, replace: absolute(dir, work.Replace)}

	for _, use := range work.Use {
		used := use.DiskPath
		if !filepath.IsAbs(used) {
			used = filepath.Join(dir, used)
		}

		resolved, resolveErr := filepath.EvalSymlinks(used)
		if resolveErr != nil {
			return workspace{}, fmt.Errorf("read go.work: %w: %s", errNoFolder, used)
		}

		found.use = append(found.use, resolved)
	}

	var err error

	found.sum, err = os.ReadFile(file + ".sum")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return workspace{}, fmt.Errorf("read go.work.sum: %w", err)
	}

	others := slices.DeleteFunc(slices.Clone(found.use), func(dir string) bool {
		return slices.ContainsFunc(r.modules, func(m module) bool { return m.dir == dir })
	})

	if found.notAnalyzed, err = readModules(ctx, r.root, others); err != nil {
		return workspace{}, err
	}

	return found, nil
}

type joined struct {
	dir      string
	modules  []module
	replaces []replacement
}

func (j joined) file() string { return filepath.Join(j.dir, "go.work") }

// 利用者の go.work をそのまま使うと、go が隣の go.work.sum に書き込むことがある。
func writeWorkspace(root string, found []module, user workspace) (joined, error) {
	all := slices.Concat(found, user.notAnalyzed)
	replaces := user.replaces(all)
	rest := undecided(all, replaces)

	err := cmp.Or(checkNames(root, all), checkRenamed(root, found, rest, replaces), checkReplaces(root, rest, replaces))
	if err != nil {
		return joined{}, fmt.Errorf("join modules: %w", err)
	}

	dir, err := os.MkdirTemp("", "atlas-")
	if err != nil {
		return joined{}, fmt.Errorf("create go.work: %w", err)
	}

	work := joined{dir: dir, modules: all, replaces: replaces}

	err = errors.Join(
		os.WriteFile(work.file(), format(user.version, all, replaces), ownerOnly),
		os.WriteFile(filepath.Join(dir, "go.work.sum"), user.sum, ownerOnly),
	)
	if err != nil {
		return joined{}, errors.Join(fmt.Errorf("create go.work: %w", err), os.RemoveAll(dir))
	}

	return work, nil
}

// どの go.mod で止まったかは、go の出した文にしか書かれないので、1 つだけの go.work に書き換えて確かめる。
func (j joined) findStopped(ctx context.Context, root string) error {
	stops := func(m module, replaces []replacement, args ...string) bool {
		if os.WriteFile(j.file(), format("", []module{m}, replaces), ownerOnly) != nil {
			return false
		}

		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir = m.dir
		cmd.Env = append(cmd.Environ(), noTelemetryUpload, "GOWORK="+j.file())

		exit := (*exec.ExitError)(nil)

		return errors.As(cmd.Run(), &exit) && ctx.Err() == nil
	}

	// 依存の先まで読むと、止まるモジュールを require しただけのモジュールでも止まるので、先に go.mod だけを読む。
	for _, m := range j.modules {
		if stops(m, nil, "list", readonly, "-m") {
			return fmt.Errorf("%w: %s", errList, goModFile(root, m.dir))
		}
	}

	for _, m := range j.modules {
		if stops(m, j.replaces, "list", readonly, "-e", everyPackage) {
			return fmt.Errorf("%w: %s", errList, goModFile(root, m.dir))
		}
	}

	return errList
}

func checkNames(root string, all []module) error {
	dirs := map[string]string{}

	for _, m := range all {
		if dirs[m.path] != "" {
			return fmt.Errorf("%w: %s, %s", errSameModule, goModFile(root, dirs[m.path]), goModFile(root, m.dir))
		}

		dirs[m.path] = m.dir
	}

	return nil
}

func (w workspace) replaces(all []module) []replacement {
	dirs := map[string]string{}
	for _, m := range all {
		dirs[m.path] = m.dir
	}

	// go は、use したモジュールを、すべての版でまとめて置き換える replace が go.work にあると止まる。
	decided := slices.DeleteFunc(slices.Clone(w.replace), func(r replacement) bool {
		return r.Old.Version == "" && dirs[r.Old.Path] != ""
	})

	point := func(old moduleVersion) {
		dir := dirs[old.Path]
		if dir != "" && !slices.ContainsFunc(decided, func(r replacement) bool { return r.Old == old }) {
			decided = append(decided, replacement{Old: old, New: moduleVersion{Path: dir}})
		}
	}

	for _, m := range all {
		// go は、use したモジュールでも、require に書かれた版の go.mod を取りに行くことがあり、公開されていないと止まる。
		for _, r := range m.require {
			point(r)
		}

		// go は、go.work に 1 つの版でも replace があるモジュールなら、go.mod どうしの版のない replace の食い違いで止まらない。
		for _, r := range m.replace {
			point(moduleVersion{Path: r.Old.Path, Version: cmp.Or(r.Old.Version, anyVersion(r.Old.Path))})
		}
	}

	return decided
}

// 名前の末尾が /v2 なら、go は v2 の版しか受け付けない。
func anyVersion(path string) string {
	major := regexp.MustCompile(`(?:/|^gopkg\.in/.*\.)(v\d+)$`).FindStringSubmatch(path)
	if major == nil {
		return "v0.0.0"
	}

	return major[1] + ".0.0"
}

func undecided(all []module, replaces []replacement) []module {
	rest := slices.Clone(all)

	for i, m := range rest {
		rest[i].replace = slices.DeleteFunc(slices.Clone(m.replace), func(inMod replacement) bool {
			return slices.ContainsFunc(replaces, func(r replacement) bool {
				return r.Old == inMod.Old || r.Old == moduleVersion{Path: inMod.Old.Path}
			})
		})
	}

	return rest
}

// 見つけたモジュールを別の名前で置き換えていると、同じファイルが 2 つの名前で読まれ、呼び出しの先が関数の表と合わなくなる。
// 置き換えられる側も手元にあれば、go は replace の先ではなく手元のコードを読む。
func checkRenamed(root string, found, all []module, replaces []replacement) error {
	used := slices.Clone(replaces)

	for _, m := range all {
		used = append(used, m.replace...)
	}

	used = slices.DeleteFunc(used, func(r replacement) bool {
		return r.New.Version != "" || slices.ContainsFunc(all, func(m module) bool { return m.path == r.Old.Path })
	})

	for _, m := range found {
		if slices.ContainsFunc(used, func(r replacement) bool { return isSameFolder(r.New.Path, m.dir) }) {
			return fmt.Errorf("%w: %s", errRenamed, goModFile(root, m.dir))
		}
	}

	return nil
}

func isSameFolder(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(x, y)
}

func checkReplaces(root string, all []module, replaces []replacement) error {
	// go は、go.work に別の版の replace だけがあるとき、require された版の食い違いでだけ止まる。
	isRead := func(old moduleVersion) bool {
		return !slices.ContainsFunc(replaces, func(r replacement) bool { return r.Old.Path == old.Path }) ||
			slices.ContainsFunc(all, func(m module) bool { return slices.Contains(m.require, old) })
	}

	type origin struct {
		dir string
		to  moduleVersion
	}

	first := map[moduleVersion]origin{}

	for _, m := range all {
		for _, r := range m.replace {
			if _, ok := first[r.Old]; !ok {
				first[r.Old] = origin{m.dir, r.New}
			}

			if first[r.Old].to != r.New && isRead(r.Old) {
				return fmt.Errorf("%w: %s, %s", errReplace, goModFile(root, first[r.Old].dir), goModFile(root, m.dir))
			}
		}
	}

	return nil
}

func format(oldest string, all []module, replaces []replacement) []byte {
	// go は、go.work の go の版が、どのモジュールの版よりも低いと止まる。
	newest := cmp.Or(oldest, "1.18")

	for _, m := range all {
		if version.Compare("go"+m.version, "go"+newest) > 0 {
			newest = m.version
		}
	}

	out := fmt.Appendf(nil, "go %s\n", newest)
	for _, m := range all {
		out = fmt.Appendf(out, "use %s\n", strconv.Quote(m.dir))
	}

	for _, r := range replaces {
		out = fmt.Appendf(out, "replace %s => %s\n", r.Old.format(), r.New.format())
	}

	return out
}

func (v moduleVersion) format() string {
	return strconv.Quote(v.Path) + " " + v.Version
}
