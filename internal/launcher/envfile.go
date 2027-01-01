package launcher

// Loading a dotenv file into the environment of a launched Claude.
//
// The file may be an ordinary file or a named pipe (FIFO): 1Password mounts its
// Environments that way on macOS and Linux, so the secrets never reach the
// disk. A pipe changes three things compared with a file:
//
//   - its size is reported as zero, so it has to be read until end of file;
//   - opening it blocks until 1Password answers, which may involve the user
//     approving a prompt, so the read is bounded by a timeout;
//   - it is not designed for several readers, so it is read exactly once per
//     launch and never "probed" beforehand.
//
// Loading is always asked for explicitly. A .env found in a cloned repository
// could otherwise point ANTHROPIC_BASE_URL at a server that collects the
// account's token.
//
// Nothing here may put the file's content in an error message or a log: it is
// expected to hold secrets.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// DefaultEnvFile is loaded when environment loading is asked for without a path.
const DefaultEnvFile = ".env"

// envFileLimit caps what is read. Real .env files are a few kilobytes; the cap
// protects against a path that points at something endless.
const envFileLimit = 1 << 20

// envReadTimeout leaves time to unlock 1Password and approve its prompt. It is
// a variable so tests do not have to wait that long.
var envReadTimeout = 60 * time.Second

// EnvFile is the content of a loaded dotenv file.
type EnvFile struct {
	Path string   // absolute path it was read from
	Vars []string // KEY=VALUE entries, sorted by name
}

// ResolveEnvPath turns what a person typed into an absolute path.
//
// An empty path means DefaultEnvFile. A leading "~/" is expanded, because text
// typed in the cockpit or the web page never goes through a shell. A relative
// path is taken from base (the project directory); an empty base means the
// current directory.
func ResolveEnvPath(path, base string) (string, error) {
	if path == "" {
		path = DefaultEnvFile
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, rest)
	}
	// Only relative paths depend on base.
	if !filepath.IsAbs(path) && base != "" {
		path = filepath.Join(base, path)
	}
	return filepath.Abs(path)
}

// CheckEnvFile reports whether path looks loadable, without opening it. Use it
// when another process will do the actual read: opening a 1Password pipe here
// would consume the content and prompt the user twice.
func CheckEnvFile(path string) error {
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("env file not found: %s", path)
	case err != nil:
		return err
	case !fi.Mode().IsRegular() && fi.Mode()&fs.ModeNamedPipe == 0:
		// Directories and devices are refused: /dev/zero never ends.
		return fmt.Errorf("env file is neither a file nor a named pipe: %s", path)
	}
	return nil
}

// LoadEnvFile reads and parses the dotenv file at path, which may be a named
// pipe. It blocks until the content arrives or the timeout expires.
//
// A CLAUDE_CONFIG_DIR entry is ignored: the account chosen at launch decides
// the configuration directory, not the project's file. A missing file is an
// error, because starting Claude silently without the expected secrets would
// only fail later and less clearly.
func LoadEnvFile(path string) (EnvFile, error) {
	if err := CheckEnvFile(path); err != nil {
		return EnvFile{}, err
	}
	data, err := readWithTimeout(path)
	if err != nil {
		return EnvFile{}, err
	}
	values, err := godotenv.UnmarshalBytes(data)
	if err != nil {
		// The parser's own message quotes the file, secrets included, so it is
		// deliberately dropped.
		return EnvFile{}, fmt.Errorf("env file %s is not valid dotenv syntax (KEY=VALUE lines)", path)
	}
	env := EnvFile{Path: path}
	for k, v := range values {
		// Windows compares variable names without regard to case.
		if strings.EqualFold(k, "CLAUDE_CONFIG_DIR") {
			continue
		}
		env.Vars = append(env.Vars, k+"="+v)
	}
	// Map order is random; sorting keeps the result predictable.
	sort.Strings(env.Vars)
	return env, nil
}

// readWithTimeout reads the whole of path, giving up after envReadTimeout.
//
// Opening a pipe that nobody writes to blocks forever, and Go cannot cancel it,
// so the read runs in its own goroutine.
func readWithTimeout(path string) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	// Buffered, so a late reader can still finish and exit.
	done := make(chan result, 1)
	go func() {
		f, err := os.Open(path)
		if err != nil {
			done <- result{err: err}
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, envFileLimit+1))
		done <- result{data, err}
	}()
	select {
	case r := <-done:
		if r.err == nil && len(r.data) > envFileLimit {
			return nil, fmt.Errorf("env file %s is larger than %d bytes", path, envFileLimit)
		}
		return r.data, r.err
	case <-time.After(envReadTimeout):
		// The cockpit and web server live on: an abandoned reader left waiting
		// would swallow the content meant for the next attempt.
		releaseReader(path)
		return nil, fmt.Errorf("timed out reading %s (is 1Password unlocked, and was the request approved?)", path)
	}
}

// AddEnv adds loaded variables to the command. They override inherited ones,
// while the launcher's own settings (the account directory) keep priority
// because exec keeps the last value of a duplicated name.
func (s *Spec) AddEnv(e EnvFile) {
	s.Env = append(append([]string{}, e.Vars...), s.Env...)
}

// EnvCaveat warns when a target may not see the loaded variables, or returns "".
// VS Code and the desktop app hand a new request to an instance that is already
// running, which keeps the environment it started with.
func EnvCaveat(t Target) string {
	if t == CLI {
		return ""
	}
	return "If " + Label(t) + " was already running for this account, quit it first: it keeps its old environment."
}
