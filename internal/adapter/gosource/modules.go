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
	"slices"
	"strconv"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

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

func findModules(ctx context.Context, root string, skip []string) ([]module, error) {
	var dirs []string

	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case name != root && entry.IsDir() && (isUnlisted(entry.Name()) || isSkipped(fromRoot(root, name), skip)):
			return filepath.SkipDir
		case err == nil && name != root && !entry.IsDir() && entry.Name() == "go.mod":
			dirs = append(dirs, filepath.Dir(name))
		}

		return err
	})
	if err != nil {
		return nil, fmt.Errorf("find go.mod: %w", err)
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

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w", args[0], cmp.Or(ctx.Err(), err))
	}

	return out, nil
}

func goModFile(root, dir string) string {
	name := filepath.Join(dir, "go.mod")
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
	version string
	use     []string
	replace []replacement
	sum     []byte
}

func readWorkspace(ctx context.Context, root string) (workspace, error) {
	out, err := runGo(ctx, root, "env", "GOWORK")
	if err != nil {
		return workspace{}, err
	}

	file := strings.TrimSpace(string(out))
	if !filepath.IsAbs(file) {
		return workspace{}, nil
	}

	var work struct {
		Go      string
		Use     []usedFolder
		Replace []replacement
	}

	if err = readJSON(ctx, root, &work, "work", "edit", "-json", file); err != nil {
		return workspace{}, fmt.Errorf("read go.work: %w", err)
	}

	dir := filepath.Dir(file)
	found := workspace{version: work.Go, replace: absolute(dir, work.Replace)}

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

	found.sum, err = os.ReadFile(strings.TrimSuffix(file, ".work") + ".work.sum")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return workspace{}, fmt.Errorf("read go.work.sum: %w", err)
	}

	return found, nil
}

// 利用者の go.work をそのまま使うと、go が隣の go.work.sum に書き込むことがある。
func writeWorkspace(ctx context.Context, root string, found []module) (string, error) {
	user, err := readWorkspace(ctx, root)
	if err != nil {
		return "", err
	}

	outside := slices.DeleteFunc(user.use, func(dir string) bool {
		return slices.ContainsFunc(found, func(m module) bool { return m.dir == dir })
	})

	others, err := readModules(ctx, root, outside)
	if err != nil {
		return "", err
	}

	all := slices.Concat(found, others)
	replaces := slices.Clone(user.replace)

	for _, m := range all {
		replaces = append(replaces, m.replace...)
	}

	err = cmp.Or(checkNames(root, all), checkRenamed(root, found, replaces), checkReplaces(root, all, user.replace))
	if err != nil {
		return "", fmt.Errorf("join modules: %w", err)
	}

	dir, err := os.MkdirTemp("", "atlas-")
	if err != nil {
		return "", fmt.Errorf("create go.work: %w", err)
	}

	err = errors.Join(
		os.WriteFile(filepath.Join(dir, "go.work"), user.format(all), ownerOnly),
		os.WriteFile(filepath.Join(dir, "go.work.sum"), user.sum, ownerOnly),
	)
	if err != nil {
		return "", errors.Join(fmt.Errorf("create go.work: %w", err), os.RemoveAll(dir))
	}

	return dir, nil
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

// 見つけたモジュールを別の名前で置き換えていると、同じファイルが 2 つの名前で読まれ、呼び出しの先が関数の表と合わなくなる。
func checkRenamed(root string, found []module, replaces []replacement) error {
	for _, m := range found {
		for _, r := range replaces {
			if r.New.Version == "" && r.Old.Path != m.path && isSameFolder(r.New.Path, m.dir) {
				return fmt.Errorf("%w: %s", errRenamed, goModFile(root, m.dir))
			}
		}
	}

	return nil
}

func isSameFolder(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(x, y)
}

func checkReplaces(root string, all []module, user []replacement) error {
	first := map[moduleVersion]string{}
	to := map[moduleVersion]moduleVersion{}

	for _, r := range user {
		to[r.Old] = r.New
	}

	for _, m := range all {
		for _, r := range m.replace {
			if _, ok := to[r.Old]; !ok {
				first[r.Old], to[r.Old] = m.dir, r.New
			}

			if first[r.Old] != "" && to[r.Old] != r.New {
				return fmt.Errorf("%w: %s, %s", errReplace, goModFile(root, first[r.Old]), goModFile(root, m.dir))
			}
		}
	}

	return nil
}

func (w workspace) format(all []module) []byte {
	// go は、go.work の go の版が、どのモジュールの版よりも低いと止まる。
	newest := cmp.Or(w.version, "1.18")
	dirs := map[string]string{}

	for _, m := range all {
		dirs[m.path] = m.dir

		if version.Compare("go"+m.version, "go"+newest) > 0 {
			newest = m.version
		}
	}

	// go は、use したモジュールを、すべての版でまとめて置き換える replace があると止まる。
	replaces := slices.DeleteFunc(w.replace, func(r replacement) bool { return dirs[r.Old.Path] != "" })

	// go は、use したモジュールでも、require に書かれた版の go.mod を取りに行くことがあり、公開されていないと止まる。
	for _, m := range all {
		for _, r := range m.require {
			to := replacement{Old: r, New: moduleVersion{Path: dirs[r.Path]}}
			if to.New.Path != "" && !slices.Contains(replaces, to) {
				replaces = append(replaces, to)
			}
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
