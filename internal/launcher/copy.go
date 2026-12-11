package launcher

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
)

// CopySession copies one Claude Code session (its transcript and its sidecar
// directory of subagent logs) into another account's config directory, under the
// same project folder, so `claude --resume` finds it there. The original is left
// alone, and a session that already exists in the destination is never replaced.
// It returns the path of the copied transcript.
//
// Both accounts live on this machine, so no path needs rewriting. The login is
// not touched: each account keeps its own credentials.
func CopySession(src claudedir.Session, dstConfigDir string) (string, error) {
	if src.File == "" || src.Folder == "" || src.ID == "" {
		return "", errors.New("incomplete session")
	}
	if filepath.Base(src.Folder) != src.Folder || filepath.Base(src.ID) != src.ID {
		return "", fmt.Errorf("refusing unsafe session location %q/%q", src.Folder, src.ID)
	}
	dstProject := filepath.Join(dstConfigDir, "projects", src.Folder)
	dstFile := filepath.Join(dstProject, src.ID+".jsonl")
	if filepath.Clean(dstFile) == filepath.Clean(src.File) {
		return "", errors.New("source and destination are the same account")
	}
	if _, err := os.Stat(dstFile); err == nil {
		return "", fmt.Errorf("that session already exists in the destination account (%s)", dstFile)
	}
	if err := os.MkdirAll(dstProject, 0o700); err != nil {
		return "", err
	}
	if err := copyFile(src.File, dstFile); err != nil {
		return "", err
	}
	if src.SidecarDir != "" {
		if err := copyTree(src.SidecarDir, filepath.Join(dstProject, src.ID)); err != nil {
			return dstFile, fmt.Errorf("transcript copied, but not its subagent logs: %w", err)
		}
	}
	return dstFile, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(to)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(to)
		return err
	}
	// Keep the original date so the copy sorts where the original does.
	return os.Chtimes(to, fi.ModTime(), fi.ModTime())
}

// copyTree copies regular files only; links are skipped rather than followed.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, 0o700)
		case d.Type().IsRegular():
			if _, err := os.Stat(dst); err == nil {
				return nil
			}
			return copyFile(p, dst)
		}
		return nil
	})
}
