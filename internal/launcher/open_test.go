package launcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
)

// put writes content to path, creating its parent directories.
// Test paths are nested, as real Claude layouts are.
func put(t *testing.T, path, content string) {
	t.Helper()
	// Private permissions, like the real config directories.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// openFixture returns a session in a source config directory, with one
// sub-agent log, and an empty destination config directory.
func openFixture(t *testing.T) (claudedir.Session, string) {
	t.Helper()
	// Only the layout matters: <config>/projects/<folder>/<id>.jsonl, from which
	// ShareSession derives the source config directory.
	src, dst := t.TempDir(), t.TempDir()
	file := filepath.Join(src, "projects", "-w", "id1.jsonl")
	// Two lines, so that a one-line destination is a proper beginning of it.
	put(t, file, "one\ntwo\n")
	put(t, filepath.Join(src, "projects", "-w", "id1", "agent.jsonl"), "a")
	// Only the fields ShareSession reads are filled in.
	return claudedir.Session{ID: "id1", Folder: "-w", File: file}, dst
}

// Both accounts must end up on the same file, and files added by the other
// account must come back on the next call.
func TestShareSessionLinks(t *testing.T) {
	s, dst := openFixture(t)
	// Running it twice covers both "nothing there" and "already linked".
	for range 2 { // the second call must be harmless
		// First opening: the destination has no project folder yet.
		shared, err := ShareSession(s, dst)
		if err != nil || !shared {
			t.Fatalf("shared=%v err=%v", shared, err)
		}
	}
	// SameFile compares inodes, which tells a link from an identical copy.
	a, _ := os.Stat(s.File)
	b, err := os.Stat(filepath.Join(dst, "projects", "-w", "id1.jsonl"))
	if err != nil || !os.SameFile(a, b) {
		t.Fatalf("transcript is not the same file: %v", err)
	}
	// Play the other account spawning a sub-agent after the first opening.
	put(t, filepath.Join(dst, "projects", "-w", "id1", "later.jsonl"), "b")
	// Second opening must link the new log back into the source account.
	if _, err := ShareSession(s, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.File), "id1", "later.jsonl")); err != nil {
		t.Fatalf("sub-agent log did not come back: %v", err)
	}
}

// An existing transcript is replaced only when nothing in it can be lost.
func TestShareSessionExistingCopy(t *testing.T) {
	for _, tc := range []struct {
		// In order: a stale beginning, a newer continuation, a diverged copy.
		existing, want string
		shared, fails  bool
	}{
		{existing: "one\n", want: "one\ntwo\n", shared: true},
		{existing: "one\ntwo\nthree\n", want: "one\ntwo\nthree\n"},
		{existing: "other\n", want: "other\n", fails: true},
	} {
		// Each case starts from fresh directories so none sees the previous link.
		t.Run(fmt.Sprintf("%q", tc.existing), func(t *testing.T) {
			s, dst := openFixture(t)
			file := filepath.Join(dst, "projects", "-w", "id1.jsonl")
			put(t, file, tc.existing)
			shared, err := ShareSession(s, dst)
			got, _ := os.ReadFile(file)
			// The content check is the point: a refused or kept file must be untouched.
			if shared != tc.shared || (err != nil) != tc.fails || string(got) != tc.want {
				t.Fatalf("shared=%v err=%v content=%q", shared, err, got)
			}
		})
	}
}

// Without hard links the session is copied, and the caller is told.
func TestShareSessionFallsBackToCopy(t *testing.T) {
	// Simulates accounts on different volumes, which a test cannot set up.
	old := linkFile
	linkFile = func(string, string) error { return errors.New("cross-device link") }
	// Restored for the other tests of the package, which need real links.
	defer func() { linkFile = old }()

	s, dst := openFixture(t)
	shared, err := ShareSession(s, dst)
	got, _ := os.ReadFile(filepath.Join(dst, "projects", "-w", "id1.jsonl"))
	if err != nil || shared || string(got) != "one\ntwo\n" {
		t.Fatalf("shared=%v err=%v content=%q", shared, err, got)
	}
}

// Only a registry entry whose process still runs counts as an open session.
func TestLiveSession(t *testing.T) {
	// A private home keeps the real accounts and their sessions out of the test.
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", root)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	// The test process itself is the one process certainly alive; pid 0 never is
	// taken as such.
	// Registry layout: <config>/sessions/<pid>.json.
	dir := filepath.Join(root, "work", "config", "sessions")
	put(t, filepath.Join(dir, "1.json"), fmt.Sprintf(`{"pid":%d,"sessionId":"running"}`, os.Getpid()))
	put(t, filepath.Join(dir, "2.json"), `{"pid":0,"sessionId":"crashed"}`)

	// The report must name the holder, it ends up in the message to the user.
	if nick, pid, live := LiveSession("running"); !live || nick != "work" || pid != os.Getpid() {
		t.Fatalf("got %q %d %v", nick, pid, live)
	}
	// A leftover registry file must not lock a session forever.
	if _, _, live := LiveSession("crashed"); live {
		t.Fatal("a dead process must not count")
	}
}

// The other account must see the project memory, including files written later,
// and a link left dangling must not block the next opening.
func TestShareSessionSharesMemory(t *testing.T) {
	s, dst := openFixture(t)
	src := filepath.Join(filepath.Dir(s.File), "memory")
	put(t, filepath.Join(src, "MEMORY.md"), "m")
	link := filepath.Join(dst, "projects", "-w", "memory")
	// Stand for a link to an account that has since been renamed.
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dst, "gone"), link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if _, err := ShareSession(s, dst); err != nil {
		t.Fatal(err)
	}
	// Written after the opening: only a linked directory shows it.
	put(t, filepath.Join(src, "new.md"), "n")
	if _, err := os.Stat(filepath.Join(link, "new.md")); err != nil {
		t.Fatal(err)
	}
}
