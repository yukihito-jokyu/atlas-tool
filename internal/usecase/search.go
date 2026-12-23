package usecase

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	// 画面が種類ごとに出す候補の数（SCH-03）
	shownHits = 5
	// 同時に読むファイルの数
	searchWorkers = 4
)

// CodeHit は、探した言葉を含む行と、そのファイル（SCH-01）。
type CodeHit struct {
	File string
	Line int
	Text string
	// Test は、テストのファイルの行であること。
	Test bool
}

// CodeSearch は、コードの中から探した結果。
type CodeSearch struct {
	// Hits は、テストのファイルを後ろにし、ファイル、行の順に並べた、初めの 5 件。
	Hits []CodeHit
	// Count は、言葉を含むすべての行の数。
	Count int
	// Unread は、Code と同じ理由で読めず、探していないファイルの数。
	Unread int
}

type fileHits struct {
	hits   []domain.CodeHit
	count  int
	unread bool
}

// SearchCode は、id のプロジェクトの保存した解析結果にあるすべてのファイルの、Code が読む中身から、texts のどれかを含む行を探す。
// ファイルは Code と同じ決まりで読む。ctx が切れると、途中でやめて ctx のエラーを返す。
// 登録していなければ ErrProjectNotFound を、使える解析結果がなければ ErrNotAnalyzed を返す。
func (u *ProjectsUsecase) SearchCode(ctx context.Context, id string, texts []string) (CodeSearch, error) {
	project, analysis, err := u.savedProject(id)
	if err != nil {
		return CodeSearch{}, fmt.Errorf("search code of %s: %w", id, err)
	}

	files := slices.Clone(analysis.Files)
	slices.SortFunc(files, func(a, b domain.File) int { return cmp.Compare(a.Path, b.Path) })
	// テストは後ろにまとめる
	slices.SortStableFunc(files, func(a, b domain.File) int {
		switch {
		case a.IsTest() == b.IsTest():
			return 0
		case a.IsTest():
			return 1
		default:
			return -1
		}
	})

	// フォルダが消えたときも、読めないファイルとして知らせる
	source, err := u.openSource(ctx, project, analysis)
	if errors.Is(err, ErrCodeUnreadable) {
		return CodeSearch{Unread: len(files)}, nil
	}

	if err != nil {
		return CodeSearch{}, fmt.Errorf("search code of %s: %w", id, err)
	}

	defer source.close()

	found := searchFiles(ctx, source, files, domain.NewCodeQuery(texts))

	if err = ctx.Err(); err != nil {
		return CodeSearch{}, fmt.Errorf("search code of %s: %w", id, err)
	}

	return mergeHits(files, found), nil
}

// searchFiles は、files と同じ順に、ファイルごとの結果を返す。ctx が切れると、残りのファイルを読まずに返る。
func searchFiles(ctx context.Context, source codeSource, files []domain.File, query domain.CodeQuery) []fileHits {
	found := make([]fileHits, len(files))

	var (
		taken   atomic.Int64
		working sync.WaitGroup
	)

	for range searchWorkers {
		working.Go(func() {
			for ctx.Err() == nil {
				i := int(taken.Add(1)) - 1
				if i >= len(files) {
					return
				}

				src, _, err := source.read(files[i].Path)
				if err != nil {
					found[i].unread = true

					continue
				}

				found[i].hits, found[i].count = query.Lines(src, shownHits)
			}
		})
	}

	working.Wait()

	return found
}

func mergeHits(files []domain.File, found []fileHits) CodeSearch {
	var search CodeSearch

	for i, file := range found {
		search.Count += file.count

		if file.unread {
			search.Unread++
		}

		for _, hit := range file.hits[:min(len(file.hits), shownHits-len(search.Hits))] {
			search.Hits = append(search.Hits, CodeHit{
				File: files[i].Path, Line: hit.Line, Text: hit.Text, Test: files[i].IsTest(),
			})
		}
	}

	return search
}
