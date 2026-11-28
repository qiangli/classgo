package handlers

func (app *App) registerDataRoutes(mux routeRegistrar) {
	mux.HandleFunc("/admin/export", NoCache(app.RequireAdmin(app.HandleExport)))
	mux.HandleFunc("/admin/export/xlsx", NoCache(app.RequireAdmin(app.HandleExportXLSX)))
	mux.HandleFunc("/admin/export/csv", NoCache(app.RequireAdmin(app.HandleExportCSV)))
	mux.HandleFunc("/admin/export/csv/zip", NoCache(app.RequireAdmin(app.HandleExportCSVZip)))
	mux.HandleFunc("/api/v1/import/upload", NoCache(app.RequireAdminAPI(app.HandleImportUpload)))
	mux.HandleFunc("/api/v1/import/execute", NoCache(app.RequireSuperAdminAPI(app.HandleImportExecute)))
	mux.HandleFunc("/api/v1/restore", NoCache(app.RequireSuperAdminAPI(app.HandleRestore)))
	mux.HandleFunc("/api/v1/purge", NoCache(app.RequireSuperAdminAPI(app.HandlePurge)))
	mux.HandleFunc("/api/v1/purge/bulk", NoCache(app.RequireSuperAdminAPI(app.HandlePurgeBulk)))
	mux.HandleFunc("/api/v1/purge/preview", NoCache(app.RequireSuperAdminAPI(app.HandlePurgePreview)))
}
