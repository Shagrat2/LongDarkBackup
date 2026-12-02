package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

// scanStateFile overrides the persisted scan state path; tests use it to avoid
// touching the real user config directory.
var scanStateFile string

// scanStatePath returns the persisted scan state path, next to config.json.
func scanStatePath() (string, error) {
	if scanStateFile != "" {
		return scanStateFile, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "LongDarkBackup", "state.json"), nil
}

// loadScanState restores the previous file list so a restart can detect saves
// that changed while the app was not running. A missing or corrupt file yields
// nil, which makes the next scan back up everything.
func loadScanState() TFileList {
	path, err := scanStatePath()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var list TFileList
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	return list
}

// saveScanState persists the current file list for the next startup comparison.
func saveScanState(list TFileList) {
	path, err := scanStatePath()
	if err != nil {
		log.Println("Scan state path error:", err)
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Println("Scan state dir error:", err)
		return
	}
	data, err := json.Marshal(list)
	if err != nil {
		log.Println("Scan state marshal error:", err)
		return
	}

	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		log.Println("Scan state temp error:", err)
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		log.Println("Scan state write error:", err)
		return
	}
	if err := tmp.Close(); err != nil {
		log.Println("Scan state close error:", err)
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		log.Println("Scan state rename error:", err)
	}
}
