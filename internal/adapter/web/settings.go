package web

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
	"github.com/yukihito-jokyu/atlas-tool/internal/usecase"
)

const maxSettingsRequest = 64 << 10

// depthNames は、たどる深さとして選べる値。API の depth と同じ。
var depthNames = []string{"1", "3", "all"}

// Settings は、プロジェクトの設定を返し、SaveSettings は置き換える。登録していなければ usecase.ErrProjectNotFound を返す。
type Settings interface {
	Settings(id string) (usecase.ProjectSettings, error)
	SaveSettings(id string, settings usecase.ProjectSettings) error
}

// ProjectSettings は、GET /api/projects/{id}/settings の応答と、PUT で送る設定（SET-03、PRJ-18）。
type ProjectSettings struct {
	// Branch は、解析するブランチ。空なら作業中のフォルダを解析する。
	Branch string   `json:"branch"`
	Skip   []string `json:"skip"`
	// Tests は、テストのファイルも解析すること。
	Tests bool `json:"tests"`
	// Depth は、たどる深さの初めの値。1、3、all のどれか。
	Depth string `json:"depth"`
	// Period は、注意するファイルの期間の初めの値。30d、90d、1y のどれか。
	Period domain.ChurnPeriod `json:"period"`
}

func handleSettings(logger *slog.Logger, projects Settings) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		settings, err := projects.Settings(r.PathValue("id"))
		if err != nil {
			failSettings(w, r, logger, err)

			return
		}

		writeJSON(w, r, logger, http.StatusOK, ProjectSettings{
			Branch: settings.Branch,
			Skip:   append([]string{}, settings.Skip...),
			Tests:  !settings.SkipTests,
			Depth:  cmp.Or(settings.Depth, "3"),
			Period: cmp.Or(settings.Period, domain.Churn90Days),
		})
	}
}

func handleSaveSettings(logger *slog.Logger, projects Settings) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// tests と branch がない要求を、テストを解析しない、作業中のフォルダを解析する要求と取り違えないよう、ポインターで読む
		var req struct {
			Branch *string            `json:"branch"`
			Skip   []string           `json:"skip"`
			Tests  *bool              `json:"tests"`
			Depth  string             `json:"depth"`
			Period domain.ChurnPeriod `json:"period"`
		}

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSettingsRequest))
		if err == nil {
			err = json.Unmarshal(body, &req)
		}

		if err != nil || req.Tests == nil || req.Branch == nil || !slices.Contains(depthNames, req.Depth) ||
			churnPeriod(string(req.Period)) != req.Period {
			http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

			return
		}

		err = projects.SaveSettings(r.PathValue("id"), usecase.ProjectSettings{
			Branch: *req.Branch, Skip: req.Skip, SkipTests: !*req.Tests, Depth: req.Depth, Period: req.Period,
		})
		if err != nil {
			failSettings(w, r, logger, err)

			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func failSettings(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	if errors.Is(err, usecase.ErrProjectNotFound) {
		http.NotFound(w, r)

		return
	}

	if errors.Is(err, usecase.ErrBadBranchName) {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

		return
	}

	fail(w, r, logger, err)
}
