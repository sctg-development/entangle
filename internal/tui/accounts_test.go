package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
	"github.com/gowtham-sai-yadav/entangle/internal/transfer"
)

// twoAccountModel lists one Claude session per account plus a Codex one, with a
// real transcript on disk for the "work" session so a copy can actually happen.
func twoAccountModel(t *testing.T) (model, string, string) {
	t.Helper()
	root := t.TempDir()
	workDir := filepath.Join(root, "work", "config")
	persoDir := filepath.Join(root, "perso", "config")
	folder := "-w-api"
	file := filepath.Join(workDir, "projects", folder, "aaaa1111-cc.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(persoDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"type":"user"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cs := claudedir.Session{ID: "aaaa1111-cc", Folder: folder, File: file, ProjectPath: "/w/api"}
	sessions := []agent.Session{
		{Provider: agent.ClaudeCode, ID: "aaaa1111-cc", ShortID: "aaaa1111", ProjectPath: "/w/api", Title: "work one",
			Account: "work", AccountDir: workDir, ModTime: now, Ref: cs},
		{Provider: agent.ClaudeCode, ID: "bbbb2222-cc", ShortID: "bbbb2222", ProjectPath: "/p/x", Title: "perso one",
			Account: "perso", AccountDir: persoDir, ModTime: now.Add(-time.Hour)},
		{Provider: agent.Codex, ID: "019fcccc", ShortID: "019fcccc", Title: "codex one", ModTime: now.Add(-2 * time.Hour)},
	}
	accounts := []agent.Account{{Nick: "perso", ConfigDir: persoDir}, {Nick: "work", ConfigDir: workDir}}
	m := newModel("", transfer.Config{}, "0.6.0", "")
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 40})
	mm, _ = mm.(model).Update(sessionsMsg{sessions: sessions, accounts: accounts,
		present: []agent.ID{agent.ClaudeCode, agent.Codex}})
	return mm.(model), workDir, persoDir
}

// TestEveryAccountsSessionsAreListed: with several accounts the list is all of
// them, each Claude row says whose it is, and `a` narrows to one and back.
func TestEveryAccountsSessionsAreListed(t *testing.T) {
	m, _, _ := twoAccountModel(t)
	body := plain(m.View())
	for _, want := range []string{"work one", "perso one", "[work]", "[perso]"} {
		if !strings.Contains(body, want) {
			t.Errorf("view is missing %q", want)
		}
	}
	m = press(t, m, "a")
	if m.acctFilter != "perso" || len(m.list.Items()) != 1 {
		t.Fatalf("first a: filter=%q rows=%d", m.acctFilter, len(m.list.Items()))
	}
	m = press(t, m, "a")
	if m.acctFilter != "work" {
		t.Fatalf("second a: filter=%q", m.acctFilter)
	}
	m = press(t, m, "a")
	if m.acctFilter != "" || len(m.list.Items()) != 3 {
		t.Fatalf("third a should return to all, got %q / %d rows", m.acctFilter, len(m.list.Items()))
	}
}

// TestSingleAccountShowsNoAccountUI: nothing about accounts appears for someone
// with one (or no) account.
func TestSingleAccountShowsNoAccountUI(t *testing.T) {
	m := multiToolModel(t)
	body := plain(m.View())
	if strings.Contains(body, "copy session") || strings.Contains(body, "account:") {
		t.Errorf("single-account view mentions accounts:\n%s", body)
	}
	m = press(t, m, "a")
	if m.acctFilter != "" {
		t.Error("a must do nothing without several accounts")
	}
}

// TestCopySessionToAnotherAccount runs the whole flow: m, pick the other account,
// enter, and the transcript is in the destination.
func TestCopySessionToAnotherAccount(t *testing.T) {
	m, _, persoDir := twoAccountModel(t)
	m = press(t, m, "m")
	if m.mode != modeCopy {
		t.Fatalf("mode = %v, want the copy screen", m.mode)
	}
	if len(m.cpTargets) != 1 || m.cpTargets[0].Nick != "perso" {
		t.Fatalf("targets = %+v, want only the other account", m.cpTargets)
	}
	if v := plain(m.View()); !strings.Contains(v, "perso") || !strings.Contains(v, "work one") {
		t.Errorf("copy screen incomplete:\n%s", v)
	}
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter did nothing")
	}
	done, ok := cmd().(doneMsg)
	if !ok || done.err != nil {
		t.Fatalf("copy failed: %+v", done)
	}
	if _, err := os.Stat(filepath.Join(persoDir, "projects", "-w-api", "aaaa1111-cc.jsonl")); err != nil {
		t.Errorf("transcript not copied: %v", err)
	}
	if !mm.(model).reload {
		t.Error("the list must reload after a copy")
	}
	// Copying again must refuse rather than overwrite.
	if done, _ := copyToAccount(m.cpSession, m.cpTargets[0])().(doneMsg); done.err == nil {
		t.Error("second copy should be refused")
	}
}

// TestCopyOnlyForClaudeSessions: the key explains itself on a Codex row.
func TestCopyOnlyForClaudeSessions(t *testing.T) {
	m, _, _ := twoAccountModel(t)
	m.list.Select(2) // codex
	m = press(t, m, "m")
	if m.mode != modeResult || !strings.Contains(m.resTitle, "Claude") {
		t.Errorf("mode=%v title=%q", m.mode, m.resTitle)
	}
}

// TestLaunchScreenOffersTargetsAndInstallHelp: l opens the screen; a missing tool
// shows how to install it before anything is launched.
func TestLaunchScreenOffersTargetsAndInstallHelp(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir()) // nothing installed
	t.Setenv("ENTANGLE_CLAUDE_DESKTOP", "")
	m := multiToolModel(t)
	m = press(t, m, "l")
	if m.mode != modeLaunch {
		t.Fatalf("mode = %v", m.mode)
	}
	// Desktop is first, and a Mac under test may really have it installed; the CLI
	// is the one this test guarantees missing by emptying PATH.
	m = press(t, m, "j")
	v := plain(m.View())
	for _, want := range []string{"Claude Desktop", "Claude CLI", "VS Code", "default", "not installed"} {
		if !strings.Contains(v, want) {
			t.Errorf("launch screen is missing %q:\n%s", want, v)
		}
	}
	if !strings.Contains(v, "code.claude.com/docs/en/setup") {
		t.Errorf("no install help for the highlighted tool:\n%s", v)
	}
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("launching a missing tool must not run anything")
	}
	if got := mm.(model).ln.note; !strings.Contains(got, "not installed") {
		t.Errorf("note = %q", got)
	}
	m = mm.(model)
	m, _ = func() (model, tea.Cmd) { x, c := m.Update(tea.KeyMsg{Type: tea.KeyEsc}); return x.(model), c }()
	if m.mode != modeList {
		t.Error("esc should return to the list")
	}
}
