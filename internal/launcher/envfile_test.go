package launcher

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Tests of the dotenv loading that run on every system, with ordinary files.
// Named pipes are covered in envfile_unix_test.go.

// writeEnv creates a .env file with the given content in a temporary directory.
// It returns the path, ready to be handed to LoadEnvFile.
func writeEnv(t *testing.T, content string) string {
	t.Helper()
	// Private permissions, as a file holding secrets should have. The directory
	// is removed by the testing package when the test ends.
	p := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestLoadEnvFile checks the syntax people and 1Password produce, and that the
// account directory cannot be hijacked by the file.
func TestLoadEnvFile(t *testing.T) {
	// One sample per construct: comment, "export" prefix, quotes, a value on
	// several lines (private keys) and the entry that must be dropped.
	env, err := LoadEnvFile(writeEnv(t, "# comment\nexport B=\"two words\"\nA=1\nKEY=\"l1\nl2\"\nCLAUDE_CONFIG_DIR=/x\n"))
	if err != nil {
		t.Fatal(err)
	}
	// Sorted by name, and no CLAUDE_CONFIG_DIR.
	want := []string{"A=1", "B=two words", "KEY=l1\nl2"}
	// Compare the whole list, so that an unexpected entry fails too.
	if !slices.Equal(env.Vars, want) {
		t.Fatalf("got %q, want %q", env.Vars, want)
	}
}

// TestLoadEnvFileErrors makes sure failures never echo the file's content.
func TestLoadEnvFileErrors(t *testing.T) {
	// An unterminated quote makes the parser fail while holding the secret.
	_, err := LoadEnvFile(writeEnv(t, "TOKEN=\"s3cret\n"))
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("want an error that hides the content, got %v", err)
	}
	// A missing file and a directory are both refused.
	for _, p := range []string{filepath.Join(t.TempDir(), "none"), t.TempDir()} {
		if _, err := LoadEnvFile(p); err == nil {
			t.Fatalf("%s: want an error", p)
		}
	}
}

// TestSpecAddEnv checks that the account's own settings win over the file.
func TestSpecAddEnv(t *testing.T) {
	// X is set by both sides, Y only by the file.
	// Environment handling only: the command is built but never started.
	s := Spec{Path: "claude", Env: []string{"X=account"}}
	s.AddEnv(EnvFile{Vars: []string{"X=file", "Y=file"}})
	// Environ is what the child receives, after exec has removed duplicates.
	env := s.Cmd().Environ()
	// The account value must be present, the file value for X gone, and the
	// variable only the file defines kept.
	if !slices.Contains(env, "X=account") || slices.Contains(env, "X=file") || !slices.Contains(env, "Y=file") {
		t.Fatalf("wrong precedence: %v", s.Env)
	}
}

// TestResolveEnvPath covers the default name and relative paths.
func TestResolveEnvPath(t *testing.T) {
	// Input typed by a person -> expected location under the project.
	base := t.TempDir()
	for in, want := range map[string]string{"": ".env", "conf/prod.env": "conf/prod.env"} {
		// "" stands for a caller that gave no file name at all.
		got, err := ResolveEnvPath(in, base)
		if err != nil || got != filepath.Join(base, want) {
			t.Fatalf("%q: got %q, %v", in, got, err)
		}
	}
}
