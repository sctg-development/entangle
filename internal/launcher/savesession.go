package launcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
)

// PrivateSessionDir is the folder, created inside the project Claude ran in,
// where a session is kept when the user accepts the "save this session?" offer
// shown after a launched Claude exits.
//
// Transcripts are copied as they are (not scrubbed): the folder is meant to stay
// on the user's machine. It therefore carries its own ignore-everything
// .gitignore, so that a careless `git add .` cannot publish what was pasted in
// the conversation.
const PrivateSessionDir = ".private.session"

// SessionsSince returns the sessions of account a that Claude touched at or
// after since, for the project in projectDir, newest first.
//
// This is how the launcher learns "which session was that?" without asking
// Claude: it remembers when it started the tool and what the working directory
// was, then looks at what changed. A session that merely resumed an old
// conversation counts too, because resuming appends to the transcript and so
// moves its modification time.
//
// Sessions whose project path is unknown are skipped rather than guessed, as
// offering to save another project's conversation would be worse than offering
// nothing.
func SessionsSince(a Account, projectDir string, since time.Time) ([]claudedir.Session, error) {
	paths, err := sessionPaths(a)
	if err != nil {
		return nil, err
	}
	all, err := claudedir.ListSessions(paths)
	if err != nil {
		return nil, err
	}
	want := cleanPath(projectDir)
	var out []claudedir.Session
	for _, s := range all {
		// ModTime has the file system's granularity (one second on some of
		// them), so compare against since truncated to the same precision.
		if s.ModTime.Before(since.Truncate(time.Second)) {
			continue
		}
		if s.ProjectPath == "" || cleanPath(s.ProjectPath) != want {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

// sessionPaths locates the Claude directory of an account. The default account
// keeps ~/.claude.json beside ~/.claude, which is what defaultPaths knows.
func sessionPaths(a Account) (claudedir.Paths, error) {
	if a.Nick == DefaultAccount {
		return defaultPaths()
	}
	return claudedir.Locate(a.ConfigDir)
}

// cleanPath normalises a path for comparison. On Windows and macOS the file
// system is case-insensitive by default, so case is folded there to keep
// "C:\Work\App" and "c:\work\app" equal.
func cleanPath(p string) string {
	p = filepath.Clean(p)
	if goos == "windows" || goos == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}

// SaveSession copies a session's transcript, and its sub-agent logs when it has
// any, into <projectDir>/.private.session/. It returns the path of the copied
// transcript.
//
// An existing copy of the same session is replaced: the user may save the same
// conversation again after resuming it, and wants the latest state. Nothing
// outside the folder is ever modified, except that the folder is created.
func SaveSession(s claudedir.Session, projectDir string) (string, error) {
	if s.File == "" || s.ID == "" {
		return "", errors.New("incomplete session")
	}
	// The id becomes a file name; refuse anything that could escape the folder.
	if filepath.Base(s.ID) != s.ID || s.ID == "." || s.ID == ".." {
		return "", fmt.Errorf("refusing unsafe session id %q", s.ID)
	}
	if fi, err := os.Stat(projectDir); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("project folder %q is not available", projectDir)
	}
	dir := filepath.Join(projectDir, PrivateSessionDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Written once, never overwritten, so a user who edits it keeps their edit.
	ignore := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(ignore); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(ignore, []byte("# Saved Claude sessions may contain secrets: never commit them.\n*\n"), 0o600); err != nil {
			return "", err
		}
	}

	dst := filepath.Join(dir, s.ID+".jsonl")
	// copyFile refuses to overwrite (O_EXCL), so drop the previous copy first.
	if err := os.Remove(dst); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := copyFile(s.File, dst); err != nil {
		return "", err
	}
	if s.SidecarDir != "" {
		side := filepath.Join(dir, s.ID)
		if err := os.RemoveAll(side); err != nil {
			return dst, err
		}
		if err := copyTree(s.SidecarDir, side); err != nil {
			return dst, fmt.Errorf("transcript saved, but not its subagent logs: %w", err)
		}
	}
	return dst, nil
}

// DescribeSession is a one-line, human description of a session for the "save
// it?" prompt: its short id, size in messages and first prompt.
func DescribeSession(s claudedir.Session) string {
	title := s.Title
	if title == "" {
		title = "(untitled)"
	}
	return fmt.Sprintf("%s  %d message(s)  %s", s.ShortID(), s.Messages, title)
}
