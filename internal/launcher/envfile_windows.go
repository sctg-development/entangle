//go:build windows

package launcher

// releaseReader does nothing on Windows: there are no file-system FIFOs there,
// and 1Password does not mount .env files on this system, so a read of a
// regular file cannot block waiting for a writer.
func releaseReader(string) {}
