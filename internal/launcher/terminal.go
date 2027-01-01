package launcher

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CLICommand is the command line that starts the Claude CLI for an account, for
// showing to a person who has to run it themselves.
func CLICommand(nick string) string {
	return fmt.Sprintf("entangle launch claude-cli --account %s", nick)
}

// OpenInTerminal runs entangle with args in a new terminal window, for callers
// (the web page) that have no terminal of their own. It returns once the window
// is opened; when no terminal can be found the error says what to run instead.
func OpenInTerminal(args []string) error {
	bin, err := EntangleBinary()
	if err != nil {
		return err
	}
	switch goos {
	case "darwin":
		// A .command file opens in the user's own terminal app.
		f, err := os.CreateTemp("", "entangle-*.command")
		if err != nil {
			return err
		}
		body := "#!/bin/zsh -l\nexec " + shQuote(bin)
		for _, a := range args {
			body += " " + shQuote(a)
		}
		_, werr := f.WriteString(body + "\n")
		f.Close()
		if werr != nil {
			return werr
		}
		if err := os.Chmod(f.Name(), 0o700); err != nil {
			return err
		}
		return exec.Command("open", f.Name()).Run()
	case "windows":
		// cmd re-reads its command line, so these would be run as shell syntax.
		for _, a := range args {
			if strings.ContainsAny(a, `&|<>^%"`) {
				return fmt.Errorf("cannot pass %q to a Windows terminal; run the launch from a terminal instead", a)
			}
		}
		all := append([]string{"/c", "start", "entangle", bin}, args...)
		return exec.Command("cmd", all...).Start()
	}
	for _, t := range [][]string{
		{"x-terminal-emulator", "-e"}, {"gnome-terminal", "--"}, {"konsole", "-e"},
		{"xfce4-terminal", "-x"}, {"xterm", "-e"},
	} {
		if p, err := lookPath(t[0]); err == nil {
			return exec.Command(p, append(append(t[1:], bin), args...)...).Start()
		}
	}
	return errors.New("no terminal emulator found; run this in a terminal instead:\n  " + filepath.Base(bin) + " " + strings.Join(args, " "))
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// ShowError reports a failure to a person who has no console to read it in. On
// Windows that is a message box; elsewhere (macOS has its own alert in the Dock
// app) it goes to standard error.
func ShowError(title, msg string) {
	if goos != "windows" {
		fmt.Fprintln(os.Stderr, msg)
		return
	}
	script := "Add-Type -AssemblyName PresentationFramework;" +
		"[void][System.Windows.MessageBox]::Show(" + psQuote(msg) + "," + psQuote(title) + ")"
	_ = exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script).Run()
}
