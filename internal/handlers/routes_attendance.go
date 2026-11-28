package handlers

func (app *App) registerAttendanceRoutes(mux routeRegistrar) {
	mux.HandleFunc("/api/attendees", NoCache(app.RequireAdminAPI(app.HandleAttendees)))
	mux.HandleFunc("/api/attendees/metrics", NoCache(app.RequireAdminAPI(app.HandleAttendanceMetrics)))
	mux.HandleFunc("/api/v1/attendance/edit", NoCache(app.RequireAdminAPI(app.HandleAttendanceEdit)))
}
