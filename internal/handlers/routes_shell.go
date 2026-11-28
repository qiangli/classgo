package handlers

import (
	"io/fs"
	"net/http"

	"classgo/internal/scheduler"
)

func (app *App) registerShellRoutes(mux routeRegistrar, staticFS fs.FS) error {
	mux.HandleFunc("/api/version", NoCache(app.HandleVersion))
	mux.HandleFunc("/home", NoCache(app.HandleHome))
	mux.HandleFunc("/login", NoCache(app.HandleLogin))
	mux.HandleFunc("/logout", NoCache(app.HandleLogout))
	mux.HandleFunc("/api/login", NoCache(app.HandleLoginAPI))
	mux.HandleFunc("/api/account/list", NoCache(app.HandleAccountList))
	mux.HandleFunc("/api/account/switch", NoCache(app.HandleAccountSwitch))
	mux.HandleFunc("/api/account/remove", NoCache(app.HandleAccountRemove))
	mux.HandleFunc("/api/account/add", NoCache(app.HandleAccountAdd))
	mux.HandleFunc("/api/users/search", NoCache(app.RequireAdminAPI(app.HandleUserSearch)))
	mux.HandleFunc("/api/settings", NoCache(app.HandleSettings))
	mux.HandleFunc("/api/students/search", NoCache(app.HandleStudentSearch))
	mux.HandleFunc("/api/teachers/search", NoCache(app.HandleTeacherSearch))
	mux.HandleFunc("/dashboard", NoCache(app.RequireAuth(app.HandleDashboard)))
	mux.HandleFunc("/admin/login", NoCache(app.RequireLAN(app.HandleAdminLogin)))
	mux.HandleFunc("/admin/api/login", NoCache(app.RequireLAN(app.HandleAdminLoginAPI)))
	mux.HandleFunc("/admin", NoCache(app.RequireAdmin(app.HandleAdmin)))
	mux.HandleFunc("/api/v1/preferences", NoCache(app.RequireAuth(app.HandlePreferences)))

	staticSub, staticErr := fs.Sub(staticFS, "static")
	if staticErr != nil {
		return staticErr
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))
	return nil
}

// RegisterSchedulerRoutes mounts the Shell monitor after the shared scheduler starts.
func (app *App) RegisterSchedulerRoutes(mux routeRegistrar, schedulerUI *scheduler.Handler) {
	schedulerUI.RegisterRoutes(mux, func(next http.HandlerFunc) http.HandlerFunc {
		return NoCache(app.RequireSuperAdminAPI(next))
	})
}
