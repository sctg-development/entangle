package perplexity

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRun replaces the command runner with a script keyed on the command line.
func fakeRun(t *testing.T, handler func(dir, line string) (string, error)) *[]string {
	t.Helper()
	var calls []string
	old := run
	run = func(dir, name string, args ...string) (string, error) {
		line := name + " " + strings.Join(args, " ")
		calls = append(calls, line)
		return handler(dir, line)
	}
	t.Cleanup(func() { run = old })
	return &calls
}

func TestPrepareAnchorUsesExistingCheckout(t *testing.T) {
	calls := fakeRun(t, func(_, line string) (string, error) {
		if strings.HasPrefix(line, "git remote get-url") {
			return "git@github.com:me/x.git", nil
		}
		return "", errors.New("unexpected " + line)
	})
	a, err := PrepareAnchor(t.TempDir())
	if err != nil || a.Created || len(*calls) != 1 {
		t.Fatalf("%+v %v %v", a, err, *calls)
	}
}

func TestPrepareAnchorRefusesPublicRepo(t *testing.T) {
	fakeRun(t, func(_, line string) (string, error) {
		switch {
		case strings.HasPrefix(line, "git remote"):
			return "", errors.New("no remote")
		case strings.HasPrefix(line, "gh auth status"):
			return "ok", nil
		case strings.HasPrefix(line, "gh api user"):
			return "me", nil
		case strings.HasPrefix(line, "gh repo view"):
			return "false", nil
		}
		return "", errors.New("unexpected " + line)
	})
	fakeGH(t)
	_, err := PrepareAnchor(filepath.Join(t.TempDir(), AnchorName))
	if err == nil || !strings.Contains(err.Error(), "public") {
		t.Fatalf("want a public-repo refusal, got %v", err)
	}
}

func TestPrepareAnchorCreatesPrivateRepo(t *testing.T) {
	var created bool
	calls := fakeRun(t, func(dir, line string) (string, error) {
		switch {
		case strings.HasPrefix(line, "git remote"):
			if created {
				return "https://github.com/me/perplexity-archive.git", nil
			}
			return "", errors.New("no remote")
		case strings.HasPrefix(line, "gh auth status"):
			return "ok", nil
		case strings.HasPrefix(line, "gh api user"):
			return "me", nil
		case strings.HasPrefix(line, "gh repo view"):
			return "", errors.New("not found")
		case strings.HasPrefix(line, "gh repo create"):
			created = true
			return "", nil
		}
		return "", errors.New("unexpected " + line)
	})
	fakeGH(t)
	a, err := PrepareAnchor(filepath.Join(t.TempDir(), AnchorName))
	if err != nil || !a.Created {
		t.Fatalf("%+v %v", a, err)
	}
	var create string
	for _, c := range *calls {
		if strings.HasPrefix(c, "gh repo create") {
			create = c
		}
	}
	if !strings.Contains(create, "--private") || !strings.Contains(create, "me/perplexity-archive") {
		t.Errorf("create must be private and named after the login: %q", create)
	}
	for _, c := range *calls {
		if strings.Contains(c, "delete") {
			t.Errorf("nothing may be deleted: %q", c)
		}
	}
}

// fakeGH puts an executable called gh on PATH so GHReady's LookPath succeeds.
func fakeGH(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	name := "gh"
	if os.PathSeparator == '\\' {
		name = "gh.exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
