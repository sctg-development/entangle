package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fakeEnv(t *testing.T, os_ string, found map[string]string) {
	t.Helper()
	oldL, oldG, oldE, oldS, oldP := lookPath, goos, getenv, statFile, pathExists
	t.Cleanup(func() { lookPath, goos, getenv, statFile, pathExists = oldL, oldG, oldE, oldS, oldP })
	goos = os_
	pathExists = func(string) bool { return false }
	getenv = func(string) string { return "" }
	statFile = func(string) bool { return false }
	lookPath = func(n string) (string, error) {
		if p, ok := found[n]; ok {
			return p, nil
		}
		return "", errors.New("not found")
	}
}

func TestValidName(t *testing.T) {
	for _, ok := range []string{"work", "perso-2", "a.b_c", "7up"} {
		if ValidName(ok) != nil {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "-x", ".hidden", "a/b", `a\b`, "a b", "..", "a..b", strings.Repeat("x", 65)} {
		if ValidName(bad) == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestParseTarget(t *testing.T) {
	want := map[string]Target{
		"claude-cli": CLI, "claude-code": Code, "claude-desktop": Desktop, "Claude-Desktop": Desktop,
		// Legacy names, still baked into Dock apps and shortcuts made by older versions.
		"cli": CLI, "claude": CLI, "code": Code, "vscode": Code,
		"desktop": Desktop, "app": Desktop, "VSCode": Code,
	}
	for in, w := range want {
		if got, err := ParseTarget(in); err != nil || got != w {
			t.Errorf("ParseTarget(%q) = %v, %v; want %v", in, got, err, w)
		}
	}
	if _, err := ParseTarget("emacs"); err == nil {
		t.Error("unknown target accepted")
	}
}

func TestAccountsAreIsolated(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	b, _ := Lookup("perso")
	if a.ConfigDir == b.ConfigDir || a.VSCodeDir == b.VSCodeDir || a.DesktopDir == b.DesktopDir {
		t.Fatalf("accounts share a directory: %+v %+v", a, b)
	}
	if a.Exists {
		t.Fatal("account should not exist before Create")
	}
	if err := Create(a); err != nil {
		t.Fatal(err)
	}
	a, _ = Lookup("work")
	if !a.Exists {
		t.Fatal("account should exist after Create")
	}
}

func TestPlanCLI(t *testing.T) {
	fakeEnv(t, "linux", map[string]string{"claude": "/bin/claude"})
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	s, err := Plan(CLI, a, []string{"--resume"})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Foreground || s.Path != "/bin/claude" || !reflect.DeepEqual(s.Args, []string{"--resume"}) {
		t.Errorf("bad spec %+v", s)
	}
	if !reflect.DeepEqual(s.Env, []string{"CLAUDE_CONFIG_DIR=" + a.ConfigDir}) {
		t.Errorf("env = %v", s.Env)
	}
}

func TestPlanDefaultAccountHasNoOverride(t *testing.T) {
	fakeEnv(t, "linux", map[string]string{"claude": "/bin/claude", "code": "/bin/code"})
	d, err := Lookup(DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range []Target{CLI, Code} {
		s, err := Plan(tg, d, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Env) != 0 || len(s.Args) != 0 {
			t.Errorf("%s: default account must launch untouched, got %+v", tg, s)
		}
	}
}

func TestPlanCodeUsesSeparateInstance(t *testing.T) {
	fakeEnv(t, "linux", map[string]string{"code": "/bin/code"})
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	s, err := Plan(Code, a, []string{"/proj"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Foreground {
		t.Error("VS Code must not be waited on")
	}
	want := []string{"--user-data-dir", a.VSCodeDir, "/proj"}
	if !reflect.DeepEqual(s.Args, want) {
		t.Errorf("args = %v, want %v", s.Args, want)
	}
}

func TestPlanCodeMissing(t *testing.T) {
	fakeEnv(t, "linux", nil)
	a, _ := Lookup("work")
	if _, err := Plan(Code, a, nil); err == nil {
		t.Error("expected an error when code is not installed")
	}
}

func TestPlanDesktopMac(t *testing.T) {
	fakeEnv(t, "darwin", nil)
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	if _, err := Plan(Desktop, a, nil); err == nil {
		t.Fatal("expected an error when Claude.app is missing")
	}
	// ToSlash: filepath.Join yields backslashes when the tests run on Windows.
	pathExists = func(p string) bool { return filepath.ToSlash(p) == "/Applications/Claude.app" }
	s, err := Plan(Desktop, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-n", "-a", "Claude", "--args", "--user-data-dir=" + a.DesktopDir}
	if s.Path != "open" || !reflect.DeepEqual(s.Args, want) {
		t.Errorf("spec = %+v, want args %v", s, want)
	}
}

func TestPlanDesktopLinuxNeedsOverride(t *testing.T) {
	fakeEnv(t, "linux", nil)
	a, _ := Lookup("work")
	if _, err := Plan(Desktop, a, nil); err == nil {
		t.Error("expected an error without the app or an override")
	}
	getenv = func(k string) string {
		if k == "ENTANGLE_CLAUDE_DESKTOP" {
			return "/opt/claude"
		}
		return ""
	}
	s, err := Plan(Desktop, a, nil)
	if err != nil || s.Path != "/opt/claude" {
		t.Errorf("override ignored: %+v %v", s, err)
	}
}

func TestListFindsNamedAccounts(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", root)
	t.Setenv("HOME", t.TempDir()) // no ~/.claude: only named accounts show
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	for _, n := range []string{"zed", "alpha"} {
		a, _ := Lookup(n)
		if err := Create(a); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(filepath.Join(root, "not valid!"), 0o700) // ignored
	got, err := List()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, g := range got {
		names = append(names, g.Nick)
	}
	if !reflect.DeepEqual(names, []string{"alpha", "zed"}) {
		t.Errorf("names = %v", names)
	}
}

func TestSeedVSCodeDoesNotOverwrite(t *testing.T) {
	fakeEnv(t, "linux", nil)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	src := filepath.Join(home, ".config", "Code", "User")
	_ = os.MkdirAll(src, 0o700)
	_ = os.WriteFile(filepath.Join(src, "settings.json"), []byte(`{"a":1}`), 0o600)

	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	_ = Create(a)
	SeedVSCode(a)
	dst := filepath.Join(a.VSCodeDir, "User", "settings.json")
	if b, _ := os.ReadFile(dst); string(b) != `{"a":1}` {
		t.Fatalf("not seeded: %q", b)
	}
	_ = os.WriteFile(dst, []byte(`{"mine":true}`), 0o600)
	SeedVSCode(a)
	if b, _ := os.ReadFile(dst); string(b) != `{"mine":true}` {
		t.Fatalf("seed overwrote user edits: %q", b)
	}
}
