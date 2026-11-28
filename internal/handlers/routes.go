package handlers

import (
	"io/fs"
	"net/http"
)

// routeRegistrar lets tests observe each registration while building a real ServeMux.
type routeRegistrar interface {
	Handle(string, http.Handler)
	HandleFunc(string, func(http.ResponseWriter, *http.Request))
}

// RegisterRoutes mounts the eight feature apps on the shared mux.
func (app *App) RegisterRoutes(mux routeRegistrar, staticFS fs.FS) error {
	if err := app.registerShellRoutes(mux, staticFS); err != nil {
		return err
	}
	app.registerCheckinRoutes(mux)
	app.registerAttendanceRoutes(mux)
	app.registerTasksRoutes(mux)
	app.registerScheduleRoutes(mux)
	app.registerPeopleRoutes(mux)
	app.registerDataRoutes(mux)
	app.registerReportsRoutes(mux)
	return nil
}
