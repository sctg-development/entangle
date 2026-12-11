package launcher

import (
	"fmt"
	"strings"
)

// Where to get each tool. Kept in one place so every surface (command line,
// cockpit, web page, Dock/Start-menu launchers) prints the same, current links.
const (
	urlClaudeCodeSetup = "https://code.claude.com/docs/en/setup"
	urlClaudeCodeVSC   = "https://code.claude.com/docs/en/vs-code"
	urlDesktop         = "https://claude.com/download"
	urlVSCode          = "https://code.visualstudio.com/download"
)

// NotInstalledError says a launch target is missing and carries the steps to
// install it. Its message is what the user reads, so it is complete on its own.
type NotInstalledError struct {
	Target Target
}

func (e *NotInstalledError) Error() string { return InstallHelp(e.Target) }

// Label is the human name of a target.
func Label(t Target) string {
	for _, e := range Entries {
		if e.Target == t {
			return e.Label
		}
	}
	return string(t)
}

// Installed returns nil when t can be launched on this machine, or a
// *NotInstalledError (or another error) when it cannot.
func Installed(t Target) error {
	_, err := Plan(t, Account{Nick: DefaultAccount}, nil)
	return err
}

// InstallHint is the one-line version of InstallHelp, for listings.
func InstallHint(t Target) string {
	switch t {
	case CLI:
		return "install: " + urlClaudeCodeSetup
	case Code:
		return "install: " + urlVSCode
	case Desktop:
		return "install: " + urlDesktop
	}
	return ""
}

// InstallHelp explains how to install a missing target on the current OS.
func InstallHelp(t Target) string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	switch t {
	case CLI:
		line("Claude Code (the `claude` command) is not installed or not on your PATH.")
		line("")
		line("Install it:")
		switch goos {
		case "windows":
			line("  PowerShell:  irm https://claude.ai/install.ps1 | iex")
			line("  WinGet:      winget install Anthropic.ClaudeCode")
		case "darwin":
			line("  Terminal:    curl -fsSL https://claude.ai/install.sh | bash")
			line("  Homebrew:    brew install --cask claude-code")
		default:
			line("  Terminal:    curl -fsSL https://claude.ai/install.sh | bash")
		}
		line("  Docs:        %s", urlClaudeCodeSetup)
		line("Then open a new terminal so that `claude` is found.")
	case Code:
		line("VS Code is not installed, or its `code` command is not on your PATH.")
		line("")
		line("Install it:")
		switch goos {
		case "windows":
			line("  WinGet:      winget install Microsoft.VisualStudioCode")
		case "darwin":
			line("  Homebrew:    brew install --cask visual-studio-code")
		}
		line("  Download:    %s", urlVSCode)
		line("Already installed? In VS Code, open the Command Palette and run")
		line("  Shell Command: Install 'code' command in PATH")
		line("Then add the Claude Code extension:")
		line("  code --install-extension anthropic.claude-code")
		line("  Docs:        %s", urlClaudeCodeVSC)
	case Desktop:
		line("The Claude desktop app is not installed.")
		line("")
		switch goos {
		case "darwin", "windows":
			line("Download it: %s", urlDesktop)
		default:
			line("There is no official Claude desktop app for Linux.")
			line("If you have a build, set ENTANGLE_CLAUDE_DESKTOP to its executable.")
			line("Downloads for other systems: %s", urlDesktop)
		}
		line("Already installed in a custom place? Set ENTANGLE_CLAUDE_DESKTOP to its executable.")
	default:
		line("Unknown launch target %q.", t)
	}
	return strings.TrimRight(b.String(), "\n")
}
