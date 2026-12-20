package usecase

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ErrBadCommit は、コミットの名前の形でないものを渡されたこと。
var ErrBadCommit = errors.New("not a commit name")

// SHA-1 と SHA-256 の長さ
const (
	commitBytes       = 20
	commitBytesSHA256 = 32
)

// ChangedFiles は、変更したファイルの一覧（DIF-04）。Err は、比べられない理由で、比べられれば nil にする。
type ChangedFiles struct {
	Files []domain.ChangedFile
	Err   error
}

// Files は、Comparison の Compared の 2 つのコミットの間で変わったファイルを返す。解析の結果は要らない。
// 登録していなければ ErrProjectNotFound を、コミットの名前でなければ ErrBadCommit を返す。
func (u *CompareUsecase) Files(ctx context.Context, id string, commits CommitPair) (ChangedFiles, error) {
	project, err := u.projectOf(id, commits)
	if err != nil {
		return ChangedFiles{}, err
	}

	changes, err := u.git.Changes(ctx, project.Dir, commits.Base, commits.Head)

	switch {
	case isIncomparable(err):
		return ChangedFiles{Err: err}, nil
	case err != nil:
		return ChangedFiles{}, fmt.Errorf("list changed files of %s: %w", id, err)
	}

	return ChangedFiles{Files: changes.Files}, nil
}

// Diff は、Files が返すファイルのうち、ShownPath が path のものの差分を返す。なければ domain.ErrNotChanged を返す。ほかのエラーは Files と同じ。
func (u *CompareUsecase) Diff(
	ctx context.Context,
	id string,
	commits CommitPair,
	path string,
) (domain.FileDiff, error) {
	project, err := u.projectOf(id, commits)
	if err != nil {
		return domain.FileDiff{}, err
	}

	diff, err := u.git.Diff(ctx, project.Dir, commits.Base, commits.Head, path)
	if err != nil {
		return domain.FileDiff{}, fmt.Errorf("read diff in %s: %w", id, err)
	}

	return diff, nil
}

func (u *CompareUsecase) projectOf(id string, commits CommitPair) (domain.Project, error) {
	// 名前の形だけを git に渡せば、オプションにも、ブランチや中身を指す書き方にもならない
	if !isCommitName(commits.Base) || !isCommitName(commits.Head) {
		return domain.Project{}, ErrBadCommit
	}

	return findProject(u.store.Projects, id)
}

func isCommitName(name string) bool {
	found, err := hex.DecodeString(name)

	return err == nil && (len(found) == commitBytes || len(found) == commitBytesSHA256)
}
