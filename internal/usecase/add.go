package usecase

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var (
	// ErrFolderNotFound は、追加する場所が、この端末のフォルダとして見つからないことを表す。
	ErrFolderNotFound = errors.New("folder not found")
	// ErrRegistered は、追加するフォルダが、登録済みのプロジェクトと同じであることを表す。
	ErrRegistered = errors.New("folder already registered")
	// ErrURLNotSupported は、URL からの追加をまだ受け付けないことを表す。
	ErrURLNotSupported = errors.New("adding from a URL is not supported yet")
)

// FindGoModFunc は、dir とその下に、解析する go.mod があるかを確かめる。なければ domain.ErrNoGoMod を包んで返す。
type FindGoModFunc func(dir string, skip []string) error

// Add は、この端末のフォルダ location を、skip のフォルダを除いて解析するプロジェクトとして登録し、その ID を返す。
// location は、絶対パスか、~ から書いた場所にする。atlas を起動したフォルダは画面からわからないので、相対パスは受け付けない。
// 登録済みかは、リンクをたどった同じフォルダかで決め、保存するのは入れた場所のほうにする。
func (u *ProjectsUsecase) Add(location string, skip []string) (string, error) {
	location = strings.TrimSpace(location)
	if strings.Contains(location, "://") || strings.HasPrefix(location, "git@") ||
		strings.HasPrefix(location, "github.com/") {
		return "", ErrURLNotSupported
	}

	dir, err := u.folder(location)
	if err != nil {
		return "", err
	}

	var folders []string

	for _, folder := range skip {
		if folder = strings.TrimSpace(folder); folder != "" {
			folders = append(folders, folder)
		}
	}

	if err = u.findGoMod(dir, folders); err != nil {
		return "", fmt.Errorf("add %s: %w", dir, err)
	}

	// 2 回押されても、2 つ登録しないように、読んでから保存するまでを 1 つずつにする
	u.adding.Lock()
	defer u.adding.Unlock()

	projects, err := u.saved.Projects()
	if err != nil {
		return "", fmt.Errorf("add %s: %w", dir, err)
	}

	if slices.ContainsFunc(projects, func(p domain.Project) bool { return isSameFolder(p.Dir, dir) }) {
		return "", fmt.Errorf("add %s: %w", dir, ErrRegistered)
	}

	project := domain.Project{ID: freeID(projects, filepath.Base(dir)), Dir: dir, Skip: folders}
	if err = u.saved.SaveProjects(append(slices.Clip(projects), project)); err != nil {
		return "", fmt.Errorf("add %s: %w", dir, err)
	}

	return project.ID, nil
}

func (u *ProjectsUsecase) folder(location string) (string, error) {
	if rest, ok := strings.CutPrefix(location, "~"); ok && u.home != "" && (rest == "" || os.IsPathSeparator(rest[0])) {
		location = u.home + rest
	}

	if !filepath.IsAbs(location) {
		return "", ErrFolderNotFound
	}

	dir := filepath.Clean(location)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("add %s: %w", dir, ErrFolderNotFound)
	}

	return dir, nil
}

// リンク、末尾の区切り、macOS の大文字と小文字の違いがあっても、同じフォルダと見る
func isSameFolder(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(x, y)
}

// ID は、画面の URL と解析結果の保存に使うので、フォルダの名前が同じでも重ならないよう、後ろに番号を付ける
func freeID(projects []domain.Project, name string) string {
	taken := func(id string) bool {
		return slices.ContainsFunc(projects, func(p domain.Project) bool { return p.ID == id })
	}

	id := name
	for n := 2; taken(id); n++ {
		id = name + "-" + strconv.Itoa(n)
	}

	return id
}
