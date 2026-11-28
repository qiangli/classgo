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
	os.MkdirAll(homeDir, 0o700)
	os.MkdirAll(filepath.Join(homeDir, "data"), 0o700)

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
		os.WriteFile(configPath, data, 0o600) // owner-only: may hold the SSO secret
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

// backupManifestPath is where classgo records the backups it writes. It
// lives next to the SQLite database rather than in the backup folder (or
// the spreadsheet data dir, which by default contains the backup folder):
// anyone able to write the database's directory can already change the
// database directly, so the manifest is no weaker than the data it guards.
// See backup.ManifestName for the limits of that guarantee.
func backupManifestPath(cfg models.Config) string {
	dir := filepath.Dir(cfg.DBPath)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if b, err := filepath.Abs(cfg.BackupDir); err == nil && b == dir {
		log.Printf("WARN: backup dir %s is the database directory; keep backups in their own folder so the backup manifest is not alongside them", b)
	}
	return filepath.Join(dir, backup.ManifestName)
}

// autoRestoreIfEmpty restores empty tables at startup when attendance is
// empty (the DB appears to have lost data). Only a backup recorded in the
// manifest with a matching SHA-256 is used; see backup.RestoreRecorded.
func autoRestoreIfEmpty(db *sql.DB, backupDir, manifestPath string) (string, int) {
	var attendanceCount int
	db.QueryRow("SELECT COUNT(*) FROM attendance").Scan(&attendanceCount)
	if attendanceCount != 0 {
		return "", 0
	}
	backupFile, restored, err := backup.RestoreRecorded(backupDir, manifestPath, map[string]*sql.DB{"classgo": db})
	if err != nil {
		log.Printf("Warning: backup restore had errors: %v", err)
	} else if restored > 0 {
		log.Printf("Restored %d tables from %s", restored, filepath.Base(backupFile))
	}
	return backupFile, restored
}

func main() {
	cfg := loadConfig()

	if auth.FakeAuth {
		// A binary built with -tags e2efake (also via GOFLAGS) runs only
		// under the e2e suite, which sets the sandbox password.
		if os.Getenv(auth.FakeAdminPassEnv) == "" {
			log.Fatal("this is an e2efake test build (sandbox admin login); it runs only under the e2e suite and must never be deployed")
		}
		log.Println("WARNING: e2efake test build: admin login uses the sandbox e2e password, not the OS. Never deploy this binary.")
	}

	// Ensure the data directory exists, and remove other users' access to
	// the database, its directory and config.json before it is opened.
	os.MkdirAll(cfg.DataDir, 0o700)
	restrictStoragePerms(cfg, loadedConfigPath, defaultHomeDir())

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

	// Auto-restore only if DB appears to have lost data, and only from a
	// backup classgo itself recorded in the manifest.
	backupDir := cfg.BackupDir
	manifestPath := backupManifestPath(cfg)
	autoRestoreIfEmpty(db, backupDir, manifestPath)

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

	if err := app.RegisterRoutes(mux, staticFS); err != nil {
		log.Fatalf("static assets: %v", err)
	}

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
				backup.RunRecorded(backupDir, manifestPath, dbs)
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
		app.RegisterSchedulerRoutes(mux, schedulerUI)
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down...")

		// Shutdown backup on exit
		dbs := backupDBs()
		backup.RunOnShutdownRecorded(backupDir, manifestPath, dbs)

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
