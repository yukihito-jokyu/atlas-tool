package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var (
	// ErrFolderNotFound は、追加する場所が、この端末のフォルダとして見つからないことを表す。
	ErrFolderNotFound = errors.New("folder not found")
	// ErrRegistered は、追加するフォルダが、登録済みのプロジェクトと同じであることを表す。
	ErrRegistered = errors.New("folder already registered")
	// ErrRepoRegistered は、追加する GitHub のリポジトリが、登録済みのプロジェクトと同じであることを表す。
	ErrRepoRegistered = errors.New("repository already registered")
	// ErrRepoNoGoMod は、取得したリポジトリに、解析する go.mod がないことを表す。
	ErrRepoNoGoMod = errors.New("go.mod not found in the repository")
	// ErrFetchTimeout は、リポジトリの取得が、決めた時間で終わらなかったことを表す。
	ErrFetchTimeout = errors.New("fetching the repository took too long")
)

// 大きなリポジトリでも終わり、ネットワークが止まったときに画面を待たせ続けない長さ
const fetchLimit = 10 * time.Minute

// FindGoModFunc は、dir とその下に、解析する go.mod があるかを確かめる。なければ domain.ErrNoGoMod を包んで返す。
type FindGoModFunc func(dir string, skip []string) error

// CloneFunc は、url のリポジトリを、空のフォルダ dir に取得する。branch が空なら既定のブランチにする。
// 取得できなければ domain の理由を、ctx が切れたら ctx のエラーを包んで返す。
type CloneFunc func(ctx context.Context, url, branch, dir string) error

// Add は、location のリポジトリを、skip のフォルダを除いて解析するプロジェクトとして登録し、その ID を返す。
// location は、GitHub の URL か、この端末のフォルダにする。branch は、URL から取得して解析するブランチで、空なら既定のブランチにする。
// フォルダは作業中のブランチのまま解析するので、branch を使わない。
func (u *ProjectsUsecase) Add(ctx context.Context, location, branch string, skip []string) (string, error) {
	location = strings.TrimSpace(location)
	folders := cleanFolders(skip)

	if strings.Contains(location, "://") || strings.HasPrefix(location, "git@") ||
		strings.HasPrefix(location, "github.com/") {
		branch = strings.TrimSpace(branch)
		// git がブランチの名前として受けない名前のブランチは、取得元にもない
		if branch != "" && !domain.IsBranchName(branch) {
			return "", fmt.Errorf("add repository: %w", domain.ErrBranchNotFound)
		}

		return u.addRepo(ctx, location, branch, folders)
	}

	return u.addFolder(location, folders)
}

// cleanFolders は、解析しないフォルダの指定から、前後の空白と空の指定を除き、末尾を / にそろえて、重なりを除く。
// 同じフォルダに当たる書き方を 1 つにそろえ、保存した結果を使えるかの比べ（ANA-17）で、解析し直さないようにする。
// gosource の isSkipped と同じく、/ を含む指定は根からの場所で、含まない指定はどこにあってもその名前のフォルダに当たる。
// 根からの場所で 1 つの名前になるもの（./gen など）は、名前の指定と分けるため、/ から書く。
// 根そのもの（a/.. など）と根より上（../x など）を指す指定は、どのフォルダにも当たらないので捨てる。
func cleanFolders(skip []string) []string {
	var folders []string

	for _, folder := range skip {
		folder = strings.TrimSuffix(strings.TrimSpace(folder), "/")
		isPlace := strings.Contains(folder, "/")

		if isPlace {
			folder = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(folder)), "/")
		}

		if folder == "" || folder == "." || folder == ".." || strings.HasPrefix(folder, "../") {
			continue
		}

		if isPlace && !strings.Contains(folder, "/") {
			folder = "/" + folder
		}

		if folder += "/"; !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}

	return folders
}

// フォルダは、絶対パスか、~ から書いた場所にする。atlas を起動したフォルダは画面からわからないので、相対パスは受け付けない。
// 登録済みかは、リンクをたどった同じフォルダかで決め、保存するのは入れた場所のほうにする。
func (u *ProjectsUsecase) addFolder(location string, folders []string) (string, error) {
	dir, err := u.folder(location)
	if err != nil {
		return "", err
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

	project := domain.Project{ID: freeID(projects, filepath.Base(dir), nil), Dir: dir, Skip: folders}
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

// ID は、画面の URL と解析結果の保存に使うので、フォルダの名前が同じでも重ならないよう、後ろに番号を付ける。
// inUse が true を返す ID も使わない。
func freeID(projects []domain.Project, name string, inUse func(id string) bool) string {
	taken := func(id string) bool {
		return slices.ContainsFunc(projects, func(p domain.Project) bool { return p.ID == id }) ||
			(inUse != nil && inUse(id))
	}

	id := name
	for n := 2; taken(id); n++ {
		id = name + "-" + strconv.Itoa(n)
	}

	return id
}
