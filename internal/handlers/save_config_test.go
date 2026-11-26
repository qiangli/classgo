package handlers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"classgo/internal/models"
)

// TestSaveConfig_PreservesOperatorFields locks in the read-modify-write
// behavior of saveConfig: any field the operator put in their config.json
// (outpost.*, port, db_path, *_dir) must survive
// a runtime save triggered by, e.g., a PIN-mode toggle. Previously
// saveConfig rebuilt the file from 5 fields and clobbered the rest.
func TestSaveConfig_PreservesOperatorFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	// Simulate an operator's existing config.json — the kind a real
	// installation would have after pasting the outpost block in.
	operatorFile := `{
  "app_name": "LERN",
  "data_dir": "/var/classgo/data",
  "backup_dir": "/var/classgo/backups",
  "export_dir": "/var/classgo/exports",
  "report_dir": "/var/classgo/reports",
  "pin_mode": "off",
  "port": 9090,
  "db_path": "/var/classgo/classgo.db",
  "administrators": [{"username": "alice", "role": "superadmin"}],
  "outpost": {
    "sso": true,
    "sso_secret": "deadbeef",
    "admin_url": "http://127.0.0.1:17777",
    "app_name": "lern",
    "provisioning_token": "ptok",
    "cloud_login_url": "https://example.com/tile"
  }
}`
	if err := os.WriteFile(path, []byte(operatorFile), 0644); err != nil {
		t.Fatal(err)
	}

	// App represents the running classgo: it owns AppName, DataDir,
	// PinMode, Administrators at runtime. Everything else is operator
	// territory and must round-trip unchanged.
	app := &App{
		AppName:    "LERN",
		DataDir:    "/var/classgo/data",
		PinMode:    "center", // mutated value — the only one that should change
		ConfigPath: path,
		Administrators: []models.Administrator{
			{Username: "alice", Role: "superadmin"},
		},
	}
	app.saveConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("config file gone after saveConfig: %v", err)
	}
	var got models.Config
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("saved file is not valid JSON: %v\n%s", err, data)
	}

	// Runtime-owned field actually changed.
	if got.PinMode != "center" {
		t.Errorf("PinMode = %q, want %q", got.PinMode, "center")
	}
	// Operator-owned fields preserved.
	if got.BackupDir != "/var/classgo/backups" {
		t.Errorf("BackupDir clobbered: %q", got.BackupDir)
	}
	if got.ExportDir != "/var/classgo/exports" {
		t.Errorf("ExportDir clobbered: %q", got.ExportDir)
	}
	if got.ReportDir != "/var/classgo/reports" {
		t.Errorf("ReportDir clobbered: %q", got.ReportDir)
	}
	if got.Port != 9090 {
		t.Errorf("Port clobbered: %d, want 9090", got.Port)
	}
	if got.DBPath != "/var/classgo/classgo.db" {
		t.Errorf("DBPath clobbered: %q", got.DBPath)
	}
	if !got.Outpost.SSOOn() {
		t.Errorf("Outpost.SSO clobbered")
	}
	if got.Outpost.SSOSecret != "deadbeef" {
		t.Errorf("Outpost.SSOSecret clobbered: %q", got.Outpost.SSOSecret)
	}
	if got.Outpost.AdminURL != "http://127.0.0.1:17777" {
		t.Errorf("Outpost.AdminURL clobbered: %q", got.Outpost.AdminURL)
	}
	if got.Outpost.AppName != "lern" {
		t.Errorf("Outpost.AppName clobbered: %q", got.Outpost.AppName)
	}
	if got.Outpost.ProvisioningToken != "ptok" {
		t.Errorf("Outpost.ProvisioningToken clobbered: %q", got.Outpost.ProvisioningToken)
	}
	if got.Outpost.CloudLoginURL != "https://example.com/tile" {
		t.Errorf("Outpost.CloudLoginURL clobbered: %q", got.Outpost.CloudLoginURL)
	}
}

// TestSaveConfig_EmptyConfigPathFallback covers the first-run / test-
// without-explicit-setup scenario: ConfigPath is empty, saveConfig falls
// back to the legacy "./config.json" path so the historical hardcoded
// target still works for callers that never threaded the path through.
func TestSaveConfig_EmptyConfigPathFallback(t *testing.T) {
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	app := &App{
		AppName: "LERN",
		PinMode: "off",
		// ConfigPath: "" — emulates main_test setup paths that never wired it
	}
	app.saveConfig()

	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatalf("fallback ./config.json not written: %v", err)
	}
}
