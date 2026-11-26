package main

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"classgo/internal/auth"
	"classgo/internal/backup"
	"classgo/internal/database"
	"classgo/internal/datastore"
	"classgo/internal/handlers"
	"classgo/internal/models"
	"classgo/internal/reports"
	"classgo/internal/scheduler"

	"github.com/go-co-op/gocron/v2"
)

// Templates and static assets are embedded into the binary so a deploy is a
// single self-contained exe — no separate templates/ or static/ dir to drift
// out of sync with the code (the cause of "old UI, new binary" mismatches).
//
//go:embed templates/*.html
var templatesFS embed.FS

//go:embed static
var staticFS embed.FS

// defaultHomeDir returns the default ClassGo home directory (~/.classgo).
func defaultHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".classgo"
	}
	return filepath.Join(home, ".classgo")
}

// loadedConfigPath remembers the on-disk path that loadConfig read
// from (or initHomeDir created), so saveConfig can round-trip back to
// the same file instead of clobbering a hardcoded "./config.json".
// Empty means no file was found / created (first-run-before-init).
var loadedConfigPath string

// parseConfigInto unmarshals config JSON into cfg, tolerating a leading UTF-8
// BOM (Windows editors such as Notepad prepend one). Without the strip,
// encoding/json rejects the whole file and the caller silently loses every
// configured field.
func parseConfigInto(data []byte, cfg *models.Config) error {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	return json.Unmarshal(data, cfg)
}

func loadConfig() models.Config {
	cfg := models.Config{
		AppName: "LERN",
	}

	flagName := flag.String("name", "", "Application name")
	flagDataDir := flag.String("data-dir", "", "Data directory")
	flagBackupDir := flag.String("backup-dir", "", "Backup directory for ZIP files")
	flagExportDir := flag.String("export-dir", "", "Export directory for daily attendance XLSX")
	flagReportDir := flag.String("report-dir", "", "Report directory for scheduled reports")
	flagRebuild := flag.Bool("rebuild-db", false, "Drop and rebuild index tables from spreadsheet files")
	flagPort := flag.Int("port", 0, "Server port (default 8080)")
	flagDB := flag.String("db", "", "Database file path")
	flag.Parse()

	// Determine home directory: CLI flag > env > config.json location > ~/.classgo
	homeDir := defaultHomeDir()

	// Try config.json in current directory first (backward compat), then home dir
	configPath := ""
	if _, err := os.Stat("config.json"); err == nil {
		configPath = "config.json"
	} else if _, err := os.Stat(filepath.Join(homeDir, "config.json")); err == nil {
		configPath = filepath.Join(homeDir, "config.json")
	}

	if configPath != "" {
		if data, err := os.ReadFile(configPath); err == nil {
			// Only treat the file as the live config if it actually parses.
			// A parse error (e.g. a UTF-8 BOM that Windows editors prepend)
			// must not be swallowed: that would silently drop the
			// administrators list and outpost.sso_secret and fall back to
			// defaults. Log loudly and leave loadedConfigPath unset so a
			// later saveConfig won't clobber the operator's file.
			if err := parseConfigInto(data, &cfg); err != nil {
				log.Printf("WARN: failed to parse %s: %v — using defaults", configPath, err)
			} else {
				loadedConfigPath = configPath
			}
		}
	}

	if env := os.Getenv("APP_NAME"); env != "" {
		cfg.AppName = env
	}
	if *flagName != "" {
		cfg.AppName = *flagName
	}
	if *flagDataDir != "" {
		cfg.DataDir = *flagDataDir
	}
	if *flagBackupDir != "" {
		cfg.BackupDir = *flagBackupDir
	}
	if *flagExportDir != "" {
		cfg.ExportDir = *flagExportDir
	}
	if *flagReportDir != "" {
		cfg.ReportDir = *flagReportDir
	}

	// Default DataDir and DBPath under home directory
	if cfg.DataDir == "" {
		cfg.DataDir = filepath.Join(homeDir, "data")
	}
	if cfg.BackupDir == "" {
		cfg.BackupDir = filepath.Join(cfg.DataDir, "backups")
	}
	if cfg.ExportDir == "" {
		cfg.ExportDir = filepath.Join(cfg.DataDir, "attendances")
	}
	if cfg.ReportDir == "" {
		cfg.ReportDir = filepath.Join(cfg.DataDir, "reports")
	}
	if cfg.DBPath == "" {
		cfg.DBPath = filepath.Join(homeDir, "classgo.db")
	}

	if *flagPort > 0 {
		cfg.Port = *flagPort
	}
	if cfg.Port == 0 {
		cfg.Port = 8080
	}
	if *flagDB != "" {
		cfg.DBPath = *flagDB
	}

	rebuildDB = *flagRebuild

	// First-time setup: create home directory with defaults
	if configPath == "" {
		initHomeDir(homeDir, &cfg)
	}

	return cfg
}

// initHomeDir creates the ClassGo home directory with sensible defaults on first run.
func initHomeDir(homeDir string, cfg *models.Config) {
	os.MkdirAll(homeDir, 0755)
	os.MkdirAll(filepath.Join(homeDir, "data"), 0755)

	// Create default config with current user as superadmin
	username := ""
	if u, err := user.Current(); err == nil {
		username = u.Username
	}

	defaultCfg := models.Config{
		AppName: cfg.AppName,
		DataDir: filepath.Join(homeDir, "data"),
		PinMode: "off",
		Port:    cfg.Port,
		DBPath:  filepath.Join(homeDir, "classgo.db"),
	}
	if username != "" {
		defaultCfg.Administrators = []models.Administrator{
			{Username: username, Role: "superadmin"},
		}
		cfg.Administrators = defaultCfg.Administrators
	}

	data, err := json.MarshalIndent(defaultCfg, "", "  ")
	if err == nil {
		configPath := filepath.Join(homeDir, "config.json")
		os.WriteFile(configPath, data, 0644)
		loadedConfigPath = configPath
		log.Printf("Created default config: %s", configPath)
	}

	log.Printf("Initialized ClassGo home: %s", homeDir)
	log.Printf("  Data directory: %s/data", homeDir)
	log.Printf("  Database: %s/classgo.db", homeDir)
	if username != "" {
		log.Printf("  Admin user: %s (superadmin)", username)
	}
}

var rebuildDB bool

func main() {
	cfg := loadConfig()

	// Ensure data directory exists
	os.MkdirAll(cfg.DataDir, 0755)

	db, err := database.OpenDB(cfg.DBPath)
	if err != nil {
		log.Fatal("Failed to open database:", err)
	}

	if rebuildDB {
		log.Println("Rebuilding index tables...")
		if err := database.DropIndexTables(db); err != nil {
			log.Fatal("Failed to drop index tables:", err)
		}
	}

	if err := database.MigrateDB(db); err != nil {
		log.Fatal("Failed to initialize database schema:", err)
	}
	database.SeedSampleData(db)

	// One-shot import of credentials from a legacy embedded-Memos store, if
	// one is still on disk. Idempotent and non-destructive. Safe to remove
	// in a future release once all deployments have started at least once
	// on this binary.
	legacyMemosDB := filepath.Join(cfg.DataDir, "memos", "memos_prod.db")
	if n, err := database.MigrateUsersFromMemos(db, legacyMemosDB); err != nil {
		log.Printf("Warning: legacy user migration failed: %v", err)
	} else if n > 0 {
		log.Printf("Migrated %d user credential(s) from legacy Memos store", n)
	}

	// Auto-restore from latest backup only if DB appears to have lost data
	backupDir := cfg.BackupDir
	var attendanceCount int
	db.QueryRow("SELECT COUNT(*) FROM attendance").Scan(&attendanceCount)
	if attendanceCount == 0 {
		if backupFile, restored, err := backup.Restore(backupDir, map[string]*sql.DB{"classgo": db}); err != nil {
			log.Printf("Warning: backup restore had errors: %v", err)
		} else if restored > 0 {
			log.Printf("Restored %d tables from %s", restored, filepath.Base(backupFile))
		}
	}

	// Import spreadsheet data
	entityData, err := datastore.ReadAll(cfg.DataDir)
	if err != nil {
		log.Printf("Warning: could not read data files: %v", err)
	} else if len(entityData.Students)+len(entityData.Parents)+len(entityData.Teachers)+len(entityData.Rooms)+len(entityData.Schedules) > 0 {
		if err := datastore.ImportAll(db, entityData); err != nil {
			log.Printf("Warning: import failed: %v", err)
		}
	}

	// Memos integration removed — will revisit. Sources are preserved under
	// memos/ and internal/memos/ but no longer wired into the running binary.

	tmpl, err := template.ParseFS(templatesFS, "templates/*.html")
	if err != nil {
		log.Fatal("Failed to parse templates:", err)
	}

	pinMode := cfg.PinMode
	if pinMode == "" {
		pinMode = "off"
	}

	processUser := ""
	if u, err := user.Current(); err == nil {
		processUser = u.Username
	}

	// The login brute-force limiter is on by default. It can be disabled for
	// automated test environments (where hundreds of legitimate logins from a
	// single host would otherwise trip the per-IP lockout); production never
	// sets this, so the protection stays on in real deployments.
	var loginLimiter *handlers.LoginLimiter
	if os.Getenv("CLASSGO_DISABLE_LOGIN_LIMITER") != "1" {
		loginLimiter = handlers.NewLoginLimiter()
	} else {
		log.Printf("WARN: login brute-force limiter DISABLED via CLASSGO_DISABLE_LOGIN_LIMITER (test mode)")
	}

	app := &handlers.App{
		DB:             db,
		Tmpl:           tmpl,
		AppName:        cfg.AppName,
		DataDir:        cfg.DataDir,
		PinMode:        pinMode,
		Sessions:       auth.NewSessionStore(),
		RateLimiter:    handlers.NewRateLimiter(),
		LoginLimiter:   loginLimiter,
		Administrators: cfg.Administrators,
		ProcessUser:    processUser,
		Outpost:        cfg.Outpost,
		ConfigPath:     loadedConfigPath,
	}
	app.SetRequirePIN(pinMode == "center")

	mux := http.NewServeMux()

	// Public routes — no authentication required
	mux.HandleFunc("/api/version", handlers.NoCache(app.HandleVersion))
	mux.HandleFunc("/", handlers.NoCache(app.HandleMobile))
	mux.HandleFunc("/home", handlers.NoCache(app.HandleHome))
	// LAN-only physical-presence surface — RequireLAN 404s cloud-tunnel callers.
	mux.HandleFunc("/kiosk", handlers.NoCache(app.RequireLAN(app.HandleKiosk)))
	mux.HandleFunc("/login", handlers.NoCache(app.HandleLogin))
	mux.HandleFunc("/logout", handlers.NoCache(app.HandleLogout))
	mux.HandleFunc("/api/login", handlers.NoCache(app.HandleLoginAPI))
	mux.HandleFunc("/api/account/list", handlers.NoCache(app.HandleAccountList))
	mux.HandleFunc("/api/account/switch", handlers.NoCache(app.HandleAccountSwitch))
	mux.HandleFunc("/api/account/remove", handlers.NoCache(app.HandleAccountRemove))
	mux.HandleFunc("/api/account/add", handlers.NoCache(app.HandleAccountAdd))
	mux.HandleFunc("/api/users/search", handlers.NoCache(app.HandleUserSearch))
	mux.HandleFunc("/api/settings", handlers.NoCache(app.HandleSettings))
	mux.HandleFunc("/api/students/search", handlers.NoCache(app.HandleStudentSearch))
	// Physical front-desk check-in surface — LAN-only (RequireLAN 404s cloud).
	mux.HandleFunc("/api/checkin", handlers.NoCache(app.RequireLAN(app.HandleCheckIn)))
	mux.HandleFunc("/api/checkout", handlers.NoCache(app.RequireLAN(app.HandleCheckOut)))
	mux.HandleFunc("/api/status", handlers.NoCache(app.RequireLAN(app.HandleStatus)))
	mux.HandleFunc("/api/teachers/search", handlers.NoCache(app.HandleTeacherSearch))
	mux.HandleFunc("/api/teacher/checkin", handlers.NoCache(app.RequireLAN(app.HandleTeacherCheckIn)))
	mux.HandleFunc("/api/teacher/checkout", handlers.NoCache(app.RequireLAN(app.HandleTeacherCheckOut)))
	mux.HandleFunc("/api/teacher/status", handlers.NoCache(app.RequireLAN(app.HandleTeacherStatus)))
	mux.HandleFunc("/api/tracker/due", handlers.NoCache(app.HandleTrackerDue))
	mux.HandleFunc("/api/tracker/respond", handlers.NoCache(app.HandleTrackerRespond))
	mux.HandleFunc("/api/tracker/student-items", handlers.NoCache(app.HandleStudentTrackerItems))
	mux.HandleFunc("/api/tracker/student-items/delete", handlers.NoCache(app.HandleStudentTrackerItemDelete))
	mux.HandleFunc("/api/tracker/complete", handlers.NoCache(app.HandleTrackerComplete))
	mux.HandleFunc("/api/tracker/late-signoff", handlers.NoCache(app.RequireAuth(app.HandleLateSignoff)))
	mux.HandleFunc("/api/student/pin/setup", handlers.NoCache(app.RequireLAN(app.HandleStudentPINSetup)))
	mux.HandleFunc("/api/pin/check", handlers.NoCache(app.RequireLAN(app.HandlePINCheck)))

	// Dashboard — require any authenticated user
	mux.HandleFunc("/dashboard", handlers.NoCache(app.RequireAuth(app.HandleDashboard)))
	mux.HandleFunc("/api/dashboard/my-classes", handlers.NoCache(app.RequireAuth(app.HandleDashboardMyClasses)))
	mux.HandleFunc("/api/dashboard/my-students", handlers.NoCache(app.RequireAuth(app.HandleDashboardMyStudents)))
	mux.HandleFunc("/api/dashboard/all-tasks", handlers.NoCache(app.RequireAuth(app.HandleDashboardAllTasks)))
	mux.HandleFunc("/api/dashboard/teacher-items", handlers.NoCache(app.RequireAuth(app.HandleDashboardTeacherItems)))
	mux.HandleFunc("/api/dashboard/progress", handlers.NoCache(app.RequireAuth(app.HandleTrackerProgress)))
	mux.HandleFunc("/api/dashboard/bulk-assign", handlers.NoCache(app.RequireAuth(app.HandleTrackerBulkAssign)))
	mux.HandleFunc("/api/dashboard/assign-library-item", handlers.NoCache(app.RequireAuth(app.HandleAssignLibraryItem)))
	mux.HandleFunc("/api/dashboard/classes", handlers.NoCache(app.RequireAuth(app.HandleDashboardClasses)))
	mux.HandleFunc("/api/dashboard/enroll", handlers.NoCache(app.RequireAuth(app.HandleDashboardEnroll)))
	mux.HandleFunc("/api/dashboard/unenroll", handlers.NoCache(app.RequireAuth(app.HandleDashboardUnenroll)))
	mux.HandleFunc("/api/dashboard/schedule", handlers.NoCache(app.RequireAuth(app.HandleDashboardScheduleSave)))
	mux.HandleFunc("/api/dashboard/schedule/delete", handlers.NoCache(app.RequireAuth(app.HandleDashboardScheduleDelete)))
	mux.HandleFunc("/api/dashboard/rooms", handlers.NoCache(app.RequireAuth(app.HandleDashboardRooms)))

	// User profile — require any authenticated user
	mux.HandleFunc("/profile", handlers.NoCache(app.RequireAuth(app.HandleUserProfilePage)))
	mux.HandleFunc("/api/v1/user/profile", handlers.NoCache(app.RequireAuth(app.HandleUserProfile)))

	// Admin login — dedicated page (no auth required)
	mux.HandleFunc("/admin/login", handlers.NoCache(app.HandleAdminLogin))
	mux.HandleFunc("/admin/api/login", handlers.NoCache(app.HandleAdminLoginAPI))

	// Admin pages — require admin role (redirect to admin login)
	mux.HandleFunc("/admin", handlers.NoCache(app.RequireAdmin(app.HandleAdmin)))
	mux.HandleFunc("/admin/schedule", handlers.NoCache(app.RequireAdmin(app.HandleSchedulePage)))
	mux.HandleFunc("/admin/directory", handlers.NoCache(app.RequireAdmin(app.HandleDirectory)))
	mux.HandleFunc("/admin/profile", handlers.NoCache(app.RequireAdmin(app.HandleProfilePage)))
	mux.HandleFunc("/admin/export", handlers.NoCache(app.RequireAdmin(app.HandleExport)))
	mux.HandleFunc("/admin/export/xlsx", handlers.NoCache(app.RequireAdmin(app.HandleExportXLSX)))
	mux.HandleFunc("/admin/export/csv", handlers.NoCache(app.RequireAdmin(app.HandleExportCSV)))
	mux.HandleFunc("/admin/export/csv/zip", handlers.NoCache(app.RequireAdmin(app.HandleExportCSVZip)))

	// Admin APIs — require admin role (return 401/403 JSON)
	mux.HandleFunc("/api/admin/pin/toggle", handlers.NoCache(app.RequireAdminAPI(app.HandlePINToggle)))
	mux.HandleFunc("/api/admin/pin", handlers.NoCache(app.RequireAdminAPI(app.HandlePINChange)))
	mux.HandleFunc("/api/attendees", handlers.NoCache(app.RequireAdminAPI(app.HandleAttendees)))
	mux.HandleFunc("/api/attendees/metrics", handlers.NoCache(app.RequireAdminAPI(app.HandleAttendanceMetrics)))
	mux.HandleFunc("/api/v1/attendance/edit", handlers.NoCache(app.RequireAdminAPI(app.HandleAttendanceEdit)))
	mux.HandleFunc("/api/v1/schedule/today", handlers.NoCache(app.RequireAdminAPI(app.HandleScheduleToday)))
	mux.HandleFunc("/api/v1/schedule/week", handlers.NoCache(app.RequireAdminAPI(app.HandleScheduleWeek)))
	mux.HandleFunc("/api/v1/schedule/conflicts", handlers.NoCache(app.RequireAdminAPI(app.HandleScheduleConflicts)))
	mux.HandleFunc("/api/v1/directory", handlers.NoCache(app.RequireAdminAPI(app.HandleDirectoryAPI)))
	mux.HandleFunc("/api/v1/import/upload", handlers.NoCache(app.RequireAdminAPI(app.HandleImportUpload)))
	mux.HandleFunc("/api/v1/import/execute", handlers.NoCache(app.RequireAdminAPI(app.HandleImportExecute)))
	mux.HandleFunc("/api/v1/data", handlers.NoCache(app.RequireAdminAPI(app.HandleDataCRUD)))
	mux.HandleFunc("/api/v1/restore", handlers.NoCache(app.RequireSuperAdminAPI(app.HandleRestore)))
	mux.HandleFunc("/api/v1/purge", handlers.NoCache(app.RequireSuperAdminAPI(app.HandlePurge)))
	mux.HandleFunc("/api/v1/purge/bulk", handlers.NoCache(app.RequireSuperAdminAPI(app.HandlePurgeBulk)))
	mux.HandleFunc("/api/v1/purge/preview", handlers.NoCache(app.RequireSuperAdminAPI(app.HandlePurgePreview)))
	mux.HandleFunc("/api/v1/password-reset", handlers.NoCache(app.RequireAdminAPI(app.HandlePasswordReset)))
	mux.HandleFunc("/api/v1/tracker/items", handlers.NoCache(app.RequireAdminAPI(app.HandleTrackerItems)))
	mux.HandleFunc("/api/v1/tracker/field-values", handlers.NoCache(app.RequireAdminAPI(app.HandleStudentFieldValues)))
	mux.HandleFunc("/api/v1/admin/progress-summary", handlers.NoCache(app.RequireAdminAPI(app.HandleAdminProgressSummary)))
	mux.HandleFunc("/api/v1/tracker/items/delete", handlers.NoCache(app.RequireAdminAPI(app.HandleTrackerItemDelete)))
	mux.HandleFunc("/api/v1/tracker/responses", handlers.NoCache(app.RequireAdminAPI(app.HandleTrackerResponses)))
	mux.HandleFunc("/api/v1/tracker/override", handlers.NoCache(app.RequireAdminAPI(app.HandleAdminTaskOverride)))
	mux.HandleFunc("/api/v1/admin/user-tasks", handlers.NoCache(app.RequireAdminAPI(app.HandleAdminUserTasks)))
	mux.HandleFunc("/api/admin/pin/mode", handlers.NoCache(app.RequireAdminAPI(app.HandlePINModeChange)))
	mux.HandleFunc("/api/v1/student/pin/reset", handlers.NoCache(app.RequireAdminAPI(app.HandleStudentPINReset)))
	mux.HandleFunc("/api/v1/student/pin/require", handlers.NoCache(app.RequireAdminAPI(app.HandleStudentRequirePIN)))
	mux.HandleFunc("/api/v1/audit/flags", handlers.NoCache(app.RequireAdminAPI(app.HandleAuditFlags)))
	mux.HandleFunc("/api/v1/audit/devices", handlers.NoCache(app.RequireAdminAPI(app.HandleAuditDevices)))
	mux.HandleFunc("/api/v1/audit/dismiss", handlers.NoCache(app.RequireAdminAPI(app.HandleAuditDismiss)))
	mux.HandleFunc("/api/v1/student/profile", handlers.NoCache(app.RequireAdminAPI(app.HandleStudentProfile)))
	mux.HandleFunc("/api/v1/preferences", handlers.NoCache(app.RequireAuth(app.HandlePreferences)))

	// Time off — admin manages all, users view their own
	mux.HandleFunc("/api/v1/timeoff", handlers.NoCache(app.RequireAdminAPI(app.HandleTimeOffList)))
	mux.HandleFunc("/api/v1/timeoff/save", handlers.NoCache(app.RequireAdminAPI(app.HandleTimeOffSave)))
	mux.HandleFunc("/api/v1/timeoff/delete", handlers.NoCache(app.RequireAdminAPI(app.HandleTimeOffDelete)))
	mux.HandleFunc("/api/dashboard/my-timeoff", handlers.NoCache(app.RequireAuth(app.HandleDashboardMyTimeOff)))

	// Reports — require any authenticated user (role-filtered)
	mux.HandleFunc("/reports", handlers.NoCache(app.RequireAuth(app.HandleReportsPage)))
	mux.HandleFunc("/api/v1/reports/catalog", handlers.NoCache(app.RequireAuth(app.HandleReportCatalog)))
	mux.HandleFunc("/api/v1/reports/data", handlers.NoCache(app.RequireAuth(app.HandleReportAPI)))
	mux.HandleFunc("/api/v1/reports/subscriptions", handlers.NoCache(app.RequireAuth(app.HandleReportSubscriptions)))

	staticSub, staticErr := fs.Sub(staticFS, "static")
	if staticErr != nil {
		log.Fatalf("static assets: %v", staticErr)
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))

	ipURL := fmt.Sprintf("http://%s:%d", handlers.GetLocalIP(), cfg.Port)
	mdnsURL := fmt.Sprintf("http://%s:%d", handlers.GetMDNSHostname(), cfg.Port)
	pin := app.EnsureDailyPIN()

	log.Println("=================================")
	log.Printf("  %s Attendance Server", cfg.AppName)
	log.Println("=================================")
	log.Printf("  Server:  %s", mdnsURL)
	log.Printf("           %s", ipURL)
	log.Printf("  Admin:   %s/admin", mdnsURL)
	log.Printf("  Kiosk:   %s/kiosk", mdnsURL)
	log.Printf("  Home:    %s/home", mdnsURL)
	log.Printf("  PIN:     %s", pin)
	log.Printf("  Data:    %s", cfg.DataDir)
	log.Println("=================================")

	if cfg.Outpost.SSOOn() && strings.TrimSpace(cfg.Outpost.SSOSecret) == "" {
		appName := strings.TrimSpace(cfg.Outpost.AppName)
		if appName == "" {
			appName = strings.ToLower(cfg.AppName)
		}
		log.Printf("  WARN: outpost.sso is on but outpost.sso_secret is empty.")
		log.Printf("        Identity headers from outpost will be ignored until the secret is set.")
		log.Printf("        Bootstrap: `outpost apps secret %s` and paste the value into config.json:", appName)
		log.Printf("                   {\"outpost\":{\"sso_secret\":\"<paste>\"}}")
	}

	var handler http.Handler = mux
	// No-op when Outpost.SSO is off — the constructor returns next.
	handler = app.OutpostSSO(handler)
	handler = handlers.AllowPrivateNetwork(handler)

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Port),
		Handler: handler,
	}

	// Start file watcher
	watcher, err := datastore.NewWatcher(cfg.DataDir, db, func() {})
	if err != nil {
		log.Printf("Warning: file watcher not started: %v", err)
	} else {
		watcher.Start()
	}

	// Set up daily backup at midnight via gocron
	backupDBs := func() map[string]*sql.DB {
		return map[string]*sql.DB{"classgo": db}
	}

	sched, err := gocron.NewScheduler(
		gocron.WithLocation(time.Local), // explicit local timezone — DST-safe
	)
	if err != nil {
		log.Printf("Warning: backup scheduler not started: %v", err)
	} else {
		_, err = sched.NewJob(
			gocron.CronJob("0 22 * * *", false), // 10:00 PM daily
			gocron.NewTask(func() {
				dbs := backupDBs()
				backup.Run(backupDir, dbs)
			}),
			gocron.WithName("daily-backup"),
		)
		if err != nil {
			log.Printf("Warning: failed to schedule backup: %v", err)
		}

		exportDir := cfg.ExportDir
		_, err = sched.NewJob(
			gocron.CronJob("0 21 * * *", false), // 9:00 PM daily
			gocron.NewTask(func() {
				if err := datastore.ExportDailyAttendanceXLSX(db, exportDir); err != nil {
					log.Printf("Daily attendance export failed: %v", err)
				} else {
					log.Printf("Daily attendance exported to %s", exportDir)
				}
			}),
			gocron.WithName("daily-attendance-export"),
		)
		if err != nil {
			log.Printf("Warning: failed to schedule attendance export: %v", err)
		}

		// Report cron jobs
		reportDB := db
		reportDir := cfg.ReportDir
		_, err = sched.NewJob(
			gocron.CronJob("30 21 * * *", false), // 9:30 PM daily
			gocron.NewTask(func() {
				reports.RunDailyAttendance(reportDB, reportDir)
			}),
			gocron.WithName("report-daily-attendance"),
		)
		if err != nil {
			log.Printf("Warning: failed to schedule daily attendance report: %v", err)
		}

		_, err = sched.NewJob(
			gocron.CronJob("0 21 * * 0", false), // Sunday 9 PM
			gocron.NewTask(func() {
				reports.RunWeeklyAudit(reportDB, reportDir)
			}),
			gocron.WithName("report-weekly-audit"),
		)
		if err != nil {
			log.Printf("Warning: failed to schedule weekly audit report: %v", err)
		}

		_, err = sched.NewJob(
			gocron.CronJob("0 7 1 * *", false), // 1st of month 7 AM
			gocron.NewTask(func() {
				reports.RunMonthlyDashboard(reportDB, reportDir)
			}),
			gocron.WithName("report-monthly-dashboard"),
		)
		if err != nil {
			log.Printf("Warning: failed to schedule monthly dashboard report: %v", err)
		}

		_, err = sched.NewJob(
			gocron.CronJob("0 18 * * *", false), // 6 PM daily — process subscriptions
			gocron.NewTask(func() {
				reports.ProcessSubscriptions(reportDB, reportDir)
			}),
			gocron.WithName("report-subscriptions"),
		)
		if err != nil {
			log.Printf("Warning: failed to schedule report subscriptions: %v", err)
		}

		sched.Start()
		log.Printf("  Backup:  daily at 10:00 PM → %s", backupDir)
		log.Printf("  Export:  daily at 9:00 PM → %s", exportDir)
		log.Printf("  Reports: daily/weekly/monthly → %s", reportDir)

		schedulerUI := scheduler.NewHandler(sched)
		schedulerUI.RegisterRoutes(mux, func(next http.HandlerFunc) http.HandlerFunc {
			return handlers.NoCache(app.RequireSuperAdminAPI(next))
		})
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down...")

		// Shutdown backup on exit
		dbs := backupDBs()
		backup.RunOnShutdown(backupDir, dbs)

		if sched != nil {
			sched.Shutdown()
		}
		if watcher != nil {
			watcher.Stop()
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdownCtx)
		db.Close()
	}()

	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal("Server error:", err)
	}
}
