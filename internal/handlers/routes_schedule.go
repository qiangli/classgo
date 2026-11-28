package handlers

func (app *App) registerScheduleRoutes(mux routeRegistrar) {
	mux.HandleFunc("/api/dashboard/my-classes", NoCache(app.RequireAuth(app.HandleDashboardMyClasses)))
	mux.HandleFunc("/api/dashboard/classes", NoCache(app.RequireAuth(app.HandleDashboardClasses)))
	mux.HandleFunc("/api/dashboard/enroll", NoCache(app.RequireAuth(app.HandleDashboardEnroll)))
	mux.HandleFunc("/api/dashboard/unenroll", NoCache(app.RequireAuth(app.HandleDashboardUnenroll)))
	mux.HandleFunc("/api/dashboard/schedule", NoCache(app.RequireAuth(app.HandleDashboardScheduleSave)))
	mux.HandleFunc("/api/dashboard/schedule/delete", NoCache(app.RequireAuth(app.HandleDashboardScheduleDelete)))
	mux.HandleFunc("/api/dashboard/rooms", NoCache(app.RequireAuth(app.HandleDashboardRooms)))
	mux.HandleFunc("/admin/schedule", NoCache(app.RequireAdmin(app.HandleSchedulePage)))
	mux.HandleFunc("/api/v1/schedule/today", NoCache(app.RequireAdminAPI(app.HandleScheduleToday)))
	mux.HandleFunc("/api/v1/schedule/week", NoCache(app.RequireAdminAPI(app.HandleScheduleWeek)))
	mux.HandleFunc("/api/v1/schedule/conflicts", NoCache(app.RequireAdminAPI(app.HandleScheduleConflicts)))
	mux.HandleFunc("/api/v1/timeoff", NoCache(app.RequireAdminAPI(app.HandleTimeOffList)))
	mux.HandleFunc("/api/v1/timeoff/save", NoCache(app.RequireAdminAPI(app.HandleTimeOffSave)))
	mux.HandleFunc("/api/v1/timeoff/delete", NoCache(app.RequireAdminAPI(app.HandleTimeOffDelete)))
	mux.HandleFunc("/api/dashboard/my-timeoff", NoCache(app.RequireAuth(app.HandleDashboardMyTimeOff)))
}
