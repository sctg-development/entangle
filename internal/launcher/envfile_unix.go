//go:build !windows

package launcher

import (
	"os"
	"syscall"
)

// releaseReader unblocks a goroutine stuck opening the pipe at path, by opening
// the writing end and closing it at once: the reader then sees end of file.
//
// The open is non-blocking, so it fails harmlessly when nobody is waiting.
// Anything that is not a pipe is left untouched.
func releaseReader(path string) {
	fi, err := os.Stat(path)
	if err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		return
	}
	if f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
		f.Close()
	}
}
