package tui

// `o`: resume the selected Claude session with the account of your choice. The
// picker shows each account's usage, since running out of it is the usual reason
// to switch. See launcher.ShareSession for how the other account gets the session.

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	"github.com/gowtham-sai-yadav/entangle/internal/agent/claudecode"
	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
	"github.com/gowtham-sai-yadav/entangle/internal/launcher"
)

// enterOpen shows the account picker for the selected session, with the
// session's own account preselected. It returns a result screen instead when
// the row is not a Claude Code session.
func (m model) enterOpen() (model, tea.Cmd) {
	// An empty or filtered-out list has no selection: stay where we are.
	it, ok := m.selected()
	if !ok {
		return m, nil
	}
	// Other tools have no notion of accounts.
	if it.s.Provider != agent.ClaudeCode {
		return m.toResult("Only Claude sessions can be opened from here.",
			"Select a Claude Code session; "+toolName(it.s.Provider)+" has no accounts.", false), nil
	}
	// The launch screen's state already knows the accounts and caches usage.
	m = m.enterLaunch()
	m.mode = modeOpen
	m.opSession = it.s
	// Sessions carry no account name on a one-account machine, which means
	// the default one. Preselecting it makes `o` then enter a plain resume.
	m.ln.acct = 0
	for i, n := range m.ln.accounts {
		if n == orDefault(it.s.Account, launcher.DefaultAccount) {
			m.ln.acct = i
		}
	}
	// Usage is network I/O: draw first, fill in the figures when they arrive.
	return m, m.usageCmd()
}

// handleOpenKey moves in the account picker; enter opens, esc goes back.
func (m model) handleOpenKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Same keys as the other pickers, including vi-style movement.
	if m.ln.pending != 0 {
		return m.handlePendingKey(msg), nil
	}
	switch msg.String() {
	case "e":
		m.ln.loadEnv = !m.ln.loadEnv
	case "up", "k":
		if m.ln.acct > 0 {
			m.ln.acct--
		}
	case "down", "j":
		if m.ln.acct < len(m.ln.accounts)-1 {
			m.ln.acct++
		}
	case "esc", "q":
		m.mode = modeList
	case "enter":
		return m.openSelected()
	}
	return m, nil
}

// openSelected shares the session with the picked account and hands the terminal
// to `claude --resume`, run from the session's project. Every check that can
// fail comes before the first write. Failures end on a result screen.
func (m model) openSelected() (tea.Model, tea.Cmd) {
	s := m.opSession
	fail := func(body string) (tea.Model, tea.Cmd) {
		// All failures look the same: a title, the reason, any key to go back.
		return m.toResult("Could not open that session.", body, true), nil
	}
	// Sharing needs the transcript location, which only the Claude provider keeps.
	cs, ok := claudecode.SessionRef(s)
	if !ok {
		return fail("Not a Claude Code session.")
	}
	// Checked here and not when the picker opened: the user may have started
	// Claude in another terminal since.
	if nick, pid, live := launcher.LiveSession(s.ID); live {
		return fail(fmt.Sprintf("It is already open in account %q (process %d).\nExit that Claude first: two of them writing one conversation would corrupt it.",
			launcher.DisplayName(nick), pid))
	}
	// Claude looks conversations up by working directory, so there is no
	// resuming without the project.
	if fi, err := os.Stat(s.ProjectPath); s.ProjectPath == "" || err != nil || !fi.IsDir() {
		return fail("Its project folder is not on this machine: " + orUnknown(s.ProjectPath))
	}
	a, err := launcher.Lookup(m.ln.accounts[m.ln.acct])
	if err != nil {
		return fail(err.Error())
	}
	// Relative env paths start in the session's project, where Claude will run.
	return m.withEnv(a, s.ProjectPath, func(m model, env launcher.EnvFile) (tea.Model, tea.Cmd) {
		return m.resumeWith(s, cs, a, env)
	})
}

// resumeWith shares the session with account a and starts `claude --resume` with
// the loaded variables.
func (m model) resumeWith(s agent.Session, cs claudedir.Session, a launcher.Account, env launcher.EnvFile) (tea.Model, tea.Cmd) {
	fail := func(body string) (tea.Model, tea.Cmd) {
		return m.toResult("Could not open that session.", body, true), nil
	}
	// Checked again: reading the env file may have taken a while.
	if nick, pid, live := launcher.LiveSession(s.ID); live {
		return fail(fmt.Sprintf("It is already open in account %q (process %d).", launcher.DisplayName(nick), pid))
	}
	// Planning first means a missing `claude` binary leaves no link behind.
	spec, err := launcher.Plan(launcher.CLI, a, []string{"--resume", s.ID})
	if err != nil {
		return fail(err.Error())
	}
	// A nickname without a directory yet (the default one on a fresh machine).
	if !a.Exists {
		if err := launcher.Create(a); err != nil {
			return fail(err.Error())
		}
	}
	// The only write to the other account. Whether it linked or had to copy
	// does not change what happens next: Claude resumes what is there.
	if _, err := launcher.ShareSession(cs, a.ConfigDir); err != nil {
		return fail(err.Error())
	}
	// From here on this is an ordinary CLI launch, so it reuses its exit path:
	// report, offer to save the session, reload the list.
	spec.AddEnv(env)
	cmd := spec.Cmd()
	// Unlike the launch screen, which starts where entangle itself runs.
	cmd.Dir = s.ProjectPath
	m.mode = modeLaunch
	m.ln.runAcct, m.ln.runStarted, m.ln.runDir = a, time.Now(), s.ProjectPath
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return launchDoneMsg{err} })
}

// openView draws the account picker.
func (m model) openView() string {
	s := m.opSession
	rows := []string{
		accentStyle.Bold(true).Render("Open this session with which account?"),
		"",
		row("session", fmt.Sprintf("%s  (%s)", orDefault(strings.TrimSpace(s.Title), "(untitled)"), s.ShortID)),
		row("project", orUnknown(s.ProjectPath)),
		"",
	}
	// Usage is appended only once known and readable; the launch screen is the
	// place that explains why an account has none.
	for i, nick := range m.ln.accounts {
		// Show the alias when the account has one, like every other screen.
		name := launcher.DisplayName(nick)
		if nick == orDefault(s.Account, launcher.DefaultAccount) {
			name += " (current)"
		}
		if u, ok := m.ln.usage[nick]; ok && u.Err == nil {
			name += dimStyle.Render("   5h ") + percentStyle(u.Session).Render(u.Session.Summary()) +
				dimStyle.Render("  7d ") + percentStyle(u.Week).Render(u.Week.Summary())
		}
		// The marker, not only the colour, shows the choice on plain terminals.
		if i == m.ln.acct {
			rows = append(rows, accentStyle.Bold(true).Render("› ")+name)
		} else {
			rows = append(rows, "  "+name)
		}
	}
	rows = append(rows, "", m.envRow())
	if m.ln.note != "" {
		rows = append(rows, okStyle.Render(m.ln.note))
	}
	rows = append(rows, "",
		mutedStyle.Render("Claude opens here, in the project. The accounts share one"),
		mutedStyle.Render("transcript (no copy): what you add is visible from both."),
		"",
		keyHint("↑↓", "choose")+"    "+keyHint("↵", "open")+"    "+keyHint("e", "env file on/off")+"    "+keyHint("esc", "cancel"))
	return cardStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}
