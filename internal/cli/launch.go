package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/gowtham-sai-yadav/entangle/internal/exporter"
	"github.com/gowtham-sai-yadav/entangle/internal/handoff"
	"github.com/gowtham-sai-yadav/entangle/internal/launcher"
	"github.com/gowtham-sai-yadav/entangle/internal/transfer"
)

// isLauncherArg reports whether an argument selects the multi-account launcher.
// Only the two canonical spellings are accepted, on purpose: no misspelled aliases.
func isLauncherArg(a string) bool {
	if !strings.HasPrefix(a, "-") {
		return false
	}
	a = strings.TrimLeft(a, "-")
	if i := strings.IndexByte(a, '='); i >= 0 {
		a = a[:i]
	}
	switch a {
	case "claude-launch", "launch-claude":
		return true
	}
	return false
}

// runLauncher handles:
//
//	entangle --claude-launch <cli|claude|code|vscode|desktop|app> --account NICK [-- tool args]
//	entangle --launch-claude                       list accounts
//	entangle --launch-claude --account NICK --send    send a backup to another computer
//	entangle --launch-claude --account NICK --export  write a backup tarball
//	entangle --launch-claude --account NICK --rename NEWNICK
//	entangle --launch-claude --account NICK --delete [--confirm NICK]
func runLauncher(args []string) error {
	// --alert is for the Start-menu shortcuts, which have no console to read an
	// error in: it shows a failure in a dialog. Stripped here so it is never
	// mistaken for an argument of the launched tool.
	alert := false
	rest := args[:0:0]
	for _, a := range args {
		if a == "--alert" {
			alert = true
			continue
		}
		rest = append(rest, a)
	}
	err := runLauncherArgs(rest)
	if err != nil && alert {
		launcher.ShowError("Entangle - Claude launcher", err.Error())
	}
	return err
}

func runLauncherArgs(args []string) error {
	// Everything after a bare "--" belongs to the launched tool, untouched.
	var passthrough []string
	for i, a := range args {
		if a == "--" {
			passthrough = args[i+1:]
			args = args[:i]
			break
		}
	}

	fs := flag.NewFlagSet("launch", flag.ContinueOnError)
	// --claude-launch and --launch-claude are the same flag. It takes an optional
	// target ("--claude-launch code" or "--claude-launch=code"); as a bool-style
	// flag it never swallows the next word, which is resolved below.
	var lf launchFlag
	fs.Var(&lf, "claude-launch", "what to launch: cli|claude, code|vscode, desktop|app (omit to manage accounts)")
	fs.Var(&lf, "launch-claude", "same as --claude-launch")
	account := fs.String("account", "", "account nickname (its own config directory)")
	send := fs.Bool("send", false, "send a backup of the account and its sessions to another computer")
	export := fs.Bool("export", false, "export a backup of the account and its sessions to a tarball")
	out := fs.String("out", "", "tarball path for --export")
	dock := fs.Bool("dock", false, "create Dock apps (macOS) / Start-menu shortcuts (Windows) that launch an account's Desktop, CLI or VS Code")
	remove := fs.Bool("remove", false, "with --dock: delete those launchers instead")
	pin := fs.Bool("pin", false, "with --dock on macOS: also add the apps to the Dock")
	menu := fs.Bool("menu", false, "pick an account and what to launch from a terminal menu")
	yes := fs.Bool("yes", false, "skip confirmation prompts (never the one for --delete)")
	rename := fs.String("rename", "", "rename --account to this new nickname")
	del := fs.Bool("delete", false, "permanently delete --account (login, sessions and profiles); asks you to type its name")
	confirmDel := fs.String("confirm", "", "with --delete: the account's name, to confirm without a prompt (for scripts)")
	appID := fs.String("app-id", envOr("ENTANGLE_APP_ID", ""), "wormhole AppID")
	rendezvous := fs.String("rendezvous", envOr("ENTANGLE_RENDEZVOUS", ""), "rendezvous server URL")
	relay := fs.String("relay", envOr("ENTANGLE_RELAY", ""), "transit relay host:port")
	words := fs.Int("code-words", 2, "number of words in the transfer code")
	wordlistFlag := fs.String("wordlist", envOr("ENTANGLE_WORDLIST", ""), "wordlist to use: en, fr, de, es, it, pt, or a file")
	timeout := fs.Duration("timeout", 15*time.Minute, "give up if the peer does not connect within this time")
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return err
	}
	target := lf.target
	if target == "" && len(pos) > 0 {
		if _, err := launcher.ParseTarget(pos[0]); err == nil {
			target, pos = pos[0], pos[1:]
		}
	}
	passthrough = append(pos, passthrough...)

	manage := *rename != "" || *del
	switch {
	case manage && (target != "" || *send || *export || *dock || *menu):
		return errors.New("--rename and --delete cannot be combined with a launch target, --send, --export, --dock or --menu")
	case *rename != "" && *del:
		return errors.New("choose one of --rename or --delete")
	case *rename != "":
		return renameAccount(*account, *rename)
	case *del:
		return deleteAccount(*account, *confirmDel)
	case target != "" && (*send || *export || *dock || *menu):
		return errors.New("a launch target cannot be combined with --send, --export, --dock or --menu")
	case target != "":
		return launchAccount(target, *account, passthrough, *yes)
	case *menu:
		return runMenu()
	case *dock:
		return runDock(*account, *remove, *pin)
	case *send && *export:
		return errors.New("choose one of --send or --export")
	case *send || *export:
		if *account == "" {
			return missingAccount()
		}
		a, err := launcher.Lookup(*account)
		if err != nil {
			return err
		}
		if !a.Exists {
			return fmt.Errorf("account %q does not exist (see: entangle --launch-claude)", *account)
		}
		if *export {
			return exportAccount(a, *out)
		}
		tcfg := transfer.Config{AppID: *appID, RendezvousURL: *rendezvous, TransitRelay: *relay,
			CodeWords: *words, WordlistGenerator: getWordlistGenerator(*wordlistFlag)}
		return sendAccount(a, tcfg, *timeout, *yes)
	default:
		return listAccounts(*account)
	}
}

// launchFlag backs both spellings of the launcher flag.
type launchFlag struct{ target string }

func (f *launchFlag) String() string   { return f.target }
func (f *launchFlag) IsBoolFlag() bool { return true }
func (f *launchFlag) Set(v string) error {
	if v != "" && v != "true" {
		f.target = v
	}
	return nil
}

func missingAccount() error {
	msg := "--account NICKNAME is required"
	if infos, _ := launcher.List(); len(infos) > 0 {
		var names []string
		for _, i := range infos {
			names = append(names, i.Nick)
		}
		msg += " (known accounts: " + strings.Join(names, ", ") + ")"
	}
	return errors.New(msg)
}

func listAccounts(only string) error {
	infos, err := launcher.List()
	if err != nil {
		return err
	}
	root, _ := launcher.Root()
	if len(infos) == 0 {
		fmt.Println("No Claude accounts yet. Create one by launching it:")
		fmt.Println("  entangle --claude-launch cli --account NICKNAME")
		fmt.Println("accounts live under", root)
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ACCOUNT\tLOGIN\tPROJECTS\tSESSIONS\tCONFIG DIR")
	shown := 0
	for _, i := range infos {
		if only != "" && i.Nick != only {
			continue
		}
		login := i.Email
		if login == "" {
			login = "(not logged in)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%s\n", launcher.DisplayName(i.Nick), login, i.Projects, i.Sessions, i.ConfigDir)
		shown++
	}
	tw.Flush()
	if only != "" && shown == 0 {
		return fmt.Errorf("no account named %q", only)
	}
	printMissingTools()
	return nil
}

// printMissingTools tells the user which launch targets are not installed and
// where to get them. It prints nothing when everything is there.
func printMissingTools() {
	var lines []string
	for _, e := range launcher.Entries {
		if launcher.Installed(e.Target) != nil {
			lines = append(lines, fmt.Sprintf("  %-15s not installed - %s", e.Label, launcher.InstallHint(e.Target)))
		}
	}
	if len(lines) > 0 {
		fmt.Println("\nNot installed on this computer:")
		fmt.Println(strings.Join(lines, "\n"))
		fmt.Println("(launch one for the full instructions)")
	}
}

// renameAccount renames a named account. No confirmation: nothing is lost, and
// the old name can be restored by renaming back.
func renameAccount(nick, newNick string) error {
	if nick == "" {
		return missingAccount()
	}
	note, err := launcher.Rename(nick, newNick)
	if err != nil {
		return err
	}
	fmt.Printf("Renamed account %q to %q.\n", nick, newNick)
	if note != "" {
		fmt.Println(note)
	}
	return nil
}

// deleteAccount permanently deletes a named account after an explicit
// confirmation: the user must type the account's name. --yes deliberately does
// not skip it. Scripts pass --confirm NICK, which is the same explicit act.
func deleteAccount(nick, confirmed string) error {
	if nick == "" {
		return missingAccount()
	}
	if a, err := launcher.Lookup(nick); err == nil && a.Nick == launcher.DefaultAccount {
		return errors.New(`the "default" account is your regular ~/.claude directory; entangle never deletes it`)
	}
	infos, err := launcher.List()
	if err != nil {
		return err
	}
	var info *launcher.Info
	for i := range infos {
		if infos[i].Nick == nick {
			info = &infos[i]
		}
	}
	if info == nil {
		return fmt.Errorf("account %q does not exist (see: entangle --launch-claude)", nick)
	}
	if confirmed == "" {
		fmt.Printf("This permanently deletes account %q: its login, %d session(s) in %d project(s),\n", nick, info.Sessions, info.Projects)
		fmt.Printf("and its VS Code and desktop profiles, under\n  %s\nThis cannot be undone.\n", filepath.Dir(info.ConfigDir))
		fmt.Printf("Type the account name (%s) to confirm, anything else aborts: ", nick)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		confirmed = line
	}
	if !launcher.ConfirmedBy(nick, confirmed) {
		fmt.Println("Aborted - nothing was deleted.")
		return nil
	}
	note, err := launcher.Delete(nick)
	if err != nil {
		return err
	}
	fmt.Printf("Deleted account %q.\n", nick)
	if note != "" {
		fmt.Println(note)
	}
	return nil
}

func launchAccount(targetName, nick string, extra []string, yes bool) error {
	t, err := launcher.ParseTarget(targetName)
	if err != nil {
		return err
	}
	// Before anything is created: a missing tool should not leave an empty
	// account behind.
	if err := launcher.Installed(t); err != nil {
		return err
	}
	if nick == "" {
		return missingAccount()
	}
	a, err := launcher.Lookup(nick)
	if err != nil {
		return err
	}
	if !a.Exists {
		// A typo would otherwise silently mint an empty account.
		fmt.Printf("Account %q does not exist yet; it would be created at\n  %s\n", nick, filepath.Dir(a.ConfigDir))
		if !yes && !confirm("Create it?") {
			fmt.Println("Aborted.")
			return nil
		}
		if err := launcher.Create(a); err != nil {
			return err
		}
		fmt.Println("Created. You will need to log in once (run /login in Claude).")
	}
	if t == launcher.Code {
		launcher.SeedVSCode(a)
	}
	spec, err := launcher.Plan(t, a, extra)
	if err != nil {
		return err
	}
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Env = append(os.Environ(), spec.Env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	if !spec.Foreground {
		return cmd.Run()
	}
	// The CLI owns the terminal and receives Ctrl-C itself; this process must
	// outlive it to report the exit status, so it ignores the signal.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	go func() {
		for range sig {
		}
	}()
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			os.Exit(ee.ExitCode())
		}
		return err
	}
	return nil
}

func exportAccount(a launcher.Account, out string) error {
	if out == "" {
		out = fmt.Sprintf("entangle-claude-%s-%s.tgz", a.Nick, time.Now().Format("20060102-150405"))
	}
	res, err := exporter.Run(exporter.Options{Out: out, ConfigDir: a.ConfigDir, Version: Version()})
	if err != nil {
		return err
	}
	fmt.Printf("Exported account %q: %d project(s), %d session(s) -> %s (%s)\n",
		a.Nick, res.Projects, res.Sessions, res.Path, exporter.HumanSize(res.Bytes))
	fmt.Println("Your login is not included. Restore on the other machine with:")
	fmt.Printf("  entangle import %s --config-dir <that account's config dir>\n", filepath.Base(res.Path))
	return nil
}

func sendAccount(a launcher.Account, tcfg transfer.Config, timeout time.Duration, yes bool) error {
	tmp, err := os.CreateTemp("", "entangle-account-*.tgz")
	if err != nil {
		return err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	res, err := exporter.Run(exporter.Options{Out: tmp.Name(), ConfigDir: a.ConfigDir, Version: Version()})
	if err != nil {
		return err
	}
	data, err := os.ReadFile(tmp.Name())
	if err != nil {
		return err
	}
	fmt.Printf("Account %q: %d project(s), %d session(s), %s.\n",
		a.Nick, res.Projects, res.Sessions, exporter.HumanSize(res.Bytes))
	fmt.Println("Transcripts are sent as they are (not scrubbed); the login is never included.")
	if !yes && !confirm("Send this account's history over an encrypted connection?") {
		fmt.Println("Aborted - nothing was sent.")
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	fmt.Println("Preparing a secure transfer...")
	name := fmt.Sprintf("entangle-claude-%s.tgz", a.Nick)
	err = transfer.Send(ctx, tcfg, name, data, func(code string) {
		fmt.Printf("\nGive the other computer this code:\n\n    %s\n\n", code)
		fmt.Println("There, run (pick the account's config dir to restore into):")
		fmt.Printf("    %s --config-dir <config dir>\n\n", handoff.Command(code))
		fmt.Println("Waiting for them to connect... (press Ctrl-C to cancel)")
	}, progressPrinter("Sending"))
	if err != nil {
		return fmt.Errorf("send failed: %w", err)
	}
	fmt.Println("\nDone. The account's sessions are on the other computer.")
	return nil
}

// runDock creates (or with remove, deletes) the platform launchers for one
// account, or for every account when none is named.
func runDock(nick string, remove, pin bool) error {
	var names []string
	if nick != "" {
		a, err := launcher.Lookup(nick)
		if err != nil {
			return err
		}
		if !a.Exists {
			return fmt.Errorf("account %q does not exist (see: entangle --launch-claude)", nick)
		}
		names = []string{nick}
	} else if !remove {
		infos, err := launcher.List()
		if err != nil {
			return err
		}
		for _, i := range infos {
			names = append(names, i.Nick)
		}
		if len(names) == 0 {
			return errors.New("no accounts yet; create one first: entangle --claude-launch cli --account NICKNAME")
		}
	}
	if remove {
		gone, err := launcher.RemoveDock(names)
		for _, g := range gone {
			fmt.Println("removed", g)
		}
		return err
	}
	made, err := launcher.InstallDock(names)
	if err != nil {
		return err
	}
	for _, m := range made {
		fmt.Println("created", m)
	}
	dir, _ := launcher.DockDir()
	if runtime.GOOS == "darwin" {
		if pin {
			if err := launcher.PinToDock(made); err != nil {
				return err
			}
			fmt.Println("Added to the Dock.")
		} else {
			fmt.Printf("\nDrag the apps from %s into the Dock (or re-run with --pin).\n", dir)
		}
		fmt.Println("Click an icon for the menu; right-click it once it is running for the same menu in the Dock.")
		fmt.Println("Accounts created later need another `entangle --launch-claude --dock`.")
	} else {
		fmt.Printf("\nShortcuts are in the Start menu under %q; right-click one > Pin to taskbar.\n", filepath.Base(dir))
	}
	return nil
}

// runMenu is a terminal picker: account, then what to launch.
func runMenu() error {
	infos, err := launcher.List()
	if err != nil {
		return err
	}
	if len(infos) == 0 {
		return errors.New("no accounts yet; create one first: entangle --claude-launch cli --account NICKNAME")
	}
	in := bufio.NewReader(os.Stdin)
	ask := func(n int) int {
		for {
			fmt.Print("> ")
			line, err := in.ReadString('\n')
			v, convErr := strconv.Atoi(strings.TrimSpace(line))
			if convErr == nil && v >= 1 && v <= n {
				return v - 1
			}
			if err != nil {
				return -1
			}
			fmt.Printf("Enter a number from 1 to %d.\n", n)
		}
	}
	fmt.Println("Claude account:")
	for i, a := range infos {
		login := a.Email
		if login == "" {
			login = "not logged in"
		}
		fmt.Printf("  %d) %s (%s)\n", i+1, a.Nick, login)
	}
	ai := ask(len(infos))
	if ai < 0 {
		return nil
	}
	fmt.Println("Launch:")
	for i, e := range launcher.Entries {
		note := ""
		if launcher.Installed(e.Target) != nil {
			note = " (not installed)"
		}
		fmt.Printf("  %d) %s%s\n", i+1, e.Label, note)
	}
	ti := ask(len(launcher.Entries))
	if ti < 0 {
		return nil
	}
	return launchAccount(string(launcher.Entries[ti].Target), infos[ai].Nick, nil, true)
}
