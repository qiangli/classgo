package handlers

func (app *App) registerReportsRoutes(mux routeRegistrar) {
	mux.HandleFunc("/reports", NoCache(app.RequireAuth(app.HandleReportsPage)))
	mux.HandleFunc("/api/v1/reports/catalog", NoCache(app.RequireAuth(app.HandleReportCatalog)))
	mux.HandleFunc("/api/v1/reports/data", NoCache(app.RequireAuth(app.HandleReportAPI)))
	mux.HandleFunc("/api/v1/reports/subscriptions", NoCache(app.RequireAuth(app.HandleReportSubscriptions)))
}
