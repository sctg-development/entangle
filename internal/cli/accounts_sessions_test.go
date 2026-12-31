package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
)

// writeAccountSession records a one-prompt Claude session with the given id under
// configDir, which is enough for it to be listed.
func writeAccountSession(t *testing.T, configDir, id string) {
	t.Helper()
	// The folder name is the encoded form of the cwd recorded in the line below.
	dir := filepath.Join(configDir, "projects", "-work-app")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// A user event with a cwd gives the listing both a title and a project.
	line := `{"type":"user","cwd":"/work/app","message":{"content":"hello"}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
}

// twoAccounts builds a throwaway home with a default and a "work" account and
// returns the config directory of the latter. "shared" exists in both, "only"
// in "work" alone.
func twoAccounts(t *testing.T) string {
	t.Helper()
	home, accounts := t.TempDir(), t.TempDir()
	// Both spellings, so the real ~/.claude is never read on any platform.
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", accounts)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	// The default account is ~/.claude; a named one nests its config directory.
	work := filepath.Join(accounts, "work", "config")
	// The same id on both sides is what a copy between accounts produces.
	writeAccountSession(t, filepath.Join(home, ".claude"), "shared00-id")
	writeAccountSession(t, work, "shared00-id")
	writeAccountSession(t, work, "only0000-id")
	return work
}

// A session that only a named account holds must be listed and resolved to that
// account's directory, which is what share and send then pack from.
func TestResolveToolFindsNamedAccount(t *testing.T) {
	work := twoAccounts(t)

	// No tool, no project and no account: what `entangle share only0000` passes.
	owner, target, err := resolveTool(toolAll, "", "only0000", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	// The directory is what matters: with the default one, packing would fail.
	if owner != string(agent.ClaudeCode) || target.ConfigDir != work || target.SessionPrefix != "only0000-id" {
		t.Fatalf("got owner %q, target %+v", owner, target)
	}
}

// An id present in two accounts is ambiguous until --account settles it.
func TestResolveToolSharedID(t *testing.T) {
	work := twoAccounts(t)

	_, _, err := resolveTool(toolAll, "", "shared00", "", "", false)
	if err == nil || !strings.Contains(err.Error(), "--account") {
		t.Fatalf("want an error asking for --account, got %v", err)
	}
	_, target, err := resolveTool(toolAll, "", "shared00", "", "work", false)
	if err != nil || target.ConfigDir != work {
		t.Fatalf("got target %+v, err %v", target, err)
	}
	// The default account is located through the environment, not by path.
	// --account must win over the order the accounts are swept in.
	_, target, err = resolveTool(toolAll, "", "shared00", "", "default", false)
	if err != nil || target.ConfigDir != "" {
		t.Fatalf("got target %+v, err %v", target, err)
	}
}

// A mistyped account must not read as an account with nothing in it.
func TestFilterAccountUnknown(t *testing.T) {
	twoAccounts(t)
	// An empty input proves the error comes from the name itself.
	if _, err := filterAccount(nil, "wrok"); err == nil {
		t.Fatal("want an error for an unknown account")
	}
}
