package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteBackups(t *testing.T) {
	root := t.TempDir()
	SetBackupFolder(root)

	mk := func(id string) {
		if err := os.MkdirAll(filepath.Join(root, id), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, id, "sandbox"), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	mk("2026-01-01-00-00-00")
	mk("2026-01-02-00-00-00")
	mk("keep")

	if err := DeleteBackups([]string{"2026-01-01-00-00-00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "2026-01-01-00-00-00")); !os.IsNotExist(err) {
		t.Fatal("backup was not deleted")
	}
	for _, id := range []string{"2026-01-02-00-00-00", "keep"} {
		if _, err := os.Stat(filepath.Join(root, id)); err != nil {
			t.Fatalf("%s should still exist: %v", id, err)
		}
	}

	// Path traversal and other malformed ids must be rejected.
	for _, bad := range []string{"", ".", "..", "../keep", "a/b", `a\b`} {
		if err := DeleteBackups([]string{bad}); err == nil {
			t.Fatalf("DeleteBackups(%q) should fail", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "keep")); err != nil {
		t.Fatal("traversal attempt deleted the keep folder")
	}
}

func TestDoDeleteHandler(t *testing.T) {
	root := t.TempDir()
	SetBackupFolder(root)
	id := "2026-01-01-00-00-00"
	if err := os.MkdirAll(filepath.Join(root, id), 0755); err != nil {
		t.Fatal(err)
	}

	exists := func() bool {
		_, err := os.Stat(filepath.Join(root, id))
		return err == nil
	}

	// GET must not delete anything.
	w := httptest.NewRecorder()
	DoDeleteHandler(w, httptest.NewRequest(http.MethodGet, "/delete/", nil))
	if w.Code != http.StatusFound {
		t.Fatalf("GET status = %d, want %d", w.Code, http.StatusFound)
	}
	if !exists() {
		t.Fatal("GET request deleted the backup")
	}

	// Cross-origin POST is rejected.
	req := httptest.NewRequest(http.MethodPost, "/delete/", strings.NewReader("id="+url.QueryEscape(id)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://evil.example")
	w = httptest.NewRecorder()
	DoDeleteHandler(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d, want %d", w.Code, http.StatusForbidden)
	}
	if !exists() {
		t.Fatal("cross-origin request deleted the backup")
	}

	// Same-origin POST deletes and redirects to the list.
	req = httptest.NewRequest(http.MethodPost, "/delete/", strings.NewReader("id="+url.QueryEscape(id)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	DoDeleteHandler(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("POST status = %d, want %d", w.Code, http.StatusFound)
	}
	if exists() {
		t.Fatal("backup was not deleted")
	}
}

func TestDeleteFormHTML(t *testing.T) {
	out := deleteFormHTML([]string{"2026-01-01-00-00-00", "2026-01-02-00-00-00"}, "\u00d7", "card-del", "Delete")
	for _, want := range []string{
		`method="post"`,
		`action="/delete/"`,
		`onsubmit="return confirm('`,
		`name="id" value="2026-01-01-00-00-00"`,
		`name="id" value="2026-01-02-00-00-00"`,
		`class="card-del"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("delete form missing %q: %s", want, out)
		}
	}
}
