//go:build !windows

package launcher

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

// TestLoadEnvFilePipe reads from a named pipe, as mounted by 1Password, and
// checks that a timed-out read does not steal the next attempt's content.
func TestLoadEnvFilePipe(t *testing.T) {
	// A real FIFO behaves like the 1Password mount: zero size, and opening it
	// blocks until the other end shows up.
	p := filepath.Join(t.TempDir(), ".env")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skip("named pipes unavailable:", err)
	}
	// feed plays 1Password's part: it serves the content to one reader.
	feed := func() { _ = os.WriteFile(p, []byte("A=1\n"), 0o600) }

	// Nobody writes: the read must give up.
	// Shortened so that the test does not wait a full minute, then restored
	// for the other tests of the package.
	old := envReadTimeout
	defer func() { envReadTimeout = old }()
	envReadTimeout = 100 * time.Millisecond
	if _, err := LoadEnvFile(p); err == nil {
		t.Fatal("want a timeout")
	}

	// The second attempt is the one that matters: a reader left over from the
	// first would compete for the content and this read could come up empty.
	envReadTimeout = 5 * time.Second
	// Give the released reader time to leave before a writer shows up.
	time.Sleep(100 * time.Millisecond)
	go feed()
	env, err := LoadEnvFile(p)
	// The content must arrive whole despite the earlier, abandoned attempt.
	if err != nil || !slices.Equal(env.Vars, []string{"A=1"}) {
		t.Fatalf("got %v, %v", env.Vars, err)
	}
}
