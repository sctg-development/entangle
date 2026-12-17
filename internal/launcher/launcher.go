// Package launcher starts Claude (CLI, VS Code, desktop app) against one of
// several named accounts, each with its own configuration directory so logins
// and sessions never mix.
//
// Layout, under Root():
//
//	<nick>/config   CLAUDE_CONFIG_DIR: credentials, settings, projects/ (sessions)
//	<nick>/vscode   VS Code --user-data-dir (a separate VS Code instance)
//	<nick>/desktop  Claude desktop --user-data-dir (a separate Electron profile)
//
// The reserved account "default" is the normal ~/.claude and is launched with
// no override at all.
package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
)

// DefaultAccount is the account backed by the stock ~/.claude directory.
const DefaultAccount = "default"

var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// ValidName reports whether nick is usable as an account name. The name becomes
// a directory, so it is kept to a conservative set that cannot escape Root().
func ValidName(nick string) error {
	if !nameRE.MatchString(nick) || strings.Contains(nick, "..") {
		return fmt.Errorf("invalid account name %q (letters, digits, '.', '_' and '-'; must start with a letter or digit)", nick)
	}
	return nil
}

// Root is the directory holding every named account. ENTANGLE_ACCOUNTS_DIR
// overrides it.
func Root() (string, error) {
	if v := os.Getenv("ENTANGLE_ACCOUNTS_DIR"); v != "" {
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".entangle", "claude-accounts"), nil
}

// Account describes one account and where its data lives.
type Account struct {
	Nick       string
	ConfigDir  string // CLAUDE_CONFIG_DIR
	VSCodeDir  string // "" for the default account
	DesktopDir string // "" for the default account
	Exists     bool
}

// Lookup resolves nick to its directories without touching the disk.
func Lookup(nick string) (Account, error) {
	if nick == DefaultAccount {
		p, err := defaultPaths()
		if err != nil {
			return Account{}, err
		}
		return Account{Nick: nick, ConfigDir: p.ConfigDir, Exists: dirExists(p.ConfigDir)}, nil
	}
	if err := ValidName(nick); err != nil {
		return Account{}, err
	}
	// The default account's alias is a second name for ~/.claude. A real
	// directory of that name wins, though CreateEmpty/Rename never let one be made.
	if aliasOwner(nick) && !dirExists(filepath.Join(mustRoot(), nick)) {
		return Lookup(DefaultAccount)
	}
	root, err := Root()
	if err != nil {
		return Account{}, err
	}
	base := filepath.Join(root, nick)
	a := Account{
		Nick:       nick,
		ConfigDir:  filepath.Join(base, "config"),
		VSCodeDir:  filepath.Join(base, "vscode"),
		DesktopDir: filepath.Join(base, "desktop"),
	}
	a.Exists = dirExists(a.ConfigDir)
	return a, nil
}

// envRedirected is true when CLAUDE_CONFIG_DIR points into one of the named
// accounts. That happens whenever entangle is started from a shell that Claude
// (or VS Code) was launched for that account: the variable is inherited, but it
// says "this account", not "the default one". Without this check the default
// account would silently become that account (its sessions listed as "default",
// copying "default" to it failing as copying onto itself).
func envRedirected() bool {
	v := os.Getenv("CLAUDE_CONFIG_DIR")
	root, err := Root()
	if v == "" || err != nil {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(v))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// defaultPaths locates the default account: the regular ~/.claude, or whatever
// CLAUDE_CONFIG_DIR names when that is the user's own choice of "default" (a
// custom directory outside the accounts folder).
func defaultPaths() (claudedir.Paths, error) {
	if !envRedirected() {
		return claudedir.Locate("")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return claudedir.Paths{}, err
	}
	cfg := filepath.Join(home, ".claude")
	return claudedir.Paths{Home: home, ConfigDir: cfg, JSONPath: filepath.Join(home, ".claude.json"), ProjectsDir: filepath.Join(cfg, "projects")}, nil
}

func mustRoot() string { r, _ := Root(); return r }

// Create makes the account's directories. It is a no-op for existing ones.
func Create(a Account) error {
	if a.Nick == DefaultAccount {
		return nil
	}
	for _, d := range []string{a.ConfigDir, a.VSCodeDir, a.DesktopDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// Info is one row of the account listing.
type Info struct {
	Account
	Alias    string // from .entangle.json, "" if none
	Email    string // from the account's own .claude.json, "" if not logged in yet
	Projects int
	Sessions int
}

// List returns the default account (when ~/.claude exists) followed by every
// named account, sorted by name.
func List() ([]Info, error) {
	var out []Info
	if d, err := Lookup(DefaultAccount); err == nil && d.Exists {
		out = append(out, inspect(d))
	}
	root, err := Root()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var named []Info
	for _, e := range entries {
		if !e.IsDir() || ValidName(e.Name()) != nil || e.Name() == DefaultAccount {
			continue
		}
		a, err := Lookup(e.Name())
		if err != nil || !a.Exists {
			continue
		}
		named = append(named, inspect(a))
	}
	sort.Slice(named, func(i, j int) bool { return named[i].Nick < named[j].Nick })
	return append(out, named...), nil
}

func inspect(a Account) Info {
	info := Info{Account: a, Alias: Alias(a.Nick)}
	p, err := claudedir.Locate(a.ConfigDir)
	if a.Nick == DefaultAccount {
		// The default account keeps ~/.claude.json beside ~/.claude, not inside it.
		p, err = defaultPaths()
	}
	if err != nil {
		return info
	}
	if data, err := os.ReadFile(p.JSONPath); err == nil {
		var cj struct {
			OAuth struct {
				Email string `json:"emailAddress"`
			} `json:"oauthAccount"`
		}
		if json.Unmarshal(data, &cj) == nil {
			info.Email = cj.OAuth.Email
		}
	}
	if projects, err := claudedir.Discover(p); err == nil {
		info.Projects = len(projects)
		for _, pr := range projects {
			info.Sessions += pr.Sessions
		}
	}
	return info
}

// Target is what gets launched.
type Target string

const (
	CLI     Target = "claude-cli"
	Code    Target = "claude-code"
	Desktop Target = "claude-desktop"
)

// ParseTarget accepts the canonical names (claude-cli, claude-code,
// claude-desktop).
//
// The short names of the first releases (cli, claude, code, vscode, desktop,
// app) are still accepted, silently and without being advertised: the Dock apps
// and Start-menu shortcuts that `entangle launch --dock` generated back then
// have those names baked in, and they must keep working until the user
// regenerates them.
func ParseTarget(s string) (Target, error) {
	switch strings.ToLower(s) {
	case "claude-cli", "cli", "claude":
		return CLI, nil
	case "claude-code", "code", "vscode":
		return Code, nil
	case "claude-desktop", "desktop", "app":
		return Desktop, nil
	}
	return "", fmt.Errorf("unknown launch target %q (use claude-cli, claude-code or claude-desktop)", s)
}

// Spec is a fully resolved command line, ready to run.
type Spec struct {
	Path string
	Args []string
	Env  []string // KEY=VALUE entries added to the inherited environment
	// Unset lists inherited variables to remove before Env is applied.
	Unset []string
	// Foreground is true when the process owns the terminal (the CLI) and must
	// be waited on; GUI launchers return as soon as the app is up.
	Foreground bool
}

// lookPath and goos are variables so tests can drive every platform branch.
var (
	lookPath = exec.LookPath
	goos     = runtime.GOOS
	getenv   = os.Getenv
	statFile = func(p string) bool { fi, err := os.Stat(p); return err == nil && !fi.IsDir() }
	// pathExists is true for a file or a directory (a macOS .app is a directory).
	pathExists = func(p string) bool { _, err := os.Stat(p); return err == nil }
)

// Plan resolves what to run for target against account a. extra is appended to
// the tool's own arguments (a folder for VS Code, `--resume` for the CLI...).
func Plan(t Target, a Account, extra []string) (Spec, error) {
	env := []string{}
	var unset []string
	if a.Nick != DefaultAccount {
		env = append(env, "CLAUDE_CONFIG_DIR="+a.ConfigDir)
	} else if envRedirected() {
		// Launching "default" from a shell that belongs to another account must
		// not inherit that account's directory.
		unset = []string{"CLAUDE_CONFIG_DIR"}
	}
	spec, err := plan(t, a, extra, env)
	spec.Unset = unset
	return spec, err
}

func plan(t Target, a Account, extra, env []string) (Spec, error) {
	switch t {
	case CLI:
		path, err := lookPath("claude")
		if err != nil {
			return Spec{}, &NotInstalledError{CLI}
		}
		return Spec{Path: path, Args: extra, Env: env, Foreground: true}, nil

	case Code:
		path, err := findVSCode()
		if err != nil {
			return Spec{}, err
		}
		var args []string
		// A second VS Code window with another account must be a separate
		// instance: without its own user-data-dir, `code` just hands the folder
		// to the running one and the new environment is ignored.
		if a.Nick != DefaultAccount {
			args = append(args, "--user-data-dir", a.VSCodeDir)
		}
		return Spec{Path: path, Args: append(args, extra...), Env: env}, nil

	case Desktop:
		return planDesktop(a, extra, env)
	}
	return Spec{}, fmt.Errorf("unknown target %q", t)
}

func findVSCode() (string, error) {
	if p, err := lookPath("code"); err == nil {
		return p, nil
	}
	if goos == "darwin" {
		const p = "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code"
		if statFile(p) {
			return p, nil
		}
	}
	return "", &NotInstalledError{Code}

}

func planDesktop(a Account, extra, env []string) (Spec, error) {
	var userData []string
	if a.Nick != DefaultAccount {
		userData = []string{"--user-data-dir=" + a.DesktopDir}
	}
	// An explicit path always wins; it is also the only way on Linux, where
	// there is no official desktop app.
	if p := getenv("ENTANGLE_CLAUDE_DESKTOP"); p != "" {
		return Spec{Path: p, Args: append(userData, extra...), Env: env}, nil
	}
	switch goos {
	case "darwin":
		if !macAppInstalled("Claude") {
			return Spec{}, &NotInstalledError{Desktop}
		}
		// -n opens a new instance even when Claude is already running; the
		// separate user-data-dir is what keeps the two profiles apart.
		args := []string{"-n", "-a", "Claude"}
		if len(userData)+len(extra) > 0 {
			args = append(args, "--args")
			args = append(args, userData...)
			args = append(args, extra...)
		}
		return Spec{Path: "open", Args: args, Env: env}, nil
	case "windows":
		if la := getenv("LOCALAPPDATA"); la != "" {
			p := filepath.Join(la, "AnthropicClaude", "claude.exe")
			if statFile(p) {
				return Spec{Path: p, Args: append(userData, extra...), Env: env}, nil
			}
		}
	}
	if p, err := lookPath("claude-desktop"); err == nil {
		return Spec{Path: p, Args: append(userData, extra...), Env: env}, nil
	}
	return Spec{}, &NotInstalledError{Desktop}
}

// macAppInstalled looks for <name>.app in the two places macOS installs apps.
func macAppInstalled(name string) bool {
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	for _, d := range dirs {
		if pathExists(filepath.Join(d, name+".app")) {
			return true
		}
	}
	return false
}

// Cmd is the ready-to-start command for a Spec, with its environment applied.
func (s Spec) Cmd() *exec.Cmd {
	cmd := exec.Command(s.Path, s.Args...)
	for _, kv := range os.Environ() {
		drop := false
		for _, k := range s.Unset {
			if strings.HasPrefix(kv, k+"=") {
				drop = true
			}
		}
		if !drop {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, s.Env...)
	return cmd
}

// SeedVSCode copies settings.json and keybindings.json from the regular VS Code
// profile into a new account's user-data-dir, so the second window does not
// open bare. Existing files are never overwritten; missing sources are fine.
func SeedVSCode(a Account) {
	if a.VSCodeDir == "" {
		return
	}
	src := vscodeUserDir()
	if src == "" {
		return
	}
	dst := filepath.Join(a.VSCodeDir, "User")
	for _, name := range []string{"settings.json", "keybindings.json"} {
		to := filepath.Join(dst, name)
		if _, err := os.Stat(to); err == nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			continue
		}
		if os.MkdirAll(dst, 0o700) == nil {
			_ = os.WriteFile(to, data, 0o600)
		}
	}
}

func vscodeUserDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Code", "User")
	case "windows":
		if ad := getenv("APPDATA"); ad != "" {
			return filepath.Join(ad, "Code", "User")
		}
		return ""
	}
	return filepath.Join(home, ".config", "Code", "User")
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
