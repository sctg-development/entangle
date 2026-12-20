package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
)

func TestSessionsSinceKeepsOnlyThisProjectAndThisRun(t *testing.T) {
	isolate(t)
	a, _ := Lookup("work")
	if err := Create(a); err != nil {
		t.Fatal(err)
	}
	// Made-up paths, not t.TempDir(): sessions recorded in OS temp folders are
	// hidden on purpose by claudedir (see IsEphemeralPath). SessionsSince only
	// compares paths, so the folders need not exist.
	project := "/work/proj"
	other := "/work/other"

	old := writeSession(t, a.ConfigDir, "-p-old", "old-session", project, "before the run")
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-time.Minute)
	writeSession(t, a.ConfigDir, "-p-new", "new-session", project, "during the run")
	writeSession(t, a.ConfigDir, "-p-other", "other-session", other, "another project")

	got, err := SessionsSince(a, project, start)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "new-session" {
		t.Fatalf("SessionsSince = %+v, want only new-session", got)
	}
}

func TestSaveSessionWritesPrivateFolderWithGitignore(t *testing.T) {
	project := t.TempDir()
	src := filepath.Join(t.TempDir(), "abc.jsonl")
	side := filepath.Join(filepath.Dir(src), "abc")
	if err := os.MkdirAll(side, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(side, "agent.jsonl"), []byte("sub\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := claudedir.Session{ID: "abc", File: src, SidecarDir: side}

	dst, err := SaveSession(s, project)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(project, PrivateSessionDir, "abc.jsonl"); dst != want {
		t.Errorf("saved to %q, want %q", dst, want)
	}
	if b, _ := os.ReadFile(filepath.Join(project, PrivateSessionDir, "abc", "agent.jsonl")); string(b) != "sub\n" {
		t.Errorf("sub-agent log not copied: %q", b)
	}
	ign, err := os.ReadFile(filepath.Join(project, PrivateSessionDir, ".gitignore"))
	if err != nil || !strings.Contains(string(ign), "\n*\n") {
		t.Errorf(".gitignore must exclude everything, got %q (%v)", ign, err)
	}

	// Saving again after the conversation moved on replaces the copy.
	if err := os.WriteFile(src, []byte("v2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveSession(s, project); err != nil {
		t.Fatalf("second save: %v", err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "v2\n" {
		t.Errorf("copy not refreshed: %q", b)
	}
}

func TestSaveSessionRefusesUnsafeInput(t *testing.T) {
	project := t.TempDir()
	if _, err := SaveSession(claudedir.Session{ID: "../evil", File: "x"}, project); err == nil {
		t.Error("a path-like session id was accepted")
	}
	if _, err := SaveSession(claudedir.Session{ID: "ok", File: "x"}, filepath.Join(project, "missing")); err == nil {
		t.Error("a missing project folder was accepted")
	}
}
