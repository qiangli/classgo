//go:build unix

package fsperm_test

import (
	"os"
	"path/filepath"
	"testing"

	"classgo/internal/fsperm"
)

func perm(t *testing.T, p string) os.FileMode {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// swapForSymlink replaces path with a symlink to target once the Lstat
// check has passed.
func swapForSymlink(t *testing.T, path, target string) {
	t.Helper()
	t.Cleanup(fsperm.SetAfterLstatHook(func(p string) {
		if p != path {
			return
		}
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}))
}

// TestTightenFile_SymlinkSwappedInAfterCheckIsNotFollowed: a file replaced
// by a symlink between the check and the change is left alone, and the
// symlink's target keeps its mode.
func TestTightenFile_SymlinkSwappedInAfterCheckIsNotFollowed(t *testing.T) {
	dir := t.TempDir()
	path, target := filepath.Join(dir, "backup-x.zip"), filepath.Join(dir, "elsewhere")
	for _, p := range []string{path, target} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chmod(p, 0o644)
	}
	swapForSymlink(t, path, target)

	fsperm.TightenFile(path, fsperm.GroupOther)
	if m := perm(t, target); m != 0o644 {
		t.Errorf("symlink target changed to %04o; want it left at 0644", m)
	}
}

// TestPrivateDir_SymlinkSwappedInAfterCheckIsNotFollowed: the same for a
// directory; the result reports it as shared.
func TestPrivateDir_SymlinkSwappedInAfterCheckIsNotFollowed(t *testing.T) {
	root := t.TempDir()
	dir, target := filepath.Join(root, "backups"), filepath.Join(root, "elsewhere")
	for _, d := range []string{dir, target} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		os.Chmod(d, 0o755)
	}
	swapForSymlink(t, dir, target)

	res, _ := fsperm.PrivateDir(dir, fsperm.GroupOther)
	if m := perm(t, target); m != 0o755 {
		t.Errorf("symlink target dir changed to %04o; want it left at 0755", m)
	}
	if !res.Shared || res.Changed {
		t.Errorf("result %+v; want Shared and not Changed", res)
	}
}

// TestStrip_KeepsGroupAndSpecialBits: Other removes only world access and
// keeps group access and the setgid bit.
func TestStrip_KeepsGroupAndSpecialBits(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o775|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	res, err := fsperm.PrivateDir(dir, fsperm.Other)
	if err != nil || !res.Changed || res.OldMode != 0o775 || res.NewMode != 0o770 {
		t.Fatalf("PrivateDir = %+v, %v", res, err)
	}
	info, _ := os.Stat(dir)
	if info.Mode()&os.ModeSetgid == 0 || info.Mode().Perm() != 0o770 {
		t.Errorf("mode %v; want setgid kept and 0770", info.Mode())
	}
}
