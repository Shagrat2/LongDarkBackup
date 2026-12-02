package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// validBackupID reports whether id is a plain folder name inside the backup
// root (no separators, no "." / "..").
func validBackupID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	if strings.ContainsAny(id, `/\`) {
		return false
	}
	// Folders starting with "_" are internal (e.g. _internal edit snapshots)
	// and are not real backups; never allow deleting them.
	if strings.HasPrefix(id, "_") {
		return false
	}
	return filepath.Base(id) == id
}

// DeleteBackups removes the given backup folders (folder names inside the
// configured backup root). Ids are validated so a request cannot escape it.
func DeleteBackups(ids []string) error {
	root, err := filepath.Abs(GetBackupFolder())
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !validBackupID(id) {
			return fmt.Errorf("invalid backup id: %q", id)
		}
		target := filepath.Join(root, id)
		rel, err := filepath.Rel(root, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("invalid backup id: %q", id)
		}
		if err := os.RemoveAll(target); err != nil {
			return err
		}
	}
	return nil
}

// DoDeleteHandler deletes one or more backups. POST only, same-origin, with
// the folder name in the form field "id" (may be repeated to delete a group).
func DoDeleteHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if !isSameOrigin(r) {
		http.Error(w, T(MsgEditBadRequest), http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, T(MsgEditBadRequest), http.StatusBadRequest)
		return
	}
	ids := r.Form["id"]
	if len(ids) == 0 {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if err := DeleteBackups(ids); err != nil {
		http.Error(w, T(MsgDeleteFailed), http.StatusInternalServerError)
		return
	}
	bumpDataVersion()
	http.Redirect(w, r, "/", http.StatusFound)
}
