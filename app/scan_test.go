package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// backupDirSet returns the set of sub-directory names inside a backup folder.
func backupDirSet(t *testing.T, dir string) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	set := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			set[e.Name()] = true
		}
	}
	return set
}

func TestDoScanFirstRunBacksUpAll(t *testing.T) {
	data := t.TempDir()
	backups := t.TempDir()
	DataFolder = data
	SetBackupFolder(backups)
	LastTree = nil
	scanStateFile = filepath.Join(t.TempDir(), "state.json")
	t.Cleanup(func() { LastTree = nil; scanStateFile = "" })

	if err := os.WriteFile(filepath.Join(data, "sandbox1"), []byte("save"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "profile_survival.1"), []byte("profile"), 0644); err != nil {
		t.Fatal(err)
	}

	before := dataVersion.Load()
	DoScan()

	if dataVersion.Load() == before {
		t.Fatal("dataVersion was not bumped by the startup scan")
	}

	dirs := backupDirSet(t, backups)
	if len(dirs) != 1 {
		t.Fatalf("expected one backup folder, got %d", len(dirs))
	}
	for name := range dirs {
		for _, want := range []string{"sandbox1", "profile_survival.1"} {
			if _, err := os.Stat(filepath.Join(backups, name, want)); err != nil {
				t.Fatalf("startup backup missing %q: %v", want, err)
			}
		}
	}
}

func TestDoScanStartupComparesPersistedState(t *testing.T) {
	data := t.TempDir()
	backups := t.TempDir()
	DataFolder = data
	SetBackupFolder(backups)
	LastTree = nil
	scanStateFile = filepath.Join(t.TempDir(), "state.json")
	t.Cleanup(func() { LastTree = nil; scanStateFile = "" })

	changed := filepath.Join(data, "sandbox1")
	unchanged := filepath.Join(data, "profile_survival.1")
	if err := os.WriteFile(changed, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unchanged, []byte("p1"), 0644); err != nil {
		t.Fatal(err)
	}

	// First run backs up everything and persists the state.
	DoScan()
	first := backupDirSet(t, backups)
	if len(first) != 1 {
		t.Fatalf("expected one backup folder after first run, got %d", len(first))
	}

	// Simulate a restart: restore the persisted state, then change one file.
	LastTree = loadScanState()
	if LastTree == nil {
		t.Fatal("scan state was not persisted")
	}
	future := time.Now().Add(2 * time.Minute)
	if err := os.WriteFile(changed, []byte("v2"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(changed, future, future); err != nil {
		t.Fatal(err)
	}

	DoScan()

	dirs := backupDirSet(t, backups)
	var added string
	for name := range dirs {
		if !first[name] {
			added = name
		}
	}
	if added == "" {
		t.Fatal("startup comparison did not create a new backup for the changed file")
	}
	if _, err := os.Stat(filepath.Join(backups, added, "sandbox1")); err != nil {
		t.Fatalf("new backup missing the changed file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backups, added, "profile_survival.1")); !os.IsNotExist(err) {
		t.Fatalf("unchanged file was backed up again: %v", err)
	}
}

func TestBackupsVersionHandler(t *testing.T) {
	before := dataVersion.Load()
	bumpDataVersion()

	req := httptest.NewRequest(http.MethodGet, "/api/backups/version", nil)
	w := httptest.NewRecorder()
	backupsVersionHandler(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var res struct {
		Version int64 `json:"version"`
	}
	if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.Version <= before {
		t.Fatalf("version = %d, want > %d", res.Version, before)
	}
}

// TestAdoptLatestBackupSkipsIdenticalInstall: with no saved state, an identical
// backup means nothing was played, so no new folder is created.
func TestAdoptLatestBackupSkipsIdenticalInstall(t *testing.T) {
	backups := t.TempDir()
	data := t.TempDir()
	SetBackupFolder(backups)
	DataFolder = data
	scanStateFile = filepath.Join(t.TempDir(), "state.json")
	defer func() { scanStateFile = "" }()

	// Live save.
	save := []byte("save content")
	if err := os.WriteFile(filepath.Join(data, "sandbox1"), save, 0644); err != nil {
		t.Fatal(err)
	}

	// Newest backup already holds the same bytes.
	dir := filepath.Join(backups, "2026-12-01-10-00-00")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sandbox1"), save, 0644); err != nil {
		t.Fatal(err)
	}

	list, err := NewListScan(DataFolder)
	if err != nil {
		t.Fatal(err)
	}
	if !adoptLatestBackup(list) {
		t.Fatal("expected the identical backup to be adopted")
	}
	if loadScanState() == nil {
		t.Fatal("scan state should be recorded after adopting")
	}
}

// TestAdoptLatestBackupDetectsChange: a different byte means a real backup.
func TestAdoptLatestBackupDetectsChange(t *testing.T) {
	backups := t.TempDir()
	data := t.TempDir()
	SetBackupFolder(backups)
	DataFolder = data

	if err := os.WriteFile(filepath.Join(data, "sandbox1"), []byte("new save"), 0644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(backups, "2026-12-01-10-00-00")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sandbox1"), []byte("old save"), 0644); err != nil {
		t.Fatal(err)
	}

	list, _ := NewListScan(DataFolder)
	if adoptLatestBackup(list) {
		t.Fatal("changed content must still produce a backup")
	}
}

// TestDoScanSkipsIdenticalRewrite: a new mtime with identical content must not
// create another backup (the game rewrites saves on launch/quit).
func TestDoScanSkipsIdenticalRewrite(t *testing.T) {
	data := t.TempDir()
	backups := t.TempDir()
	DataFolder = data
	SetBackupFolder(backups)
	LastTree = nil
	scanStateFile = filepath.Join(t.TempDir(), "state.json")
	t.Cleanup(func() { LastTree = nil; scanStateFile = "" })

	f := filepath.Join(data, "sandbox1")
	if err := os.WriteFile(f, []byte("same content"), 0644); err != nil {
		t.Fatal(err)
	}

	DoScan()
	first := backupDirSet(t, backups)
	if len(first) != 1 {
		t.Fatalf("expected one backup after first run, got %d", len(first))
	}

	// Simulate a restart with identical content but a new mtime.
	LastTree = loadScanState()
	if LastTree == nil {
		t.Fatal("scan state was not persisted")
	}
	future := time.Now().Add(2 * time.Minute)
	if err := os.Chtimes(f, future, future); err != nil {
		t.Fatal(err)
	}

	DoScan()
	for name := range backupDirSet(t, backups) {
		if !first[name] {
			t.Fatalf("duplicate backup created for an identical rewrite: %s", name)
		}
	}
}
