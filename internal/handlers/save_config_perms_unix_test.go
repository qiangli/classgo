//go:build unix

package handlers

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestSaveConfig_WritesOwnerOnly: config.json may hold the outpost SSO
// secret, so saveConfig leaves it 0600, both when it creates the file and
// when it rewrites an existing 0644 one.
func TestSaveConfig_WritesOwnerOnly(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)

	for name, existing := range map[string]bool{"new": false, "existing-0644": true} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if existing {
				if err := os.WriteFile(path, []byte(`{"app_name":"LERN"}`), 0o644); err != nil {
					t.Fatal(err)
				}
				os.Chmod(path, 0o644)
			}
			app := &App{AppName: "LERN", PinMode: "center", ConfigPath: path}
			app.saveConfig()
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if m := info.Mode().Perm(); m != 0o600 {
				t.Errorf("config.json mode %04o, want 0600", m)
			}
		})
	}
}
