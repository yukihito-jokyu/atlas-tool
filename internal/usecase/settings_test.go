package usecase

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// SET-03、PRJ-18。設定は、ほかのプロジェクトと登録の中身を変えずに、そのプロジェクトにだけ保存する
func TestSaveSettingsKeepsTheOtherProjects(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{
		{ID: "shop-api", Dir: "/src/shop-api", Branch: "dev", Skip: []string{"vendor/"}},
		{ID: "market-api", Dir: "/src/market-api"},
	}}
	projects := newProjects(saved, "")

	settings := ProjectSettings{
		Branch: " feature/pay ", Skip: []string{" internal/db/ ", "", "vendor/"}, SkipTests: true,
		Depth: "all", Period: domain.Churn1Year,
	}
	if err := projects.SaveSettings("shop-api", settings); err != nil {
		t.Fatal(err)
	}

	want := []domain.Project{
		{
			ID: "shop-api", Dir: "/src/shop-api", Branch: "feature/pay", Skip: []string{"internal/db/", "vendor/"},
			SkipTests: true, Depth: "all", Period: domain.Churn1Year,
		},
		saved.projects[1],
	}
	if !reflect.DeepEqual(saved.saved, want) {
		t.Errorf("saved %+v, want %+v", saved.saved, want)
	}

	saved.projects = saved.saved

	got, err := projects.Settings("shop-api")
	if err != nil {
		t.Fatal(err)
	}

	wantSettings := ProjectSettings{
		Branch:    "feature/pay",
		Skip:      []string{"internal/db/", "vendor/"},
		SkipTests: true,
		Depth:     "all",
		Period:    domain.Churn1Year,
	}
	if !reflect.DeepEqual(got, wantSettings) {
		t.Errorf("Settings() = %+v, want %+v", got, wantSettings)
	}
}

func TestSettingsOfAMissingProject(t *testing.T) {
	t.Parallel()

	projects := newProjects(&savedProjects{projects: []domain.Project{{ID: "shop-api"}}}, "")

	if _, err := projects.Settings("gone"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("Settings() error = %v, want ErrProjectNotFound", err)
	}

	if err := projects.SaveSettings("gone", ProjectSettings{}); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("SaveSettings() error = %v, want ErrProjectNotFound", err)
	}
}

// 解析するフォルダが同じになる書き方は、1 つの形にそろえて保存する。違う形のままだと、同じ条件でも解析し直す（ANA-17）
func TestSaveSettingsCleansFolders(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "shop-api", Dir: "/src/shop-api"}}}
	projects := newProjects(saved, "")

	settings := ProjectSettings{
		Skip:  []string{"sub", "sub/", "internal/db", "internal//db/", "/vendor", "./gen"},
		Depth: "3", Period: domain.Churn90Days,
	}
	if err := projects.SaveSettings("shop-api", settings); err != nil {
		t.Fatal(err)
	}

	want := []string{"sub/", "internal/db/", "/vendor/", "/gen/"}
	if got := saved.saved[0].Skip; !reflect.DeepEqual(got, want) {
		t.Errorf("saved skip %q, want %q", got, want)
	}
}

// 根そのものと根より上を指す指定は、どのフォルダにも当たらないので捨てる。そろえた形を保存し直しても、形は変わらない
func TestSaveSettingsKeepsCleanedFolders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		skip []string
		want []string
	}{
		{[]string{"a/..", "./.", ".", "/", "//", "a/../..", "..", "../x", "/..", "./../x"}, nil},
		{
			[]string{"sub", "internal//db/", "./gen", "/a/../b", "a/../b/c"},
			[]string{"sub/", "internal/db/", "/gen/", "/b/", "b/c/"},
		},
	}

	for _, tt := range tests {
		saved := &savedProjects{projects: []domain.Project{{ID: "shop-api", Dir: "/src/shop-api"}}}
		projects := newProjects(saved, "")

		for range 2 {
			settings := ProjectSettings{Skip: tt.skip, Depth: "3", Period: domain.Churn90Days}
			if err := projects.SaveSettings("shop-api", settings); err != nil {
				t.Fatal(err)
			}

			saved.projects = saved.saved
			if got := saved.saved[0].Skip; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("skip %q saved as %q, want %q", tt.skip, got, tt.want)
			}

			tt.skip = saved.saved[0].Skip
		}
	}
}

// PRJ-18。git がブランチの名前として受けない名前は、保存せずに ErrBadBranchName を返す
func TestSaveSettingsRefusesABadBranchName(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{{ID: "shop-api", Dir: "/src/shop-api", Branch: "main"}}}
	projects := newProjects(saved, "")

	settings := ProjectSettings{Branch: "release\nnext", Depth: "3", Period: domain.Churn90Days}
	if err := projects.SaveSettings("shop-api", settings); !errors.Is(err, ErrBadBranchName) {
		t.Errorf("SaveSettings() error = %v, want ErrBadBranchName", err)
	}

	if saved.saved != nil {
		t.Errorf("saved %+v, want nothing saved", saved.saved)
	}
}
