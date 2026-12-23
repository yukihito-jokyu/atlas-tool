package usecase

import (
	"errors"
	"fmt"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ErrNotInTour は、読んだとして送られたファイルが、保存した解析結果の読む順番にないことを表す。
var ErrNotInTour = errors.New("file not in the tour")

// Tour は、id のプロジェクトの保存した解析結果から、初めて読む人がファイルを読む順番を返す（TUR-01〜TUR-03）。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Tour(id string) ([]domain.TourFile, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return nil, fmt.Errorf("read tour of %s: %w", id, err)
	}

	return domain.Tour(analysis), nil
}

// ReadFiles は、id のプロジェクトの読む順番で読んだファイルを、読んだ順に返す（TUR-04、TUR-06）。
// 登録していなければ ErrProjectNotFound を返す。
func (u *ProjectsUsecase) ReadFiles(id string) ([]string, error) {
	if err := u.registered(id); err != nil {
		return nil, fmt.Errorf("read files read in %s: %w", id, err)
	}

	files, err := u.saved.ReadFiles(id)
	if err != nil {
		return nil, fmt.Errorf("read files read in %s: %w", id, err)
	}

	return files, nil
}

// MarkRead は、id のプロジェクトで、path のファイルを読んだとする。何度送っても、同じ記録になる。
// 登録していなければ ErrProjectNotFound を返し、外した後に記録を残さない。使える解析結果がなければ ErrNotAnalyzed を、
// path がその読む順番になければ ErrNotInTour を返す。
func (u *ProjectsUsecase) MarkRead(id, path string) error {
	// 確認した印と同じく、続けて送った 2 つと、一覧から外すのとを、1 つずつにする
	u.adding.Lock()
	defer u.adding.Unlock()

	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return fmt.Errorf("mark %s read in %s: %w", path, id, err)
	}

	if !slices.ContainsFunc(domain.Tour(analysis), func(f domain.TourFile) bool { return f.Path == path }) {
		return fmt.Errorf("mark %s read in %s: %w", path, id, ErrNotInTour)
	}

	files, err := u.saved.ReadFiles(id)
	if err != nil {
		return fmt.Errorf("mark %s read in %s: %w", path, id, err)
	}

	if slices.Contains(files, path) {
		return nil
	}

	if err = u.saved.SaveReadFiles(id, append(files, path)); err != nil {
		return fmt.Errorf("mark %s read in %s: %w", path, id, err)
	}

	return nil
}
