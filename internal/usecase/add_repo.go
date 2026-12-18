package usecase

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const reposMode = 0o700

// addRepo は、GitHub のリポジトリを、端末の git の権限で保存先の下に取得して登録する。
// 途中で失敗したら、取得したフォルダを消し、登録しない。
// 入れた URL には資格情報が入るおそれがあるので、エラーに含めない。
func (u *ProjectsUsecase) addRepo(ctx context.Context, location, branch string, folders []string) (string, error) {
	repo, err := domain.ParseGitHubURL(location)
	if err != nil {
		return "", fmt.Errorf("add repository: %w", err)
	}

	name := repo.Owner + "/" + repo.Name

	projects, err := u.saved.Projects()
	if err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	if isRegisteredRepo(projects, repo) {
		return "", fmt.Errorf("add %s: %w", name, ErrRepoRegistered)
	}

	if err = errors.Join(os.MkdirAll(u.repos, reposMode), os.MkdirAll(u.temp, reposMode)); err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	// 取得し終えるまでは一時のフォルダに置き、強制終了で残っても、次の起動で一時のフォルダごと消す
	dir, err := os.MkdirTemp(u.temp, "clone-*")
	if err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	defer func() {
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}()

	if err = u.fetch(ctx, repo.CloneURL(), branch, dir); err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	if err = u.findGoMod(dir, folders); errors.Is(err, domain.ErrNoGoMod) {
		return "", fmt.Errorf("add %s: %w", name, ErrRepoNoGoMod)
	} else if err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	// 取得は時間がかかるので、ほかの追加を待たせないよう、取得の後で確かめ直してから保存するまでを 1 つずつにする
	u.adding.Lock()
	defer u.adding.Unlock()

	if projects, err = u.saved.Projects(); err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	if isRegisteredRepo(projects, repo) {
		return "", fmt.Errorf("add %s: %w", name, ErrRepoRegistered)
	}

	if err = ctx.Err(); err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	// 一覧から外したプロジェクトのフォルダが残っていることも、macOS で大文字と小文字だけが違う名前もあるので、フォルダがあれば使わない
	id := freeID(projects, repo.Name, func(id string) bool {
		_, statErr := os.Lstat(filepath.Join(u.repos, id))

		return !errors.Is(statErr, fs.ErrNotExist)
	})

	// 名前を変えてから保存する。間で止まっても残るのは登録のないフォルダだけで、次の追加は番号を変えて避ける
	cloned := filepath.Join(u.repos, id)
	if err = os.Rename(dir, cloned); err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	dir = cloned

	project := domain.Project{ID: id, Dir: cloned, URL: repo.CloneURL(), Branch: branch, Skip: folders}
	if err = u.saved.SaveProjects(append(slices.Clip(projects), project)); err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	dir = ""

	return id, nil
}

func (u *ProjectsUsecase) fetch(ctx context.Context, url, branch, dir string) error {
	fetching, cancel := context.WithTimeout(ctx, fetchLimit)
	defer cancel()

	err := u.git.Clone(fetching, url, branch, dir)
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrFetchTimeout
	}

	return err
}

// https と ssh、末尾の .git、大文字と小文字が違っても、同じリポジトリと見る
func isRegisteredRepo(projects []domain.Project, repo domain.GitHubRepo) bool {
	return slices.ContainsFunc(projects, func(p domain.Project) bool {
		saved, err := domain.ParseGitHubURL(p.URL)

		return err == nil && saved.Same(repo)
	})
}
