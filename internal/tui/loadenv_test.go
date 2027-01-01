package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gowtham-sai-yadav/entangle/internal/launcher"
)

// The cockpit side of dotenv loading: no terminal and no Claude are needed.

// TestWithEnv walks the cockpit's asynchronous read: the launch continues with
// the variables once read, and not at all when the read was cancelled.
func TestWithEnv(t *testing.T) {
	// Keep the test away from the accounts of whoever runs it.
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	// Stands for the project directory, with an ordinary .env inside.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Lookup does not create anything: only the account name matters here.
	a, err := launcher.Lookup("work")
	if err != nil {
		t.Fatal(err)
	}
	// The continuation only records what it was given; no process is started.
	var got []string
	// It stands for the code that would start Claude after the read.
	then := func(m model, env launcher.EnvFile) (tea.Model, tea.Cmd) {
		got = env.Vars
		return m, nil
	}
	// A bare model is enough: withEnv only reads the launch state.
	m := model{}
	// The switch a person flips with "e" on the launch screen.
	m.ln.loadEnv = true

	// Running the command by hand plays the part of the Bubble Tea runtime.
	next, cmd := m.withEnv(a, dir, then)
	msg := cmd().(envLoadedMsg)
	// Cancelling first: the late answer must be dropped.
	// Same state as after the person pressed esc while waiting.
	cancelled := next.(model).handlePendingKey(tea.KeyMsg{Type: tea.KeyEsc})
	cancelled.envLoaded(msg)
	// "got" is only set by the continuation, so it proves whether it ran.
	if got != nil {
		t.Fatal("a cancelled read still launched")
	}
	// The same answer, delivered to a model still waiting for it.
	next.(model).envLoaded(msg)
	// Exactly the variable written in the file, nothing from the shell.
	if len(got) != 1 || got[0] != "A=1" {
		t.Fatalf("got %q", got)
	}
}
