package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

var LastTree TFileList

// setLastTree records the processed file list and persists it so the next
// startup can compare instead of backing up everything again.
func setLastTree(list TFileList) {
	LastTree = list
	saveScanState(list)
}

// mergeHashes copies content hashes from hashes into list by path.
func mergeHashes(list TFileList, hashes map[string]string) TFileList {
	for i := range list {
		if h, ok := hashes[list[i].Path]; ok {
			list[i].Hash = h
		}
	}
	return list
}

// seedMissingHashes fills content hashes for the loaded scan state so identical
// rewrites are skipped even when the saved state predates hashing.
func seedMissingHashes() {
	missing := false
	for _, it := range LastTree {
		if it.Hash == "" {
			missing = true
			break
		}
	}
	if !missing {
		return
	}
	for i := range LastTree {
		if LastTree[i].Hash != "" {
			continue
		}
		if h, err := hashFile(LastTree[i].Path); err == nil {
			LastTree[i].Hash = h
		}
	}
	saveScanState(LastTree)
}

func copyFileContents(src, dst string) (err error) {

	// open src
	in, err := os.OpenFile(src, os.O_RDONLY, 0644)
	if err != nil {
		log.Println("Error open src file: ", err)
		return
	}
	defer in.Close()

	// Lock src
	err = LockFile(in)
	if err != nil {
		log.Println("Error lock src", err)
		return
	}
	defer UnLockFile(in)

	// Create dest
	out, err := os.Create(dst)
	if err != nil {
		log.Println("Open dst", err)
		return
	}
	defer out.Close()

	// Copy data
	if _, err = io.Copy(out, in); err != nil {
		log.Println("Error copy", err)
		return
	}

	// Save cache
	err = out.Sync()
	return
}

func DoScan() {

	// Scan files
	itms, err := NewListScan(DataFolder)
	if err != nil {
		log.Println(err)
		return
	}

	// Compare against the last known file list. At startup it is restored from
	// disk; when no state exists (first run) every file counts as changed and
	// the current saves are backed up.
	fFoundFiles := itms.GetChanged(LastTree)

	// Without a saved state every file looks changed. Before creating a full
	// copy, check whether the newest backup already holds exactly this content:
	// nothing was played since, so a new backup would only duplicate it.
	if LastTree == nil {
		if done := adoptLatestBackup(itms); done {
			return
		}
	}

	// Not found
	if len(fFoundFiles) == 0 {
		return
	}

	// Wait finish change
	var stableList TFileList
	try := 0
	for {
		if try >= 30 {
			log.Println("Error wait changed")
			return
		}

		time.Sleep(1 * time.Second)

		tmpList, err := NewListScan(DataFolder)
		if err != nil {
			log.Println(err)
			return
		}

		// get changed
		fChFiles := tmpList.GetChanged(LastTree)
		if fFoundFiles.Equal(fChFiles) {
			stableList = tmpList
			break
		}

		fFoundFiles = fChFiles
		try++
	}

	// Ignore files whose content did not actually change: the game rewrites
	// saves on launch/quit, which bumps mtime only. Without this, every restart
	// would add a duplicate backup.
	oldHash := make(map[string]string, len(LastTree))
	for _, itm := range LastTree {
		oldHash[itm.Path] = itm.Hash
	}
	var toBackup TFileList
	for _, itm := range fFoundFiles {
		h, err := hashFile(itm.Path)
		if err != nil {
			log.Println("Hash error:", err)
			toBackup = append(toBackup, itm)
			continue
		}
		prev, had := oldHash[itm.Path]
		oldHash[itm.Path] = h
		if had && prev == h {
			continue
		}
		itm.Hash = h
		toBackup = append(toBackup, itm)
	}
	if len(toBackup) == 0 {
		// Nothing changed in content; only refresh mtimes/hashes.
		setLastTree(mergeHashes(stableList, oldHash))
		return
	}

	// Backup only changed files
	fFolderName := time.Now().Format("2006-01-02-15-04-05")
	fToFolder := filepath.Join(GetBackupFolder(), fFolderName)
	if err := os.MkdirAll(fToFolder, 0755); err != nil {
		log.Println("Cannot create backup folder:", err)
		return
	}

	log.Println("######")
	failed := make(map[string]bool)
	copied := 0
	for _, itm := range toBackup {
		destFile := filepath.Join(fToFolder, filepath.Base(itm.Path))
		if err := copyFileContents(itm.Path, destFile); err != nil {
			log.Println("Backup error:", err)
			os.Remove(destFile)
			failed[itm.Path] = true
			continue
		}

		copied++
		log.Println("### " + itm.Path)
	}

	// Notify the main page that new backup data is available.
	if copied > 0 {
		bumpDataVersion()
	}

	if len(failed) > 0 {
		// Keep the successful files and retry only the failed ones next scan
		processed := make(TFileList, 0, len(stableList))
		for _, itm := range stableList {
			if !failed[itm.Path] {
				processed = append(processed, itm)
			}
		}
		setLastTree(mergeHashes(processed, oldHash))

		if len(failed) == len(toBackup) {
			os.Remove(fToFolder)
		}
		return
	}

	// Mark changes as processed only after a complete backup
	setLastTree(mergeHashes(stableList, oldHash))
}

// adoptLatestBackup compares the live saves with the newest backup folder and,
// when every file is byte-identical, records the scan state instead of making
// another full backup. It reports whether the backup was skipped.
func adoptLatestBackup(itms TFileList) bool {
	latest := latestBackupFolder()
	if latest == "" {
		return false
	}

	checked := 0
	for i := range itms {
		name := filepath.Base(itms[i].Path)
		counterpart := filepath.Join(latest, name)
		same, h := filesIdentical(itms[i].Path, counterpart)
		if !same {
			return false
		}
		// Record the hash now so identical rewrites are skipped next time.
		itms[i].Hash = h
		checked++
	}

	if checked == 0 {
		return false
	}
	log.Printf("Saves unchanged since backup %s, skipping startup backup", filepath.Base(latest))
	setLastTree(itms)
	return true
}

// latestBackupFolder returns the most recent backup directory by name, which is
// the timestamp of when it was made.
func latestBackupFolder() string {
	entries, err := os.ReadDir(GetBackupFolder())
	if err != nil {
		return ""
	}
	var latest string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if len(name) < 19 {
			continue
		}
		if name > latest {
			latest = name
		}
	}
	if latest == "" {
		return ""
	}
	return filepath.Join(GetBackupFolder(), latest)
}

// filesIdentical reports whether two files have the same size and content and,
// when they match, returns the live file's hash so callers can store it.
func filesIdentical(a, b string) (bool, string) {
	ai, err := os.Stat(a)
	if err != nil {
		return false, ""
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false, ""
	}
	if ai.Size() != bi.Size() {
		return false, ""
	}
	ha, err := hashFile(a)
	if err != nil {
		return false, ""
	}
	hb, err := hashFile(b)
	if err != nil {
		return false, ""
	}
	return ha == hb, ha
}

// hashFile returns a content hash of the file.
func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func DoGarbage() {
	//!
}
