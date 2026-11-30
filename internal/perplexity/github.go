package perplexity

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Claude Code moves a session to claude.ai by cloning the folder's
// repository into the cloud, so the folder an import is attached to must be a git
// checkout with a GitHub remote. This file prepares one with the user's own `gh`.
//
// Nothing here reads or stores a token: `gh` holds the login and is only run.
// And nothing here deletes anything. The repository holds no conversation text
// (sessions live in Claude Code's own folder), so a single private repo can be
// reused indefinitely.

// AnchorName is the repository, and local folder, used when none is given.
const AnchorName = "perplexity-archive"

// run executes a command and returns its trimmed combined output. A variable so
// tests can replace it; the real one needs `gh` and a network.
var run = func(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// DefaultAnchorDir is where the anchor repository is cloned by default.
func DefaultAnchorDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, AnchorName), nil
}

// GitHubRemote returns dir's origin URL when dir is a git checkout whose origin
// is on github.com.
func GitHubRemote(dir string) (string, bool) {
	out, err := run(dir, "git", "remote", "get-url", "origin")
	if err != nil {
		return "", false
	}
	return out, strings.Contains(out, "github.com")
}

// GHReady says whether `gh` is installed and logged in, with a message that
// tells the user what to do when it is not.
func GHReady() error {
	if _, err := exec.LookPath("gh"); err != nil {
		return errors.New("the GitHub CLI (gh) is not installed: https://cli.github.com")
	}
	if _, err := run("", "gh", "auth", "status"); err != nil {
		return errors.New("gh is not logged in: run `gh auth login`")
	}
	return nil
}

// Anchor is a ready-to-use checkout.
type Anchor struct {
	Dir     string
	Remote  string
	Created bool // the repository was created on GitHub by this call
}

// PrepareAnchor makes dir a checkout of a private GitHub repository named after
// it, reusing what is already there. In order:
//
//   - dir is already a checkout with a GitHub remote: use it as is.
//   - the repository exists on the user's account: clone it into dir.
//   - otherwise: create it, private, and clone it.
//
// An existing public repository is refused; this is a place for private work.
func PrepareAnchor(dir string) (Anchor, error) {
	if remote, ok := GitHubRemote(dir); ok {
		return Anchor{Dir: dir, Remote: remote}, nil
	}
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		if entries, _ := os.ReadDir(dir); len(entries) > 0 {
			return Anchor{}, fmt.Errorf("%s exists but is not a git checkout with a GitHub remote; pick another --project", dir)
		}
	}
	if err := GHReady(); err != nil {
		return Anchor{}, err
	}
	login, err := run("", "gh", "api", "user", "--jq", ".login")
	if err != nil || login == "" {
		return Anchor{}, fmt.Errorf("could not read your GitHub login: %s", orString(login, err))
	}
	name := filepath.Base(dir)
	slug := login + "/" + name
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Anchor{}, err
	}

	created := false
	priv, err := run("", "gh", "repo", "view", slug, "--json", "isPrivate", "--jq", ".isPrivate")
	switch {
	case err == nil && priv != "true":
		return Anchor{}, fmt.Errorf("github.com/%s is public; use a private repository", slug)
	case err == nil:
		if out, err := run(parent, "gh", "repo", "clone", slug, name); err != nil {
			return Anchor{}, fmt.Errorf("clone %s: %s", slug, orString(out, err))
		}
	default:
		// --add-readme gives the repo a first commit; an empty repository cannot be
		// cloned into the cloud.
		if out, err := run(parent, "gh", "repo", "create", slug, "--private", "--add-readme", "--clone",
			"--description", "Anchor repo for importing chat history into Claude Code (holds no conversations)"); err != nil {
			return Anchor{}, fmt.Errorf("create %s: %s", slug, orString(out, err))
		}
		created = true
	}
	remote, ok := GitHubRemote(dir)
	if !ok {
		return Anchor{}, fmt.Errorf("%s has no GitHub remote after setup", dir)
	}
	return Anchor{Dir: dir, Remote: remote, Created: created}, nil
}

// TeleportSteps is what the user does next. The last step is theirs because Claude
// Code only creates a cloud session from an interactive terminal.
func TeleportSteps(dir string) string {
	return fmt.Sprintf("To try moving one to claude.ai (needs your claude.ai login in Claude Code):\n"+
		"  cd %q && claude --resume\n"+
		"  pick the conversation, wait for it to load, then type /teleport", dir)
}

func orString(out string, err error) string {
	if out != "" {
		return out
	}
	return err.Error()
}
