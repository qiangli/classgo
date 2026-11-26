package handlers

import (
	"net/http"
	"runtime/debug"
)

// buildInfo is resolved once from the embedded VCS stamp that `go build`
// records automatically (vcs.revision/time/modified) — no ldflags required.
var buildInfo = readBuildInfo()

type versionInfo struct {
	App        string `json:"app"`
	Commit     string `json:"commit"`      // git short SHA (or "unknown")
	CommitTime string `json:"commit_time"` // VCS commit timestamp
	Dirty      bool   `json:"dirty"`       // built with uncommitted changes
	Go         string `json:"go"`
}

func readBuildInfo() versionInfo {
	v := versionInfo{Commit: "unknown"}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return v
	}
	v.Go = bi.GoVersion
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			if len(s.Value) > 12 {
				v.Commit = s.Value[:12]
			} else {
				v.Commit = s.Value
			}
		case "vcs.time":
			v.CommitTime = s.Value
		case "vcs.modified":
			v.Dirty = s.Value == "true"
		}
	}
	return v
}

// HandleVersion reports the running build's commit/version. Public (no auth) so
// it's usable as a deploy/health check: `curl /api/version`.
func (a *App) HandleVersion(w http.ResponseWriter, r *http.Request) {
	info := buildInfo
	info.App = a.AppName
	writeJSON(w, http.StatusOK, info)
}
