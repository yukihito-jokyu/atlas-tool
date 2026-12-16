package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime/debug"
)

// VersionResponse は、GET /api/version の応答。
type VersionResponse struct {
	Version string `json:"version"`
}

func handleVersion(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, logger, VersionResponse{Version: currentVersion()})
	}
}

func currentVersion() string {
	return displayVersion(debug.ReadBuildInfo())
}

func displayVersion(info *debug.BuildInfo, ok bool) string {
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "devel"
	}

	return info.Main.Version
}

func writeJSON(w http.ResponseWriter, r *http.Request, logger *slog.Logger, body any) {
	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(body); err != nil {
		logger.ErrorContext(r.Context(), "api failed", "method", r.Method, "path", r.URL.Path, "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}
