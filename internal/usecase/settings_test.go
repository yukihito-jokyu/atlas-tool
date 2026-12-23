package usecase

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// SET-03。設定は、ほかのプロジェクトと登録の中身を変えずに、そのプロジェクトにだけ保存する
func TestSaveSettingsKeepsTheOtherProjects(t *testing.T) {
	t.Parallel()

	saved := &savedProjects{projects: []domain.Project{
		{ID: "shop-api", Dir: "/src/shop-api", Branch: "dev", Skip: []string{"vendor/"}},
		{ID: "market-api", Dir: "/src/market-api"},
	}}
	projects := newProjects(saved, "")

	settings := ProjectSettings{
		Skip: []string{" internal/db/ ", "", "vendor/"}, SkipTests: true, Depth: "all", Period: domain.Churn1Year,
	}
	if err := projects.SaveSettings("shop-api", settings); err != nil {
		t.Fatal(err)
	}

	want := []domain.Project{
		{
			ID: "shop-api", Dir: "/src/shop-api", Branch: "dev", Skip: []string{"internal/db/", "vendor/"},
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
		Skip: []string{"internal/db/", "vendor/"}, SkipTests: true, Depth: "all", Period: domain.Churn1Year,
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
