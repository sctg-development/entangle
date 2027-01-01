package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	"github.com/gowtham-sai-yadav/entangle/internal/agent/claudecode"
	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
	"github.com/gowtham-sai-yadav/entangle/internal/launcher"
)

// Several Claude accounts.
//
// Accounts are the named config directories entangle's launcher creates (see
// internal/launcher). With only the stock ~/.claude none of this shows. With
// two or more, every account's sessions are listed together, `a` narrows the
// list to one, and `m` copies a session from one account to another. `l` opens
// the launch screen at any time.

// ---- several accounts ------------------------------------------------------

// multiAccount is true when there is more than one Claude account to tell apart.
func (m model) multiAccount() bool { return len(m.accounts) > 1 }

func (m model) hasAccount(nick string) bool {
	for _, a := range m.accounts {
		if a.Nick == nick {
			return true
		}
	}
	return false
}

func (m model) accountLabel() string {
	if m.acctFilter == "" {
		return "all"
	}
	return launcher.DisplayName(m.acctFilter)
}

// cycleAccount steps the account filter: all, then each account, then all.
func (m *model) cycleAccount() {
	if !m.multiAccount() {
		return
	}
	next := ""
	if m.acctFilter == "" {
		next = m.accounts[0].Nick
	} else {
		for i, a := range m.accounts {
			if a.Nick == m.acctFilter && i+1 < len(m.accounts) {
				next = m.accounts[i+1].Nick
			}
		}
	}
	m.acctFilter = next
	m.rebuildList()
}

// ---- copy a session to another account ------------------------------------

func (m model) enterCopy() model {
	it, ok := m.selected()
	if !ok {
		return m
	}
	switch {
	case !m.multiAccount():
		return m.toResult("Only one Claude account.",
			"Copying needs a second account. Create one by launching it:\n  "+launcher.CLICommand("NICKNAME"), false)
	case it.s.Provider != agent.ClaudeCode:
		return m.toResult("Only Claude sessions can be copied.",
			"Select a Claude Code session; "+toolName(it.s.Provider)+" has no accounts.", false)
	}
	m.cpSession, m.cpTargets, m.cpCursor = it.s, nil, 0
	for _, a := range m.accounts {
		if a.Nick != it.s.Account {
			m.cpTargets = append(m.cpTargets, a)
		}
	}
	m.mode = modeCopy
	return m
}

func (m model) handleCopyKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.cpCursor > 0 {
			m.cpCursor--
		}
	case "down", "j":
		if m.cpCursor < len(m.cpTargets)-1 {
			m.cpCursor++
		}
	case "esc", "q":
		m.mode = modeList
	case "enter":
		to := m.cpTargets[m.cpCursor]
		m.reload = true // the destination list changed
		return m, copyToAccount(m.cpSession, to)
	}
	return m, nil
}

// copyToAccount copies one Claude session into another account. It is quick and
// local, so it runs as a single command and reports through doneMsg.
func copyToAccount(s agent.Session, to agent.Account) tea.Cmd {
	return func() tea.Msg {
		cs, ok := claudecode.SessionRef(s)
		if !ok {
			return doneMsg{err: fmt.Errorf("not a Claude Code session")}
		}
		if _, err := launcher.CopySession(cs, to.ConfigDir); err != nil {
			return doneMsg{err: err}
		}
		return doneMsg{
			title: "Copied.",
			body: fmt.Sprintf("%s\nis now in account %q as well (%s → %s).\n\nOpen it there with:\n  %s -- --resume",
				orDefault(strings.TrimSpace(s.Title), "(untitled session)"), to.Nick, orDefault(s.Account, "?"), to.Nick,
				launcher.CLICommand(to.Nick)),
		}
	}
}

func (m model) copyView() string {
	s := m.cpSession
	rows := []string{
		accentStyle.Bold(true).Render("Copy this session to which account?"),
		"",
		row("session", fmt.Sprintf("%s  (%s)", orDefault(strings.TrimSpace(s.Title), "(untitled)"), s.ShortID)),
		row("from", launcher.DisplayName(orDefault(s.Account, "?"))),
		row("project", orUnknown(s.ProjectPath)),
		"",
	}
	for i, a := range m.cpTargets {
		if i == m.cpCursor {
			rows = append(rows, accentStyle.Bold(true).Render("› "+launcher.DisplayName(a.Nick)))
		} else {
			rows = append(rows, "  "+taglineStyle.Render(launcher.DisplayName(a.Nick)))
		}
	}
	rows = append(rows, "",
		mutedStyle.Render("The original stays where it is; the login is never copied."),
		mutedStyle.Render("A session already in that account is left alone."),
		"",
		keyHint("↑↓", "choose")+"    "+keyHint("↵", "copy")+"    "+keyHint("esc", "cancel"))
	return cardStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

// ---- launch Claude ----------------------------------------------------------

// launchState is the launch screen: an account (←→) and a target (↑↓).
type launchState struct {
	accounts []string
	acct     int
	target   int // index into launcher.Entries
	missing  map[launcher.Target]error
	note     string
	noteErr  bool
	// op is the account operation being typed ("new", "rename"); subject is the
	// account it applies to (rename and delete).
	op, subject string
	// active are the accounts that exist (a "default" with no ~/.claude is only a
	// placeholder), i.e. the ones whose usage is worth showing.
	active []launcher.Account
	// usage holds the last answer per account. It is kept when the screen is
	// re-entered so the figures do not flash away while a refresh is under way.
	usage map[string]launcher.AccountUsage

	// loadEnv is the "load the dotenv file" switch. Off at start-up, and kept
	// for as long as the cockpit runs.
	loadEnv bool
	// pending is non-zero while the file is being read; it identifies the read,
	// so that the answer of a cancelled one is ignored.
	pending int

	// What the Claude CLI that currently owns the terminal started with, so that
	// when it exits we can offer to save the sessions it recorded.
	runAcct    launcher.Account
	runStarted time.Time
	runDir     string
	// toSave are those sessions, shown on the "save?" screen.
	toSave []claudedir.Session
}

// usageMsg carries the result of one usage lookup for the launch screen.
type usageMsg struct {
	usage map[string]launcher.AccountUsage
}

// usageCmd looks up every active account's usage off the UI thread: the lookup
// is network I/O and the launch screen must open instantly. Without any active
// account there is nothing to ask.
func (m model) usageCmd() tea.Cmd {
	accts := m.ln.active
	if len(accts) == 0 {
		return nil
	}
	return func() tea.Msg {
		// Bounded, so a dead network leaves "loading" for seconds, not forever.
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		return usageMsg{launcher.LookupUsage(ctx, accts)}
	}
}

// launchedMsg reports a GUI app (VS Code, desktop) that was started.
type launchedMsg struct {
	label, nick string
	err         error
}

// launchDoneMsg arrives when a Claude CLI the screen handed the terminal to exits.
type launchDoneMsg struct{ err error }

func (m model) enterLaunch() model {
	ln := launchState{missing: map[launcher.Target]error{}}
	ln.usage = m.ln.usage
	ln.loadEnv = m.ln.loadEnv
	if infos, err := launcher.List(); err == nil {
		for _, i := range infos {
			ln.accounts = append(ln.accounts, i.Nick)
			ln.active = append(ln.active, i.Account)
		}
	}
	hasDefault := false
	for _, n := range ln.accounts {
		hasDefault = hasDefault || n == launcher.DefaultAccount
	}
	if !hasDefault {
		ln.accounts = append([]string{launcher.DefaultAccount}, ln.accounts...)
	}
	for _, e := range launcher.Entries {
		if err := launcher.Installed(e.Target); err != nil {
			ln.missing[e.Target] = err
		}
	}
	m.ln = ln
	m.mode = modeLaunch
	return m
}

func (m model) handleLaunchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.ln.pending != 0 {
		return m.handlePendingKey(msg), nil
	}
	switch msg.String() {
	case "e":
		m.ln.loadEnv = !m.ln.loadEnv
		m.ln.note = ""
	case "E":
		nick := m.ln.accounts[m.ln.acct]
		m = m.startAcctInput(modeAcctName, "envfile", nick)
		m.input.Placeholder = launcher.DefaultEnvFile
		m.input.SetValue(launcher.EnvFileSetting(nick))
		return m, nil
	case "up", "k":
		if m.ln.target > 0 {
			m.ln.target--
		}
	case "down", "j":
		if m.ln.target < len(launcher.Entries)-1 {
			m.ln.target++
		}
	case "left", "h":
		if m.ln.acct > 0 {
			m.ln.acct--
		}
	case "right", "l", "tab":
		if m.ln.acct < len(m.ln.accounts)-1 {
			m.ln.acct++
		}
	case "esc", "q":
		m.mode = modeList
	case "enter":
		return m.launchSelected()
	case "n":
		return m.startAcctInput(modeAcctName, "new", ""), nil
	case "r":
		// For "default" this sets an alias: ~/.claude itself cannot move.
		return m.startAcctInput(modeAcctName, "rename", m.ln.accounts[m.ln.acct]), nil
	case "d":
		nick := m.ln.accounts[m.ln.acct]
		if nick == launcher.DefaultAccount {
			m.ln.note, m.ln.noteErr = `"default" is your regular ~/.claude; it cannot be deleted.`, true
			return m, nil
		}
		return m.startAcctInput(modeAcctDelete, "delete", nick), nil
	}
	return m, nil
}

// ---- add, rename, delete an account ----------------------------------------

// startAcctInput opens the text prompt shared by "new", "rename" and "delete".
// Delete uses it too because its confirmation is typing the account's name.
func (m model) startAcctInput(md mode, op, subject string) model {
	m.mode = md
	m.ln.op, m.ln.subject, m.ln.note = op, subject, ""
	m.input.SetValue("")
	m.input.Placeholder = "account-name"
	if op == "delete" {
		m.input.Placeholder = subject
	}
	m.input.Focus()
	return m
}

// handleAcctInputKey drives the account name prompt. Esc always backs out
// without touching anything.
func (m model) handleAcctInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.input.Blur()
		m.mode = modeLaunch
		return m, nil
	case "enter":
		val := strings.TrimSpace(m.input.Value())
		m.input.Blur()
		m.mode = modeLaunch
		note, ok := "", true
		switch m.ln.op {
		case "new":
			if _, err := launcher.CreateEmpty(val); err != nil {
				note, ok = err.Error(), false
			} else {
				note = fmt.Sprintf("Created empty account %q. Launch it, then log in once with /login.", val)
			}
		case "envfile":
			// An empty answer goes back to the default name.
			if err := launcher.SetEnvFile(m.ln.subject, val); err != nil {
				note, ok = err.Error(), false
			} else {
				note = fmt.Sprintf("Env file of %q: %s", m.ln.subject, orDefault(val, launcher.DefaultEnvFile))
				m.ln.loadEnv = true
			}
		case "rename":
			extra, err := launcher.Rename(m.ln.subject, val)
			if err != nil {
				note, ok = err.Error(), false
			} else {
				note = strings.TrimSpace(fmt.Sprintf("Renamed %q to %q. %s", m.ln.subject, val, extra))
			}
		case "delete":
			// Anything but the exact name aborts: no accidental one-key delete.
			if !launcher.ConfirmedBy(m.ln.subject, val) {
				m.ln.note, m.ln.noteErr = "Not confirmed - nothing was deleted.", true
				return m, nil
			}
			extra, err := launcher.Delete(m.ln.subject)
			if err != nil {
				note, ok = err.Error(), false
			} else {
				note = strings.TrimSpace(fmt.Sprintf("Deleted account %q. %s", m.ln.subject, extra))
			}
		}
		pick := val
		if m.ln.op == "delete" || m.ln.op == "envfile" || !ok || m.ln.subject == launcher.DefaultAccount {
			pick = m.ln.subject
		}
		m = m.enterLaunch()
		m.ln.note, m.ln.noteErr = note, !ok
		for i, n := range m.ln.accounts {
			if n == pick {
				m.ln.acct = i
			}
		}
		// The session list may have changed (renamed or deleted account).
		return m, tea.Batch(loadSessions(m.configDir), m.usageCmd())
	}
	return m.routeToChild(msg)
}

func (m model) acctInputView() string {
	var title, prompt, hint string
	switch m.ln.op {
	case "envfile":
		title, prompt = "Env file of account "+m.ln.subject, "Path of the file to load:"
		hint = "Relative paths start in the project. Empty means " + launcher.DefaultEnvFile + ". A 1Password mount works too."
	case "new":
		title, prompt = "New Claude account", "Name of the new, empty account:"
		hint = "Letters, digits, '.', '_' and '-'. It starts with no login and no sessions."
	case "rename":
		title, prompt = "Rename account "+m.ln.subject, "New name:"
		hint = "Login, sessions and profiles move with it."
		if m.ln.subject == launcher.DefaultAccount {
			hint = "~/.claude stays where it is: the new name is stored as an alias in its .entangle.json."
		}
	default:
		infoLine := "This cannot be undone."
		if infos, err := launcher.List(); err == nil {
			for _, i := range infos {
				if i.Nick == m.ln.subject {
					infoLine = fmt.Sprintf("%d session(s) in %d project(s) will be lost. This cannot be undone.", i.Sessions, i.Projects)
				}
			}
		}
		title, prompt = "Delete account "+m.ln.subject+"?", "Type the account name ("+m.ln.subject+") to confirm:"
		hint = "Its login, sessions and VS Code / desktop profiles are erased. " + infoLine
	}
	body := lipgloss.JoinVertical(lipgloss.Left,
		accentStyle.Bold(true).Render(title), "",
		dimStyle.Render(prompt), m.input.View(), "",
		mutedStyle.Render(hint), "",
		keyHint("↵", "ok")+"    "+keyHint("esc", "cancel"))
	return cardStyle.Render(body)
}

func (m model) launchSelected() (tea.Model, tea.Cmd) {
	e := launcher.Entries[m.ln.target]
	nick := m.ln.accounts[m.ln.acct]
	m.ln.note, m.ln.noteErr = "", true
	if _, bad := m.ln.missing[e.Target]; bad {
		m.ln.note = e.Label + " is not installed. See below how to get it."
		return m, nil
	}
	a, err := launcher.Lookup(nick)
	if err != nil {
		m.ln.note = err.Error()
		return m, nil
	}
	// The CLI and the other targets start where entangle runs.
	dir, _ := os.Getwd()
	return m.withEnv(a, dir, func(m model, env launcher.EnvFile) (tea.Model, tea.Cmd) {
		return m.startTarget(e, a, env)
	})
}

// startTarget creates the account if needed and starts e with the loaded
// variables. Failures are shown as a note on the launch screen.
func (m model) startTarget(e launcher.Entry, a launcher.Account, env launcher.EnvFile) (tea.Model, tea.Cmd) {
	m.ln.note, m.ln.noteErr = "", true
	if !a.Exists {
		if err := launcher.Create(a); err != nil {
			m.ln.note = err.Error()
			return m, nil
		}
	}
	if e.Target == launcher.Code {
		launcher.SeedVSCode(a)
	}
	spec, err := launcher.Plan(e.Target, a, nil)
	if err != nil {
		m.ln.note = firstLine(err.Error())
		return m, nil
	}
	spec.AddEnv(env)
	cmd := spec.Cmd()
	if spec.Foreground {
		// The CLI needs the terminal: hand it over and come back here on exit.
		// ExecProcess leaves the working directory alone, so it is the project.
		m.ln.runAcct, m.ln.runStarted = a, time.Now()
		m.ln.runDir, _ = os.Getwd()
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return launchDoneMsg{err} })
	}
	label, nick := e.Label, a.Nick
	if env.Path != "" {
		m.ln.note, m.ln.noteErr = launcher.EnvCaveat(e.Target), false
	}
	return m, func() tea.Msg {
		if err := cmd.Start(); err != nil {
			return launchedMsg{label: label, nick: nick, err: err}
		}
		go func() { _ = cmd.Wait() }() // reap it; a GUI app outlives this call
		return launchedMsg{label: label, nick: nick}
	}
}

// ---- dotenv file ------------------------------------------------------------

// envLoadedMsg ends the read started by withEnv. then carries on the launch.
type envLoadedMsg struct {
	id   int
	env  launcher.EnvFile
	err  error
	then func(model, launcher.EnvFile) (tea.Model, tea.Cmd)
}

// envReads numbers the reads. It only changes on the UI goroutine.
var envReads int

// withEnv runs then, after reading the account's dotenv file when loading is
// switched on. The read happens off the UI thread, because a 1Password pipe
// blocks until the request is approved. base is where relative paths start.
func (m model) withEnv(a launcher.Account, base string, then func(model, launcher.EnvFile) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	if !m.ln.loadEnv {
		return then(m, launcher.EnvFile{})
	}
	path, err := launcher.ResolveEnvPath(launcher.EnvFileSetting(a.Nick), base)
	if err != nil {
		m.ln.note, m.ln.noteErr = err.Error(), true
		return m, nil
	}
	envReads++
	id := envReads
	m.ln.pending = id
	m.ln.note, m.ln.noteErr = "Reading "+path+" (approve in 1Password if asked; esc cancels)", false
	return m, func() tea.Msg {
		env, err := launcher.LoadEnvFile(path)
		return envLoadedMsg{id: id, env: env, err: err, then: then}
	}
}

// envLoaded resumes the launch once the file has been read, or reports why it
// could not be. A cancelled read is dropped.
func (m model) envLoaded(msg envLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.id != m.ln.pending {
		return m, nil
	}
	m.ln.pending, m.ln.note = 0, ""
	if msg.err != nil {
		// The open picker has no note line, so errors show on the launch screen.
		m.mode = modeLaunch
		m.ln.note, m.ln.noteErr = msg.err.Error(), true
		return m, nil
	}
	return msg.then(m, msg.env)
}

// handlePendingKey ignores everything but cancelling while a read is under way,
// so that a second enter cannot start a second Claude.
func (m model) handlePendingKey(msg tea.KeyMsg) model {
	switch msg.String() {
	case "esc", "q":
		m.ln.pending, m.ln.note = 0, ""
	}
	return m
}

// envRow shows the switch and which file it would load for the chosen account.
func (m model) envRow() string {
	name := orDefault(launcher.EnvFileSetting(m.ln.accounts[m.ln.acct]), launcher.DefaultEnvFile)
	state := "off"
	if m.ln.loadEnv {
		state = "on"
	}
	return labelStyle.Render("env file") + " " + name + "  [" + state + "]"
}

// offerSave runs when the launched CLI has exited. If it recorded sessions in
// the project, the "save?" screen opens; otherwise the launch screen stays.
func (m model) offerSave() model {
	if m.ln.runDir == "" {
		return m
	}
	sessions, err := launcher.SessionsSince(m.ln.runAcct, m.ln.runDir, m.ln.runStarted)
	if err != nil || len(sessions) == 0 {
		return m
	}
	m.ln.toSave = sessions
	m.mode = modeSaveSession
	return m
}

// handleSaveSessionKey answers the "save the session?" question: y or enter
// saves, anything that means "no" (n, esc, q) goes back to the launch screen.
func (m model) handleSaveSessionKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y", "enter":
		saved, failed := 0, ""
		for _, s := range m.ln.toSave {
			if _, err := launcher.SaveSession(s, m.ln.runDir); err != nil {
				failed = fmt.Sprintf("Could not save %s: %v", s.ShortID(), err)
				continue
			}
			saved++
		}
		m.mode = modeLaunch
		m.ln.toSave = nil
		m.ln.note, m.ln.noteErr = fmt.Sprintf("Saved %d session(s) in %s.", saved,
			filepath.Join(m.ln.runDir, launcher.PrivateSessionDir)), false
		if failed != "" {
			m.ln.note, m.ln.noteErr = failed, true
		}
	case "n", "N", "esc", "q":
		m.mode = modeLaunch
		m.ln.toSave = nil
	}
	return m, nil
}

func (m model) saveSessionView() string {
	rows := []string{accentStyle.Bold(true).Render("Save this session?"), "",
		dimStyle.Render(fmt.Sprintf("Claude recorded %d session(s) in %s:", len(m.ln.toSave), m.ln.runDir)), ""}
	for _, s := range m.ln.toSave {
		rows = append(rows, "  "+launcher.DescribeSession(s))
	}
	rows = append(rows, "",
		mutedStyle.Render("Copied as they are into "+launcher.PrivateSessionDir+"/ (it ignores itself in git)."), "",
		keyHint("y", "save")+"    "+keyHint("n", "skip"))
	return cardStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func (m model) launchView() string {
	rows := []string{accentStyle.Bold(true).Render("Launch Claude"), ""}

	// Account row: the chosen one is highlighted, the others stay visible so ←→
	// is obviously a choice.
	var accts []string
	for i, n := range m.ln.accounts {
		if i == m.ln.acct {
			accts = append(accts, accentStyle.Bold(true).Render("["+launcher.DisplayName(n)+"]"))
		} else {
			accts = append(accts, dimStyle.Render(" "+launcher.DisplayName(n)+" "))
		}
	}
	rows = append(rows, labelStyle.Render("account")+" "+strings.Join(accts, " "), "")
	rows = append(rows, m.usageRows()...)

	for i, e := range launcher.Entries {
		label := e.Label
		status := ""
		if _, bad := m.ln.missing[e.Target]; bad {
			status = warnStyle.Render("  not installed")
		}
		if i == m.ln.target {
			rows = append(rows, accentStyle.Bold(true).Render("› "+label)+status)
		} else {
			rows = append(rows, "  "+taglineStyle.Render(label)+status)
		}
	}

	rows = append(rows, "", m.envRow())

	// The install steps for whatever is highlighted and missing, right where the
	// person is looking, rather than a failure after they press enter.
	if err, bad := m.ln.missing[launcher.Entries[m.ln.target].Target]; bad {
		rows = append(rows, "", warnStyle.Render(err.Error()))
	}
	if m.ln.note != "" {
		style := okStyle
		if m.ln.noteErr {
			style = errStyle
		}
		rows = append(rows, "", style.Render(m.ln.note))
	}
	rows = append(rows, "",
		mutedStyle.Render("Each account has its own login and sessions. The CLI opens here"),
		mutedStyle.Render("and returns when you exit; VS Code and the app open separately."),
		"",
		keyHint("←→", "account")+"    "+keyHint("↑↓", "choose")+"    "+keyHint("↵", "launch")+"    "+keyHint("esc", "back"),
		keyHint("n", "new account")+"    "+keyHint("r", "rename")+"    "+keyHint("d", "delete"),
		keyHint("e", "load env file on/off")+"    "+keyHint("E", "change file"))
	return cardStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

// usageRows shows each active account's session (5h) and weekly (7d) usage and
// when they reset, so the account to launch can be chosen by what it has left.
// An account whose answer has not arrived yet says so; one that cannot be read
// (not logged in, login expired, offline) says why on its own line.
func (m model) usageRows() []string {
	if len(m.ln.active) == 0 {
		return nil
	}
	width := 0
	for _, a := range m.ln.active {
		if w := lipgloss.Width(launcher.DisplayName(a.Nick)); w > width {
			width = w
		}
	}
	rows := []string{labelStyle.Render("usage")}
	for _, a := range m.ln.active {
		name := launcher.DisplayName(a.Nick)
		name += strings.Repeat(" ", width-lipgloss.Width(name))
		u, ok := m.ln.usage[a.Nick]
		var body string
		switch {
		case !ok:
			body = dimStyle.Render("loading…")
		case u.Err != nil:
			body = warnStyle.Render(u.Err.Error())
		default:
			body = "5h " + percentStyle(u.Session).Render(u.Session.Summary()) +
				dimStyle.Render("  |  ") +
				"7d " + percentStyle(u.Week).Render(u.Week.Summary())
		}
		rows = append(rows, "  "+taglineStyle.Render(name)+"  "+body)
	}
	return append(rows, "")
}

// percentStyle colours a usage figure by how close the limit is.
func percentStyle(w *launcher.Window) lipgloss.Style {
	switch {
	case w == nil:
		return dimStyle
	case w.Percent >= 90:
		return errStyle
	case w.Percent >= 70:
		return warnStyle
	}
	return okStyle
}
