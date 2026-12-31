package tui

import (
	"strings"
	"testing"

	"github.com/gowtham-sai-yadav/entangle/internal/launcher"
)

// `o` offers the accounts with the session's own one preselected, esc leaves
// without touching anything, and a missing project folder stops before any write.
func TestOpenWithAccountPicker(t *testing.T) {
	// The picker lists real accounts, so point entangle at throwaway ones: nothing
	// on the developer's machine must be read or linked.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	// Same nicknames as the fixture, this time existing on disk.
	for _, nick := range []string{"perso", "work"} {
		if _, err := launcher.CreateEmpty(nick); err != nil {
			t.Fatal(err)
		}
	}
	// The fixture selects its newest row, which belongs to "work".
	m, _, _ := twoAccountModel(t)

	m = press(t, m, "o")
	// The cursor must start on "work", not on the first account listed.
	if m.mode != modeOpen || m.ln.accounts[m.ln.acct] != "work" {
		t.Fatalf("mode=%v account=%d of %v", m.mode, m.ln.acct, m.ln.accounts)
	}
	if body := plain(m.View()); !strings.Contains(body, "work (current)") {
		t.Errorf("current account not marked:\n%s", body)
	}
	// press works on a copy of the model, so m stays on the picker afterwards.
	if got := press(t, m, "esc"); got.mode != modeList {
		t.Fatalf("esc: mode=%v", got.mode)
	}
	// The fixture's project, /w/api, does not exist.
	m = press(t, m, "enter")
	// The refusal is a screen with the reason, not a silent return to the list.
	if m.mode != modeResult || !strings.Contains(plain(m.View()), "project folder") {
		t.Fatalf("mode=%v\n%s", m.mode, plain(m.View()))
	}
}
