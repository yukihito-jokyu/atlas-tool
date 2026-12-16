package web

import (
	"encoding/json"
	"net/http"
	"runtime/debug"
)

// VersionResponse は、GET /api/version の応答。
type VersionResponse struct {
	Version string `json:"version"`
}

func handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, VersionResponse{Version: currentVersion()})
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

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
