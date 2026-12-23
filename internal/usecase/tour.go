package usecase

import (
	"errors"
	"fmt"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ErrNotInTour は、読んだとして、または並べるとして送られたファイルが、保存した解析結果の読む順番にないことを表す。
var ErrNotInTour = errors.New("file not in the tour")

// TourView は、読む順番の画面に出す順番（TUR-01〜TUR-05）。
type TourView struct {
	// Files は、読む順番。利用者が変えていれば、変えた順番にする。
	Files []domain.TourFile
	// Original は、解析の結果から作った順番。変えた順番を戻すときに使う。
	Original []domain.TourFile
}

// Tour は、id のプロジェクトの保存した解析結果から、初めて読む人がファイルを読む順番を返す（TUR-01〜TUR-03）。
// 変えた順番を保存していれば、それに並べ替える（TUR-05、TUR-06）。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) Tour(id string) (TourView, error) {
	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return TourView{}, fmt.Errorf("read tour of %s: %w", id, err)
	}

	order, err := u.saved.TourOrder(id)
	if err != nil {
		return TourView{}, fmt.Errorf("read tour of %s: %w", id, err)
	}

	tour := domain.Tour(analysis)

	return TourView{Files: domain.Arrange(tour, order), Original: tour}, nil
}

// ArrangeTour は、id のプロジェクトの読む順番を、files をこの順に並べ、removed を外したものにして保存し、並べた順番を返す
// （TUR-05、TUR-06）。どちらにもないファイルは、外さずに後ろに足す。files が解析から作った順番と同じなら、
// 保存してある順番を消し、解析の順番に戻す。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
// files が空か、読む順番にないファイルか、同じファイルを 2 度含むか、removed と同じファイルを含めば、ErrNotInTour を返す。
func (u *ProjectsUsecase) ArrangeTour(id string, files, removed []string) (TourView, error) {
	// 読んだ印と同じく、続けて送った 2 つと、一覧から外すのとを、1 つずつにする
	u.adding.Lock()
	defer u.adding.Unlock()

	analysis, err := u.savedAnalysis(id)
	if err != nil {
		return TourView{}, fmt.Errorf("arrange tour of %s: %w", id, err)
	}

	tour := domain.Tour(analysis)

	order, ok := domain.NewTourOrder(tour, files, removed)
	if !ok {
		return TourView{}, fmt.Errorf("arrange tour of %s: %w", id, ErrNotInTour)
	}

	if slices.EqualFunc(tour, files, func(f domain.TourFile, path string) bool {
		return f.Path == path
	}) {
		err = u.saved.RemoveTourOrder(id)
	} else {
		err = u.saved.SaveTourOrder(id, order)
	}

	if err != nil {
		return TourView{}, fmt.Errorf("arrange tour of %s: %w", id, err)
	}

	return TourView{Files: domain.Arrange(tour, order), Original: tour}, nil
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
