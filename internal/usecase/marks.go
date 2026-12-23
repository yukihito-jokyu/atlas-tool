package usecase

import (
	"fmt"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// Marked は、id のプロジェクトの scope で確認した印を返す（DIF-10）。登録していなければ ErrProjectNotFound を返す。
func (u *ProjectsUsecase) Marked(id string, scope domain.MarkScope) ([]domain.Mark, error) {
	marks, err := u.registeredMarks(id)
	if err != nil {
		return nil, fmt.Errorf("read marks of %s: %w", id, err)
	}

	return domain.MarkedIn(marks, scope), nil
}

// Mark は、id のプロジェクトで、mark を付けるか外す。登録していなければ ErrProjectNotFound を返し、外した後に印を残さない。
func (u *ProjectsUsecase) Mark(id string, mark domain.Mark, checked bool) error {
	// 続けて押した 2 つを並べて読み書きすると、片方の印が消える。一覧から外すのとも 1 つずつにし、外した後に書き戻さない
	u.adding.Lock()
	defer u.adding.Unlock()

	marks, err := u.registeredMarks(id)
	if err != nil {
		return fmt.Errorf("mark %s: %w", id, err)
	}

	if err = u.saved.SaveMarks(id, domain.WithMark(marks, mark, checked)); err != nil {
		return fmt.Errorf("mark %s: %w", id, err)
	}

	return nil
}

func (u *ProjectsUsecase) registeredMarks(id string) ([]domain.Mark, error) {
	if err := u.registered(id); err != nil {
		return nil, err
	}

	return u.saved.Marks(id)
}

// registered は、id のプロジェクトを登録していなければ ErrProjectNotFound を返す。
func (u *ProjectsUsecase) registered(id string) error {
	projects, err := u.saved.Projects()
	if err != nil {
		return err
	}

	if !slices.ContainsFunc(projects, func(p domain.Project) bool { return p.ID == id }) {
		return ErrProjectNotFound
	}

	return nil
}
