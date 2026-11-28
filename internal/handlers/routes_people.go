package handlers

func (app *App) registerPeopleRoutes(mux routeRegistrar) {
	mux.HandleFunc("/api/dashboard/my-students", NoCache(app.RequireAuth(app.HandleDashboardMyStudents)))
	mux.HandleFunc("/profile", NoCache(app.RequireAuth(app.HandleUserProfilePage)))
	mux.HandleFunc("/api/v1/user/profile", NoCache(app.RequireAuth(app.HandleUserProfile)))
	mux.HandleFunc("/admin/directory", NoCache(app.RequireAdmin(app.HandleDirectory)))
	mux.HandleFunc("/admin/profile", NoCache(app.RequireAdmin(app.HandleProfilePage)))
	mux.HandleFunc("/api/v1/directory", NoCache(app.RequireAdminAPI(app.HandleDirectoryAPI)))
	mux.HandleFunc("/api/v1/data", NoCache(app.RequireAdminAPI(app.HandleDataCRUD)))
	mux.HandleFunc("/api/v1/password-reset", NoCache(app.RequireAdminAPI(app.HandlePasswordReset)))
	mux.HandleFunc("/api/v1/student/profile", NoCache(app.RequireAdminAPI(app.HandleStudentProfile)))
}
