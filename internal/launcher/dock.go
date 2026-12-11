package launcher

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Entry is one thing the dock/Start-menu integration can launch.
type Entry struct {
	Label  string // "Claude Desktop", "Claude CLI", "VS Code"
	Target Target
}

// Entries are the launch choices offered for every account, in menu order.
var Entries = []Entry{
	{"Claude Desktop", Desktop},
	{"Claude CLI", CLI},
	{"VS Code", Code},
}

// EntangleBinary returns a stable absolute path to this executable. A PATH
// symlink (Homebrew's, for instance) is preferred over its resolved target so
// the generated launchers survive an upgrade.
func EntangleBinary() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	selfReal, _ := filepath.EvalSymlinks(self)
	if p, err := exec.LookPath("entangle"); err == nil {
		if abs, err := filepath.Abs(p); err == nil {
			if real, _ := filepath.EvalSymlinks(abs); real != "" && real == selfReal {
				return abs, nil
			}
		}
	}
	return self, nil
}

// DockDir is where the generated launchers are written.
func DockDir() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Applications", "Entangle Claude"), nil
	case "windows":
		ad := os.Getenv("APPDATA")
		if ad == "" {
			return "", errors.New("APPDATA is not set")
		}
		return filepath.Join(ad, "Microsoft", "Windows", "Start Menu", "Programs", "Entangle Claude"), nil
	}
	return "", errors.New("dock/Start-menu launchers are only available on macOS and Windows")
}

// InstallDock writes launchers for the given accounts and returns the paths
// created: one .app per account on macOS, one .lnk per account and target on
// Windows.
func InstallDock(accounts []string) ([]string, error) {
	bin, err := EntangleBinary()
	if err != nil {
		return nil, err
	}
	dir, err := DockDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if runtime.GOOS == "darwin" {
		return installMacApps(dir, bin, accounts)
	}
	return installWindowsShortcuts(dir, bin, accounts)
}

// RemoveDock deletes the launchers of the given accounts (all when empty).
func RemoveDock(accounts []string) ([]string, error) {
	dir, err := DockDir()
	if err != nil {
		return nil, err
	}
	entries, _ := os.ReadDir(dir)
	var removed []string
	for _, e := range entries {
		match := len(accounts) == 0
		for _, a := range accounts {
			if dockOwner(e.Name()) == a {
				match = true
			}
		}
		if match && dockOwner(e.Name()) != "" {
			p := filepath.Join(dir, e.Name())
			if err := os.RemoveAll(p); err != nil {
				return removed, err
			}
			removed = append(removed, p)
		}
	}
	return removed, nil
}

// dockOwner extracts the account from a launcher name ("Claude work.app",
// "work - Claude CLI.lnk"), or "" for anything entangle did not generate.
func dockOwner(name string) string {
	switch {
	case strings.HasPrefix(name, "Claude ") && strings.HasSuffix(name, ".app"):
		return strings.TrimSuffix(strings.TrimPrefix(name, "Claude "), ".app")
	case strings.HasSuffix(name, ".lnk"):
		for _, e := range Entries {
			if suf := " - " + e.Label + ".lnk"; strings.HasSuffix(name, suf) {
				return strings.TrimSuffix(name, suf)
			}
		}
	}
	return ""
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func installWindowsShortcuts(dir, bin string, accounts []string) ([]string, error) {
	var created []string
	var ps strings.Builder
	ps.WriteString("$ErrorActionPreference='Stop';$w=New-Object -ComObject WScript.Shell;")
	add := func(file, args string, style int) {
		p := filepath.Join(dir, file)
		created = append(created, p)
		fmt.Fprintf(&ps, "$s=$w.CreateShortcut(%s);$s.TargetPath=%s;$s.Arguments=%s;$s.IconLocation=%s;$s.WindowStyle=%d;$s.Save();",
			psQuote(p), psQuote(bin), psQuote(args), psQuote(bin+",0"), style)
	}
	add("Entangle Claude (choose).lnk", "--launch-claude --menu --alert", 1)
	for _, a := range accounts {
		for _, e := range Entries {
			style := 7 // minimized: GUI targets should not leave a console in the way
			if e.Target == CLI {
				style = 1
			}
			add(a+" - "+e.Label+".lnk", fmt.Sprintf("--claude-launch %s --account %s --yes --alert", e.Target, a), style)
		}
	}
	out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps.String()).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("creating shortcuts: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return created, nil
}
