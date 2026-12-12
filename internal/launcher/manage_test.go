package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateEmptyRefusesExistingAndDefault(t *testing.T) {
	isolate(t)
	a, err := CreateEmpty("work")
	if err != nil || !a.Exists || !dirExists(a.ConfigDir) {
		t.Fatalf("CreateEmpty: %+v %v", a, err)
	}
	if _, err := CreateEmpty("work"); err == nil {
		t.Error("creating an existing account must fail")
	}
	if _, err := CreateEmpty(DefaultAccount); err == nil {
		t.Error("creating default must fail")
	}
	if _, err := CreateEmpty("../evil"); err == nil {
		t.Error("an unsafe name must fail")
	}
}

func TestRenameMovesEverything(t *testing.T) {
	isolate(t)
	a, _ := CreateEmpty("work")
	f := writeSession(t, a.ConfigDir, "-p", "s1", "/p", "hi")
	if _, err := Rename("work", "job"); err != nil {
		t.Fatal(err)
	}
	if dirExists(filepath.Dir(f)) {
		t.Error("old location still exists")
	}
	b, _ := Lookup("job")
	if _, err := os.Stat(filepath.Join(b.ConfigDir, "projects", "-p", "s1.jsonl")); err != nil {
		t.Errorf("session did not follow the rename: %v", err)
	}
}

func TestRenameErrors(t *testing.T) {
	isolate(t)
	CreateEmpty("a")
	CreateEmpty("b")
	for _, c := range [][2]string{{"a", "b"}, {"a", "a"}, {"a", DefaultAccount}, {"nope", "x"}, {"a", "bad/name"}} {
		if _, err := Rename(c[0], c[1]); err == nil {
			t.Errorf("Rename(%q,%q) should fail", c[0], c[1])
		}
	}
	if !dirExists(filepath.Dir(mustLookup(t, "a").ConfigDir)) || !dirExists(filepath.Dir(mustLookup(t, "b").ConfigDir)) {
		t.Error("a failed rename changed something")
	}
}

func TestDeleteOnlyTheNamedAccount(t *testing.T) {
	isolate(t)
	CreateEmpty("a")
	CreateEmpty("b")
	if _, err := Delete("a"); err != nil {
		t.Fatal(err)
	}
	if mustLookup(t, "a").Exists || !mustLookup(t, "b").Exists {
		t.Error("delete removed the wrong account")
	}
	if _, err := Delete(DefaultAccount); err == nil {
		t.Error("deleting default must fail")
	}
	if _, err := Delete("a"); err == nil {
		t.Error("deleting a missing account must fail")
	}
}

func TestConfirmedByNeedsTheExactName(t *testing.T) {
	for typed, want := range map[string]bool{"work": true, " work\n": true, "": false, "y": false, "yes": false, "Work": false, "wor": false} {
		if got := ConfirmedBy("work", typed); got != want {
			t.Errorf("ConfirmedBy(work,%q)=%v want %v", typed, got, want)
		}
	}
	if ConfirmedBy("", "") {
		t.Error("empty nick must never be confirmed")
	}
}

func mustLookup(t *testing.T, nick string) Account {
	t.Helper()
	a, err := Lookup(nick)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// "Renaming" the default account stores an alias in ~/.claude/.entangle.json,
// leaves the directory alone, and makes the alias a second name for it.
func TestRenameDefaultSetsAlias(t *testing.T) {
	home := isolate(t)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Rename(DefaultAccount, "perso"); err != nil {
		t.Fatal(err)
	}
	if Alias(DefaultAccount) != "perso" {
		t.Fatalf("alias = %q", Alias(DefaultAccount))
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", ConfigFileName)); err != nil {
		t.Fatalf("config file missing: %v", err)
	}
	if a, err := Lookup("perso"); err != nil || a.Nick != DefaultAccount {
		t.Fatalf("alias does not resolve to default: %+v %v", a, err)
	}
	if _, err := CreateEmpty("perso"); err == nil {
		t.Error("an account must not take the default's alias")
	}
	if _, err := Delete("perso"); err == nil {
		t.Error("deleting the default through its alias must fail")
	}
	if DisplayName(DefaultAccount) != "perso (default)" {
		t.Errorf("display = %q", DisplayName(DefaultAccount))
	}
	if _, err := Rename(DefaultAccount, DefaultAccount); err != nil || Alias(DefaultAccount) != "" {
		t.Errorf("renaming to default should clear the alias: %v %q", err, Alias(DefaultAccount))
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", ConfigFileName)); err == nil {
		t.Error("an empty config file should be removed")
	}
}

// Other keys of .entangle.json survive an alias change.
func TestSetAliasKeepsOtherKeys(t *testing.T) {
	isolate(t)
	CreateEmpty("w")
	p, _ := configPath("w")
	os.WriteFile(p, []byte(`{"future":{"x":1}}`), 0o600)
	if err := SetAlias("w", "boss"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), `"future"`) || Alias("w") != "boss" {
		t.Errorf("file = %s", data)
	}
}

// A shell started for a named account inherits its CLAUDE_CONFIG_DIR. entangle
// run from there must still treat "default" as ~/.claude, list only its
// sessions under it, and read its alias from ~/.claude/.entangle.json.
func TestDefaultIsStillHomeClaudeWhenEnvPointsAtANamedAccount(t *testing.T) {
	home := isolate(t)
	work, _ := CreateEmpty("work")
	writeSession(t, work.ConfigDir, "-w", "w1", "/w", "in work")
	writeSession(t, filepath.Join(home, ".claude"), "-d", "d1", "/d", "in default")
	if err := SetAlias(DefaultAccount, "perso"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", work.ConfigDir)

	d, err := Lookup(DefaultAccount)
	if err != nil || d.ConfigDir != filepath.Join(home, ".claude") {
		t.Fatalf("default = %+v, %v", d, err)
	}
	if got := DisplayName(DefaultAccount); got != "perso (default)" {
		t.Errorf("display = %q", got)
	}
	byAccount := map[string]string{}
	for _, s := range ScanAll("").Sessions {
		byAccount[s.ID] = s.Account
	}
	if byAccount["d1"] != DefaultAccount || byAccount["w1"] != "work" {
		t.Errorf("sessions are tagged %v", byAccount)
	}
	spec, err := Plan(CLI, d, nil)
	if err == nil {
		for _, kv := range spec.Cmd().Env {
			if strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") {
				t.Errorf("default launch inherits %s", kv)
			}
		}
	}
}
