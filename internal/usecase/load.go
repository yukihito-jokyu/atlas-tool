package usecase

import (
	"context"
	"fmt"
	"os"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const tempMode = 0o700

// commitLoader は、コミットを temp の下の一時のフォルダに書き出して解析し、解析が終われば消す。
type commitLoader struct {
	temp   string
	export ExportFunc
	load   LoadFunc
}

func (l commitLoader) loadCommit(
	ctx context.Context, project domain.Project, commit string, report func(domain.Progress),
) (*domain.Analysis, error) {
	if err := os.MkdirAll(l.temp, tempMode); err != nil {
		return nil, fmt.Errorf("write out %s: %w", commit, err)
	}

	into, err := os.MkdirTemp(l.temp, "export-*")
	if err != nil {
		return nil, fmt.Errorf("write out %s: %w", commit, err)
	}
	defer os.RemoveAll(into)

	dir, err := l.export(ctx, project.Dir, commit, into)
	if err != nil {
		return nil, fmt.Errorf("write out %s: %w", commit, err)
	}

	return l.load(ctx, dir, project.Scope(), report)
}

// OneAtATime は、load を、ほかの呼び出しが終わるのを待って 1 つずつ動かす LoadFunc を返す。
// 大きなリポジトリの解析はメモリを多く使うので、プロジェクトの解析と、変更の前と後の解析を同時に動かさない。
// 待つ間は、StageWaiting を report で知らせる。
func OneAtATime(load LoadFunc) LoadFunc {
	running := make(chan struct{}, 1)

	return func(
		ctx context.Context, dir string, scope domain.Scope, report func(domain.Progress),
	) (*domain.Analysis, error) {
		select {
		case running <- struct{}{}:
		default:
			report(domain.Progress{Stage: domain.StageWaiting})

			select {
			case running <- struct{}{}:
			case <-ctx.Done():
				return nil, fmt.Errorf("wait for another analysis: %w", ctx.Err())
			}
		}

		defer func() { <-running }()

		return load(ctx, dir, scope, report)
	}
}

func findProject(read func() ([]domain.Project, error), id string) (domain.Project, error) {
	projects, err := read()
	if err != nil {
		return domain.Project{}, fmt.Errorf("find project %s: %w", id, err)
	}

	i := slices.IndexFunc(projects, func(p domain.Project) bool { return p.ID == id })
	if i < 0 {
		return domain.Project{}, fmt.Errorf("find project %s: %w", id, ErrProjectNotFound)
	}

	return projects[i], nil
}
