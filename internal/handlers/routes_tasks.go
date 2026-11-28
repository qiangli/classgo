package handlers

func (app *App) registerTasksRoutes(mux routeRegistrar) {
	mux.HandleFunc("/api/tracker/student-items", NoCache(app.HandleStudentTrackerItems))
	mux.HandleFunc("/api/tracker/student-items/delete", NoCache(app.HandleStudentTrackerItemDelete))
	mux.HandleFunc("/api/tracker/complete", NoCache(app.HandleTrackerComplete))
	mux.HandleFunc("/api/dashboard/all-tasks", NoCache(app.RequireAuth(app.HandleDashboardAllTasks)))
	mux.HandleFunc("/api/dashboard/teacher-items", NoCache(app.RequireAuth(app.HandleDashboardTeacherItems)))
	mux.HandleFunc("/api/dashboard/progress", NoCache(app.RequireAuth(app.HandleTrackerProgress)))
	mux.HandleFunc("/api/dashboard/bulk-assign", NoCache(app.RequireAuth(app.HandleTrackerBulkAssign)))
	mux.HandleFunc("/api/dashboard/assign-library-item", NoCache(app.RequireAuth(app.HandleAssignLibraryItem)))
	mux.HandleFunc("/api/v1/tracker/items", NoCache(app.RequireAdminAPI(app.HandleTrackerItems)))
	mux.HandleFunc("/api/v1/tracker/field-values", NoCache(app.RequireAdminAPI(app.HandleStudentFieldValues)))
	mux.HandleFunc("/api/v1/admin/progress-summary", NoCache(app.RequireAdminAPI(app.HandleAdminProgressSummary)))
	mux.HandleFunc("/api/v1/tracker/items/delete", NoCache(app.RequireSuperAdminAPI(app.HandleTrackerItemDelete)))
	mux.HandleFunc("/api/v1/tracker/responses", NoCache(app.RequireAdminAPI(app.HandleTrackerResponses)))
	mux.HandleFunc("/api/v1/tracker/override", NoCache(app.RequireAdminAPI(app.HandleAdminTaskOverride)))
	mux.HandleFunc("/api/v1/admin/user-tasks", NoCache(app.RequireAdminAPI(app.HandleAdminUserTasks)))
}
