package launcher

// Opening a session with another account.
//
// Claude only resumes a conversation it finds under its own config directory, so
// the transcript has to appear there. Copying it would cost as much disk as the
// session itself (hundreds of megabytes for a long one) and would fork the
// conversation. A hard link costs nothing: both accounts name the same file, so
// whichever one continues it, the other sees the new messages.
//
// The price of one shared file is that two Claude processes must never append to
// it at once, hence LiveSession.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
)

// linkFile is a variable so tests can simulate a file system without hard links.
var linkFile = os.Link

// LiveSession reports whether a running Claude process, in any account, has the
// conversation id open, and if so which account and process.
//
// Claude keeps one <config dir>/sessions/<pid>.json per running instance. Files
// left behind by a crash are ignored because their process is gone. A reused
// process id can give a false positive, which errs on the safe side.
func LiveSession(id string) (nick string, pid int, live bool) {
	// Without the account list there is nothing to scan. Opening then goes ahead:
	// failing here would block every `o` for an unrelated error.
	infos, err := List()
	if err != nil {
		return "", 0, false
	}
	for _, info := range infos {
		files, _ := filepath.Glob(filepath.Join(info.ConfigDir, "sessions", "*.json"))
		for _, f := range files {
			var reg struct {
				PID       int    `json:"pid"`
				SessionID string `json:"sessionId"`
			}
			// A file being rewritten by Claude at this instant may not parse; skip it
			// rather than report a session as busy on no evidence.
			data, err := os.ReadFile(f)
			if err != nil || json.Unmarshal(data, &reg) != nil {
				continue
			}
			if reg.SessionID == id && processAlive(reg.PID) {
				return info.Nick, reg.PID, true
			}
		}
	}
	return "", 0, false
}

// processAlive reports whether pid names a running process.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// Windows only finds processes that exist, and cannot be sent signal 0.
	if runtime.GOOS == "windows" {
		_ = p.Release()
		return true
	}
	err = p.Signal(syscall.Signal(0))
	// "Not permitted" still means there is somebody there.
	return err == nil || errors.Is(err, os.ErrPermission)
}

// ShareSession makes the session src resumable from the account whose config
// directory is dstConfigDir. It is safe to call again, and for the account the
// session already belongs to.
//
// shared is true when both accounts now use the very same transcript file. It is
// false when the destination holds its own file: either hard links are not
// possible (accounts on different volumes) and a copy was made, or the
// destination already had a newer continuation, which is kept.
//
// An existing transcript is only replaced when it is a strict beginning of src
// (or identical to it), so no message can be lost. Two copies that have diverged
// are an error.
//
// The sub-agent logs and the /rewind checkpoints are linked file by file in both
// directions, which also brings back to src whatever the other account added
// the previous time.
func ShareSession(src claudedir.Session, dstConfigDir string) (shared bool, err error) {
	if src.File == "" || src.Folder == "" || src.ID == "" {
		return false, errors.New("incomplete session")
	}
	if filepath.Base(src.Folder) != src.Folder || filepath.Base(src.ID) != src.ID {
		return false, fmt.Errorf("refusing unsafe session location %q/%q", src.Folder, src.ID)
	}
	// Claude names the project folder after the working directory, so the same
	// folder name under the other account is where its --resume will look.
	dstProject := filepath.Join(dstConfigDir, "projects", src.Folder)
	dstFile := filepath.Join(dstProject, src.ID+".jsonl")
	if err := os.MkdirAll(dstProject, 0o700); err != nil {
		return false, err
	}
	if shared, err = shareTranscript(src.File, dstFile); err != nil {
		return false, err
	}

	// src.File is <config>/projects/<folder>/<id>.jsonl.
	srcConfig := filepath.Dir(filepath.Dir(filepath.Dir(src.File)))
	// Both live outside the transcript: sub-agent logs next to it, checkpoints in
	// a directory of their own. Either may be absent.
	for _, rel := range []string{
		filepath.Join("projects", src.Folder, src.ID),
		filepath.Join("file-history", src.ID),
	} {
		from, to := filepath.Join(srcConfig, rel), filepath.Join(dstConfigDir, rel)
		if err := linkTree(from, to); err != nil {
			return shared, err
		}
		if err := linkTree(to, from); err != nil {
			return shared, err
		}
	}
	memory := filepath.Join("projects", src.Folder, "memory")
	return shared, shareMemory(filepath.Join(srcConfig, memory), filepath.Join(dstConfigDir, memory))
}

// shareMemory gives the account at dst the project memory found at src, without
// which the resumed conversation would lose what Claude learnt about the project.
//
// When dst has none it becomes a symbolic link to src, not a set of hard links:
// Claude rewrites and adds memory files, and only a shared directory keeps both
// accounts seeing the result. When dst already has its own directory, nothing is
// overwritten and each side only receives the files it lacks. A missing src is
// not an error.
func shareMemory(src, dst string) error {
	if !dirExists(src) {
		return nil
	}
	di, err := os.Stat(dst)
	if errors.Is(err, os.ErrNotExist) {
		// A link left dangling by a renamed or deleted account is in the way.
		if li, lerr := os.Lstat(dst); lerr == nil && li.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(dst); err != nil {
				return err
			}
		}
		// Point at the real directory, never at another link.
		target, err := filepath.EvalSymlinks(src)
		if err != nil {
			return err
		}
		if os.Symlink(target, dst) == nil {
			return nil
		}
		// Windows may forbid symbolic links: fall back to the files.
		return linkTree(src, dst)
	}
	if err != nil {
		return err
	}
	if si, err := os.Stat(src); err != nil || os.SameFile(si, di) {
		return err
	}
	if err := linkTree(src, dst); err != nil {
		return err
	}
	return linkTree(dst, src)
}

// shareTranscript puts the transcript src at dst, by hard link when possible.
// See ShareSession for the meaning of the result and the replacement rule.
func shareTranscript(src, dst string) (bool, error) {
	// Order matters: the two cheap cases (nothing there yet, already linked)
	// return before any content is read.
	si, err := os.Stat(src)
	if err != nil {
		return false, err
	}
	di, err := os.Stat(dst)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if linkFile(src, dst) == nil {
			return true, nil
		}
		return false, copyFile(src, dst)
	case err != nil:
		return false, err
	case os.SameFile(si, di):
		return true, nil
	}

	// Two distinct files, typically left by an earlier copy (`m`). Transcripts
	// only grow, so a stale copy is exactly a beginning of the newer one.
	short, long := dst, src
	if di.Size() > si.Size() {
		short, long = src, dst
	}
	prefix, err := isPrefix(short, long)
	if err != nil {
		return false, err
	}
	if !prefix {
		return false, fmt.Errorf("that account has its own, different version of this session (%s); open it from that account's row", dst)
	}
	if di.Size() > si.Size() {
		return false, nil // the destination went further: keep it
	}
	// Build the replacement aside, then swap, so a failure leaves dst intact.
	tmp := dst + ".entangle-tmp"
	_ = os.Remove(tmp) // left over from an interrupted run
	shared := linkFile(src, tmp) == nil
	if !shared {
		if err := copyFile(src, tmp); err != nil {
			return false, err
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return false, err
	}
	return shared, nil
}

// isPrefix reports whether the file long starts with the whole content of the
// file short. It reads in blocks because transcripts can be very large.
func isPrefix(short, long string) (bool, error) {
	a, err := os.Open(short)
	if err != nil {
		return false, err
	}
	defer a.Close()
	b, err := os.Open(long)
	if err != nil {
		return false, err
	}
	defer b.Close()
	ba, bb := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		n, err := io.ReadFull(a, ba)
		if n > 0 {
			if _, err := io.ReadFull(b, bb[:n]); err != nil {
				return false, nil // long ended first
			}
			if !bytes.Equal(ba[:n], bb[:n]) {
				return false, nil
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
}

// linkTree hard links into to every regular file of from that to does not have
// yet, copying where links are impossible. A missing from is not an error.
// Symbolic links are skipped rather than followed.
func linkTree(from, to string) error {
	if !dirExists(from) {
		return nil
	}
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
			if linkFile(p, dst) == nil {
				return nil
			}
			return copyFile(p, dst)
		}
		return nil
	})
}
