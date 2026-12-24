// Package store は、プロジェクト、解析結果、確認した印、読んだ記録、変えた読む順番を、端末のフォルダに保存する。
package store

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// 保存の形の版。保存する型を変えたら上げる。解析結果の型が変わっても、プロジェクトの一覧を読めるように分ける。
const (
	AnalysisVersion  uint32 = 10
	ProjectsVersion  uint32 = 4
	MarksVersion     uint32 = 2
	ReadVersion      uint32 = 1
	TourOrderVersion uint32 = 1
	// 中身の指紋のない印の版。今の中身と照らせないので、読むと空にする（DIF-11）
	marksVersionWithoutDigest uint32 = 1
	// プロジェクトの設定（SET-03）のない一覧の版。足したフィールドは、空のときに初めの値になるので、そのまま読む
	projectsVersionWithoutSettings uint32 = 3
)

const (
	folderMode   = 0o700
	fileMode     = 0o600
	projectsFile = "projects.gob"
	analysesDir  = "analyses"
	marksDir     = "marks"
	readDir      = "read"
	orderDir     = "order"
	reposDir     = "repos"
	tempDir      = "tmp"
	appDir       = "atlas-tool"
)

// tempPrefixes は、atlas が tempDir の下に作るフォルダの名前の始まり。
var tempPrefixes = []string{"clone-", "export-", "worktree-"}

var magic = [4]byte{'A', 'T', 'L', 'S'}

var (
	errVersion    = errors.New("unsupported save format version")
	errMagic      = errors.New("not a file saved by atlas-tool")
	errID         = errors.New("project id is empty")
	errNoAnalysis = errors.New("no analysis to save")
)

// Store は、1 つのフォルダに保存する。
type Store struct {
	dir string
}

// DefaultDir は、利用者の設定のフォルダの下にある、atlas-tool の保存先を返す。
// キャッシュのフォルダは OS が消すことがあり、作り直せない確認した印や設定も置くので使わない。
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find user config folder: %w", err)
	}

	return filepath.Join(base, appDir), nil
}

// New は、dir に保存する Store を返す。dir は、初めて保存するときに作る。
func New(dir string) *Store {
	return &Store{dir: dir}
}

// Open は、dir を作り、OS がたどる実際のフォルダに保存する Store を返す。
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, folderMode); err != nil {
		return nil, fmt.Errorf("create store folder: %w", err)
	}

	// filepath.Abs と filepath.Join は、リンクをたどる前に「..」を消してしまうので、作業フォルダを文字列でつなぐ
	if !filepath.IsAbs(dir) {
		wd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("find working folder: %w", err)
		}

		dir = wd + string(filepath.Separator) + dir
	}

	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve store folder: %w", err)
	}

	return New(resolved), nil
}

// ReposDir は、GitHub から取得したリポジトリを置くフォルダを返す。まだ作っていないこともある。
func (s *Store) ReposDir() string {
	return filepath.Join(s.dir, reposDir)
}

// TempDir は、atlas が動いている間だけ使う一時のフォルダを置く場所を返す。まだ作っていないこともある。
func (s *Store) TempDir() string {
	return filepath.Join(s.dir, tempDir)
}

// RemoveTemp は、強制終了した atlas が TempDir に残した一時のフォルダを消す。起動したときに呼ぶ。
// atlas が作る名前（usecase の clone-*、export-*、git の worktree-*）だけを消す。tmp の下のフォルダを登録した利用者のソースを消さないため。
func (s *Store) RemoveTemp() error {
	entries, err := os.ReadDir(s.TempDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read temporary folder: %w", err)
	}

	for _, e := range entries {
		if !slices.ContainsFunc(tempPrefixes, func(prefix string) bool { return strings.HasPrefix(e.Name(), prefix) }) {
			continue
		}

		if err := os.RemoveAll(filepath.Join(s.TempDir(), e.Name())); err != nil {
			return fmt.Errorf("remove temporary folder: %w", err)
		}
	}

	return nil
}

// MarkUnfinished は、プロジェクト id の解析を始めた印を置く。印は ClearUnfinished で消すまで残る。
// 中身のないファイルで、あるかないかだけを使うので、保存の形の版を付けない。
func (s *Store) MarkUnfinished(id string) error {
	path, err := s.unfinishedPath(id)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), folderMode); err != nil {
		return fmt.Errorf("create save folder: %w", err)
	}

	if err := os.WriteFile(path, nil, fileMode); err != nil {
		return fmt.Errorf("mark analysis of %s: %w", id, err)
	}

	return nil
}

// ClearUnfinished は、プロジェクト id の解析を始めた印を消す。印がなくてもエラーにしない。
func (s *Store) ClearUnfinished(id string) error {
	path, err := s.unfinishedPath(id)
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clear analysis mark of %s: %w", id, err)
	}

	return nil
}

// Unfinished は、プロジェクト id の解析を始めた印があるかを返す。確かめられないときは、ないとする。
func (s *Store) Unfinished(id string) bool {
	path, err := s.unfinishedPath(id)
	if err != nil {
		return false
	}

	_, err = os.Lstat(path)

	return err == nil
}

// RemoveAnalysis は、プロジェクト id の解析結果、変更の前と後の解析結果、解析を始めた印を消す。なくてもエラーにしない。
func (s *Store) RemoveAnalysis(id string) error {
	path, err := s.analysisPath(id)
	if err != nil {
		return err
	}

	for _, path := range []string{path, comparedPath(path, domain.EndBefore), comparedPath(path, domain.EndAfter)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove analysis of %s: %w", id, err)
		}
	}

	return s.ClearUnfinished(id)
}

// SaveProjects は、プロジェクトの一覧を置き換える。
func (s *Store) SaveProjects(projects []domain.Project) error {
	return save(filepath.Join(s.dir, projectsFile), ProjectsVersion, projects)
}

// Projects は、保存したプロジェクトの一覧を返す。まだ保存していなければ、空を返す。
func (s *Store) Projects() ([]domain.Project, error) {
	var projects []domain.Project

	path := filepath.Join(s.dir, projectsFile)

	err := load(path, ProjectsVersion, &projects)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if errors.Is(err, errVersion) {
		var old []domain.Project
		if load(path, projectsVersionWithoutSettings, &old) == nil {
			return old, nil
		}
	}

	if err != nil {
		return nil, err
	}

	return projects, nil
}

// SaveAnalysis は、プロジェクト id の解析結果を置き換える。
func (s *Store) SaveAnalysis(id string, analysis *domain.Analysis) error {
	path, err := s.analysisPath(id)
	if err != nil {
		return err
	}

	return saveAnalysis(path, analysis)
}

// Analysis は、プロジェクト id の解析結果を返す。
// 保存していなければ fs.ErrNotExist を、保存の形の版が今と違えば domain.ErrOutdatedAnalysis を包んで返す。
func (s *Store) Analysis(id string) (*domain.Analysis, error) {
	path, err := s.analysisPath(id)
	if err != nil {
		return nil, err
	}

	return loadAnalysis(id, path)
}

// SaveCompared は、プロジェクト id の変更の end の解析結果を置き換える。前と後に 1 つずつだけ保存する。
func (s *Store) SaveCompared(id string, end domain.ChangeEnd, analysis *domain.Analysis) error {
	path, err := s.analysisPath(id)
	if err != nil {
		return err
	}

	return saveAnalysis(comparedPath(path, end), analysis)
}

// Compared は、プロジェクト id の変更の end の解析結果を返す。返すエラーは Analysis と同じ。
func (s *Store) Compared(id string, end domain.ChangeEnd) (*domain.Analysis, error) {
	path, err := s.analysisPath(id)
	if err != nil {
		return nil, err
	}

	return loadAnalysis(id, comparedPath(path, end))
}

// SaveMarks は、プロジェクト id の確認した印を置き換える。
func (s *Store) SaveMarks(id string, marks []domain.Mark) error {
	path, err := s.projectPath(marksDir, id)
	if err != nil {
		return err
	}

	return save(path, MarksVersion, marks)
}

// Marks は、プロジェクト id の確認した印を返す。まだ保存していなければ、空を返す。
// 版が今と違えば、空とせずにエラーにする。空として扱うと、次に印を付けたときに、作り直せない印が消えるからである。
// 中身の指紋のない前の版は、どれも今の中身と照らせず、出すことがないので、空にする。
func (s *Store) Marks(id string) ([]domain.Mark, error) {
	path, err := s.projectPath(marksDir, id)
	if err != nil {
		return nil, err
	}

	var marks []domain.Mark

	err = load(path, MarksVersion, &marks)
	if errors.Is(err, fs.ErrNotExist) ||
		errors.Is(err, errVersion) && load(path, marksVersionWithoutDigest, &[]domain.Mark{}) == nil {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return marks, nil
}

// RemoveMarks は、プロジェクト id の確認した印を消す。なくてもエラーにしない。
func (s *Store) RemoveMarks(id string) error {
	path, err := s.projectPath(marksDir, id)
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove marks of %s: %w", id, err)
	}

	return nil
}

// SaveReadFiles は、プロジェクト id の読む順番で読んだファイルを置き換える（TUR-06）。
func (s *Store) SaveReadFiles(id string, files []string) error {
	path, err := s.projectPath(readDir, id)
	if err != nil {
		return err
	}

	return save(path, ReadVersion, files)
}

// ReadFiles は、プロジェクト id の読む順番で読んだファイルを返す。まだ保存していなければ、空を返す。
// 版が今と違えば、確認した印と同じく、空とせずにエラーにする。
func (s *Store) ReadFiles(id string) ([]string, error) {
	path, err := s.projectPath(readDir, id)
	if err != nil {
		return nil, err
	}

	var files []string

	err = load(path, ReadVersion, &files)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return files, nil
}

// RemoveReadFiles は、プロジェクト id の読んだ記録を消す。なくてもエラーにしない。
func (s *Store) RemoveReadFiles(id string) error {
	path, err := s.projectPath(readDir, id)
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove read files of %s: %w", id, err)
	}

	return nil
}

// SaveTourOrder は、プロジェクト id の変えた読む順番を置き換える（TUR-06）。
func (s *Store) SaveTourOrder(id string, order domain.TourOrder) error {
	path, err := s.projectPath(orderDir, id)
	if err != nil {
		return err
	}

	return save(path, TourOrderVersion, order)
}

// TourOrder は、プロジェクト id の変えた読む順番を返す。まだ保存していなければ、空を返す。
// 版が今と違えば、読んだ記録と同じく、空とせずにエラーにする。
func (s *Store) TourOrder(id string) (domain.TourOrder, error) {
	path, err := s.projectPath(orderDir, id)
	if err != nil {
		return domain.TourOrder{}, err
	}

	var order domain.TourOrder

	err = load(path, TourOrderVersion, &order)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.TourOrder{}, nil
	}

	if err != nil {
		return domain.TourOrder{}, err
	}

	return order, nil
}

// RemoveTourOrder は、プロジェクト id の変えた読む順番を消す。なくてもエラーにしない。
func (s *Store) RemoveTourOrder(id string) error {
	path, err := s.projectPath(orderDir, id)
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove tour order of %s: %w", id, err)
	}

	return nil
}

func (s *Store) analysisPath(id string) (string, error) {
	return s.projectPath(analysesDir, id)
}

func (s *Store) projectPath(dir, id string) (string, error) {
	if id == "" {
		return "", errID
	}

	// ID をそのまま名前にすると、macOS では大文字と小文字や正規化だけが違う ID が、同じファイルになる。
	sum := sha256.Sum256([]byte(id))

	return filepath.Join(s.dir, dir, hex.EncodeToString(sum[:])+".gob"), nil
}

func (s *Store) unfinishedPath(id string) (string, error) {
	path, err := s.analysisPath(id)
	if err != nil {
		return "", err
	}

	return strings.TrimSuffix(path, ".gob") + ".unfinished", nil
}

// comparedPath は、path にプロジェクトの解析結果を保存するときの、変更の end の解析結果の場所を返す。
func comparedPath(path string, end domain.ChangeEnd) string {
	return strings.TrimSuffix(path, ".gob") + "." + string(end) + ".gob"
}

func saveAnalysis(path string, analysis *domain.Analysis) error {
	if analysis == nil {
		return errNoAnalysis
	}

	return save(path, AnalysisVersion, analysis)
}

func loadAnalysis(id, path string) (*domain.Analysis, error) {
	var analysis domain.Analysis

	err := load(path, AnalysisVersion, &analysis)
	if errors.Is(err, errVersion) {
		return nil, fmt.Errorf("open analysis of %s: %w", id, domain.ErrOutdatedAnalysis)
	}

	if err != nil {
		return nil, err
	}

	return &analysis, nil
}

// 同じフォルダの一時ファイルに書いてから名前を変えるので、途中で止まっても前の内容が残る。
//
//nolint:gosec // path は Store が組み立てる。プロジェクトの id は projectPath でハッシュにしている
func save(path string, version uint32, value any) (err error) {
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, folderMode); err != nil {
		return fmt.Errorf("create save folder: %w", err)
	}

	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}

	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()

	w := bufio.NewWriter(f)
	header := binary.BigEndian.AppendUint32(magic[:], version)

	if _, err = w.Write(header); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	if err = gob.NewEncoder(w).Encode(value); err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}

	if err = w.Flush(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	if err = f.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", path, err)
	}

	if err = f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}

	if err = os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

func load(path string, version uint32, value any) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	r := bufio.NewReader(f)

	var header [8]byte
	if _, err = io.ReadFull(r, header[:]); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	if !bytes.Equal(header[:4], magic[:]) {
		return fmt.Errorf("read %s: %w", path, errMagic)
	}

	if v := binary.BigEndian.Uint32(header[4:]); v != version {
		return fmt.Errorf("read %s: %w %d", path, errVersion, v)
	}

	if err = gob.NewDecoder(r).Decode(value); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}

	return nil
}
