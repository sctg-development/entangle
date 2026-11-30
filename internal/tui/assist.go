package tui

import (
	"fmt"
	"os/exec"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/gowtham-sai-yadav/entangle/internal/perplexity"
)

// The teleport assistant.
//
// Moving a local session to claude.ai is done by Claude Code itself, and only
// from an interactive terminal. entangle cannot drive it: `claude --cloud
// --resume <local id>` is rejected ("not a cloud session ID"), so the assistant
// opens the session and leaves the move to the user. What it can do is everything
// around that: make the repo (done before this screen), let you pick a
// conversation, and open Claude Code on it. The terminal is handed over for that
// and comes back here when Claude Code exits.

// convItem is one conversation in a picker. showMark turns on a checkbox, which
// the selection and teleport screens use for choosing several at once.
type convItem struct {
	c        perplexity.Conversation
	marked   bool
	showMark bool
}

func (i convItem) Title() string {
	if !i.showMark {
		return i.c.Title
	}
	if i.marked {
		return "[x] " + i.c.Title
	}
	return "[ ] " + i.c.Title
}
func (i convItem) Description() string {
	return fmt.Sprintf("%s · %d messages", i.c.Created.Format("2006-01-02"), i.c.Messages())
}
func (i convItem) FilterValue() string { return i.c.Title }

// execDoneMsg arrives when the Claude Code process the assistant launched exits.
type execDoneMsg struct{ err error }

// newConvList builds a picker over convs, newest first, which is what someone who
// wants "the one from last week" scans for.
func (m model) newConvList(convs []perplexity.Conversation, marked bool, overhead int) list.Model {
	items := make([]list.Item, 0, len(convs))
	for i := len(convs) - 1; i >= 0; i-- {
		items = append(items, convItem{c: convs[i], marked: marked, showMark: true})
	}
	d := list.NewDefaultDelegate()
	d.SetSpacing(0) // the default blank line between rows would halve how many fit
	d.Styles.SelectedTitle = d.Styles.SelectedTitle.Foreground(signal).BorderForeground(signal).Bold(true)
	d.Styles.SelectedDesc = d.Styles.SelectedDesc.Foreground(signal).BorderForeground(signal)
	d.Styles.NormalTitle = d.Styles.NormalTitle.Foreground(paper)
	d.Styles.NormalDesc = d.Styles.NormalDesc.Foreground(muted)
	l := list.New(items, d, 0, 0)
	// The card above the list already says what it is and how many are selected,
	// so the list's own title and count would only cost rows.
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowHelp(false)
	l.SetFilteringEnabled(true)
	l.FilterInput.Cursor.Style = accentStyle
	l.FilterInput.PromptStyle = accentStyle
	w, h := m.pickerSize(overhead)
	l.SetSize(w, h)
	return l
}

// toggleCurrent flips the checkbox on the highlighted row.
func toggleCurrent(l *list.Model) {
	if it, ok := l.SelectedItem().(convItem); ok {
		it.marked = !it.marked
		l.SetItem(l.GlobalIndex(), it)
	}
}

// setAllMarks checks or unchecks every row, including ones a search is hiding.
func setAllMarks(l *list.Model, v bool) {
	for i, raw := range l.Items() {
		if it, ok := raw.(convItem); ok {
			it.marked = v
			l.SetItem(i, it)
		}
	}
}

// markedConvs returns the checked conversations, oldest first (import order).
func markedConvs(l list.Model) []perplexity.Conversation {
	var out []perplexity.Conversation
	items := l.Items()
	for i := len(items) - 1; i >= 0; i-- {
		if it, ok := items[i].(convItem); ok && it.marked {
			out = append(out, it.c)
		}
	}
	return out
}

// enterSelect opens the "which conversations" screen with everything checked.
func (m model) enterSelect(convs []perplexity.Conversation) model {
	m.pxList, m.pxNote, m.mode = m.newConvList(convs, true, selectOverhead), "", modePxSelect
	return m
}

func (m model) handleSelectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.pxList.FilterState() == list.Filtering {
		var cmd tea.Cmd
		m.pxList, cmd = m.pxList.Update(msg)
		return m, cmd
	}
	switch msg.String() {
	case " ", "space", "x":
		toggleCurrent(&m.pxList)
		return m, nil
	case "a":
		setAllMarks(&m.pxList, true)
		return m, nil
	case "n":
		setAllMarks(&m.pxList, false)
		return m, nil
	case "esc", "q":
		m.mode = modeList
		return m, nil
	case "enter":
		sel := markedConvs(m.pxList)
		if len(sel) == 0 {
			m.pxNote = "Nothing is selected. Press space on a row, or a for all."
			return m, nil
		}
		m.pxConvs, m.pxCursor, m.pxTeleport, m.pxNote, m.mode = sel, 0, false, "", modePxTarget
		return m, nil
	}
	var cmd tea.Cmd
	m.pxList, cmd = m.pxList.Update(msg)
	return m, cmd
}

func (m model) selectView() string {
	total := len(m.pxList.Items())
	rows := []string{
		accentStyle.Bold(true).Render("Which conversations?"),
		"",
		dimStyle.Render(fmt.Sprintf("%d of %d selected.", len(markedConvs(m.pxList)), total)),
		"",
		m.pxList.View(),
		"",
	}
	if m.pxNote != "" {
		rows = append(rows, errStyle.Render(m.pxNote), "")
	}
	rows = append(rows, keyHint("space", "toggle")+"    "+keyHint("a", "all")+"    "+keyHint("n", "none")+"    "+keyHint("/", "search"),
		keyHint("↵", "continue")+"    "+keyHint("esc", "cancel"))
	return cardStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

// enterAssist switches to the teleport picker over the conversations just
// imported into dir. Nothing is checked yet: teleporting makes a cloud session
// per conversation, which is rarely wanted for all of them.
func (m model) enterAssist(dir string) model {
	m.pxList, m.pxDir, m.pxNote, m.mode = m.newConvList(m.pxConvs, false, assistOverhead), dir, "", modePxAssist
	m.pxQueue = nil
	return m
}

// Lines the rest of each screen uses around its list: the wordmark, the card's
// border and padding, and the text above and below the rows. The list gets what is
// left, so a tall terminal shows many conversations and a short one still works.
const (
	selectOverhead = 14
	assistOverhead = 18
	minPickerRows  = 6
)

// pickerSize returns the list's width and height for this terminal.
func (m model) pickerSize(overhead int) (int, int) {
	w := min(max(m.width-8, 30), 100)
	h := max(m.height-overhead, minPickerRows)
	return w, h
}

// resizePicker refits the open picker after the window changed.
func (m *model) resizePicker() {
	switch m.mode {
	case modePxSelect:
		m.pxList.SetSize(m.pickerSize(selectOverhead))
	case modePxAssist:
		m.pxList.SetSize(m.pickerSize(assistOverhead))
	}
}

// teleportCmd opens Claude Code on one conversation.
func (m model) teleportCmd(c perplexity.Conversation) (tea.Cmd, error) {
	bin, err := exec.LookPath("claude")
	if err != nil {
		return nil, fmt.Errorf("claude is not on your PATH, so it cannot be opened from here")
	}
	return tea.ExecProcess(cloudMoveCmd(bin, m.pxDir, c.ID), func(err error) tea.Msg { return execDoneMsg{err: err} }), nil
}

// cloudMoveCmd opens one session in Claude Code, from the folder it is attached to.
func cloudMoveCmd(bin, dir, sessionID string) *exec.Cmd {
	cmd := exec.Command(bin, "--resume", sessionID)
	cmd.Dir = dir
	return cmd
}

func (m model) handleAssistKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.pxList.FilterState() == list.Filtering {
		var cmd tea.Cmd
		m.pxList, cmd = m.pxList.Update(msg)
		return m, cmd
	}
	switch msg.String() {
	case " ", "space", "x":
		toggleCurrent(&m.pxList)
		return m, nil
	case "a":
		setAllMarks(&m.pxList, true)
		return m, nil
	case "n":
		setAllMarks(&m.pxList, false)
		return m, nil
	case "esc", "q":
		m.mode, m.reload, m.pxQueue = modeList, false, nil
		return m, loadSessions(m.configDir)
	case "enter":
		// Checked rows go one after another; with none checked, just this one.
		queue := markedConvs(m.pxList)
		if len(queue) == 0 {
			it, ok := m.pxList.SelectedItem().(convItem)
			if !ok {
				return m, nil
			}
			queue = []perplexity.Conversation{it.c}
		}
		m.pxQueue = queue
		return m.nextTeleport()
	}
	var cmd tea.Cmd
	m.pxList, cmd = m.pxList.Update(msg)
	return m, cmd
}

func (m model) assistView() string {
	head := lipgloss.JoinVertical(lipgloss.Left,
		accentStyle.Bold(true).Render("Move one to claude.ai"),
		"",
		okStyle.Render("✓ ")+dimStyle.Render(fmt.Sprintf("%d conversations imported into %s", len(m.pxConvs), m.pxDir)),
		okStyle.Render("✓ ")+dimStyle.Render("private GitHub repo ready"),
		"",
		dimStyle.Render("Pick one. Claude Code opens on it; once it has loaded,"),
		dimStyle.Render("type /teleport, then exit it to come back here."),
		"",
	)
	foot := []string{"", keyHint("space", "mark") + "    " + keyHint("a", "all") + "    " + keyHint("n", "none"), keyHint("↵", "open in Claude Code (marked ones in turn)") + "    " + keyHint("/", "search") + "    " + keyHint("esc", "done")}
	if m.pxNote != "" {
		foot = append([]string{"", errStyle.Render(m.pxNote)}, foot...)
	}
	rows := append([]string{head, m.pxList.View()}, foot...)
	return cardStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

// nextTeleport launches Claude Code on the next queued conversation. The queue is
// strictly sequential because each one takes over the terminal.
func (m model) nextTeleport() (tea.Model, tea.Cmd) {
	if len(m.pxQueue) == 0 {
		return m, nil
	}
	c := m.pxQueue[0]
	m.pxQueue = m.pxQueue[1:]
	cmd, err := m.teleportCmd(c)
	if err != nil {
		m.pxNote, m.pxQueue = err.Error(), nil
		return m, nil
	}
	m.pxNote = ""
	return m, cmd
}
