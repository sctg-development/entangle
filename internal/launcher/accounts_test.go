package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
)

func writeSession(t *testing.T, configDir, folder, id, cwd, prompt string) string {
	t.Helper()
	dir := filepath.Join(configDir, "projects", folder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, id+".jsonl")
	body := `{"type":"user","cwd":"` + cwd + `","message":{"content":"` + prompt + `"}}` + "\n"
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// isolate gives a test its own home and accounts root.
func isolate(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	return home
}

func TestInstallHelpHasCurrentLinksPerTarget(t *testing.T) {
	for _, tc := range []struct {
		goos   string
		target Target
		want   []string
	}{
		{"darwin", CLI, []string{"claude.ai/install.sh", "brew install --cask claude-code", "code.claude.com/docs/en/setup"}},
		{"linux", CLI, []string{"claude.ai/install.sh"}},
		{"windows", CLI, []string{"claude.ai/install.ps1", "winget install Anthropic.ClaudeCode"}},
		{"darwin", Code, []string{"code.visualstudio.com/download", "brew install --cask visual-studio-code", "anthropic.claude-code"}},
		{"windows", Code, []string{"winget install Microsoft.VisualStudioCode", "Shell Command: Install 'code' command in PATH"}},
		{"darwin", Desktop, []string{"claude.com/download"}},
		{"linux", Desktop, []string{"ENTANGLE_CLAUDE_DESKTOP", "no official"}},
	} {
		fakeEnv(t, tc.goos, nil)
		got := InstallHelp(tc.target)
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s/%s help lacks %q:\n%s", tc.goos, tc.target, w, got)
			}
		}
	}
	fakeEnv(t, "linux", nil)
	if strings.Contains(InstallHelp(CLI), "brew") {
		t.Error("Homebrew advice must not be shown on Linux")
	}
}

func TestMissingToolErrorCarriesInstallHelp(t *testing.T) {
	fakeEnv(t, "linux", nil)
	a, _ := Lookup(DefaultAccount)
	for _, tg := range []Target{CLI, Code, Desktop} {
		_, err := Plan(tg, a, nil)
		var ni *NotInstalledError
		if !errors.As(err, &ni) || ni.Target != tg {
			t.Fatalf("%s: want NotInstalledError, got %v", tg, err)
		}
		if !strings.Contains(err.Error(), "http") {
			t.Errorf("%s: no link in %q", tg, err)
		}
		if Installed(tg) == nil {
			t.Errorf("%s: Installed should report the same absence", tg)
		}
	}
	fakeEnv(t, "linux", map[string]string{"claude": "/bin/claude"})
	if err := Installed(CLI); err != nil {
		t.Errorf("claude is on PATH but Installed says %v", err)
	}
}

func TestScanAllMergesAccountsAndTagsThem(t *testing.T) {
	home := isolate(t)
	writeSession(t, filepath.Join(home, ".claude"), "-w-api", "dddd1111-aaaa", "/w/api", "from default")
	work, _ := Lookup("work")
	if err := Create(work); err != nil {
		t.Fatal(err)
	}
	writeSession(t, work.ConfigDir, "-w-x", "wwww2222-bbbb", "/w/x", "from work")

	inv := ScanAll("")
	by := map[string]string{}
	for _, s := range inv.Sessions {
		by[s.Title] = s.Account
		if s.AccountDir == "" {
			t.Errorf("%q has no AccountDir", s.Title)
		}
	}
	if by["from default"] != "default" || by["from work"] != "work" {
		t.Fatalf("sessions/accounts = %v", by)
	}
	if len(inv.Accounts) != 2 {
		t.Errorf("accounts = %+v", inv.Accounts)
	}
}

func TestScanAllIsPlainWithoutNamedAccounts(t *testing.T) {
	home := isolate(t)
	writeSession(t, filepath.Join(home, ".claude"), "-w-api", "dddd1111-aaaa", "/w/api", "only one")
	inv := ScanAll("")
	if len(inv.Sessions) != 1 || inv.Sessions[0].Account != "" || len(inv.Accounts) != 0 {
		t.Errorf("a single account must look exactly as before: %+v", inv)
	}
}

func TestScanAllHonoursExplicitConfigDir(t *testing.T) {
	isolate(t)
	work, _ := Lookup("work")
	_ = Create(work)
	writeSession(t, work.ConfigDir, "-w-x", "wwww2222-bbbb", "/w/x", "from work")
	inv := ScanAll(work.ConfigDir)
	if len(inv.Accounts) != 0 {
		t.Errorf("--config-dir must not merge accounts: %+v", inv.Accounts)
	}
}

func TestScanAllListsAnAccountWhoseOnlySessionsAreNamed(t *testing.T) {
	isolate(t) // no ~/.claude at all
	work, _ := Lookup("work")
	_ = Create(work)
	writeSession(t, work.ConfigDir, "-w-x", "wwww2222-bbbb", "/w/x", "from work")
	inv := ScanAll("")
	if len(inv.Sessions) != 1 || inv.Sessions[0].Account != "work" {
		t.Fatalf("%+v", inv.Sessions)
	}
	found := false
	for _, id := range inv.Present {
		found = found || id == agent.ClaudeCode
	}
	if !found {
		t.Error("Claude Code must be listed as present")
	}
}

func TestCopySession(t *testing.T) {
	isolate(t)
	a, _ := Lookup("a")
	b, _ := Lookup("b")
	_ = Create(a)
	_ = Create(b)
	src := writeSession(t, a.ConfigDir, "-w-x", "wwww2222-bbbb", "/w/x", "hi")
	side := filepath.Join(a.ConfigDir, "projects", "-w-x", "wwww2222-bbbb", "subagents")
	_ = os.MkdirAll(side, 0o700)
	_ = os.WriteFile(filepath.Join(side, "agent-1.jsonl"), []byte("{}\n"), 0o600)

	sessions, err := claudedir.ListSessions(mustLocate(t, a.ConfigDir))
	if err != nil || len(sessions) != 1 {
		t.Fatalf("setup: %v %v", sessions, err)
	}
	dst, err := CopySession(sessions[0], b.ConfigDir)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(b.ConfigDir, "projects", "-w-x", "wwww2222-bbbb.jsonl")
	if dst != want {
		t.Errorf("dst = %s, want %s", dst, want)
	}
	got, _ := os.ReadFile(dst)
	orig, _ := os.ReadFile(src)
	if string(got) != string(orig) {
		t.Error("content differs")
	}
	if _, err := os.Stat(filepath.Join(b.ConfigDir, "projects", "-w-x", "wwww2222-bbbb", "subagents", "agent-1.jsonl")); err != nil {
		t.Errorf("sidecar not copied: %v", err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Error("the original must stay")
	}
	fi1, _ := os.Stat(src)
	fi2, _ := os.Stat(dst)
	if !fi1.ModTime().Equal(fi2.ModTime()) {
		t.Error("modification time not preserved")
	}
	if _, err := CopySession(sessions[0], b.ConfigDir); err == nil {
		t.Error("copying onto an existing session must be refused")
	}
	if _, err := CopySession(sessions[0], a.ConfigDir); err == nil {
		t.Error("copying onto itself must be refused")
	}
	bad := sessions[0]
	bad.Folder = "../escape"
	if _, err := CopySession(bad, b.ConfigDir); err == nil {
		t.Error("a path-escaping folder must be refused")
	}
}

func mustLocate(t *testing.T, dir string) claudedir.Paths {
	t.Helper()
	p, err := claudedir.Locate(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
