package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	"github.com/gowtham-sai-yadav/entangle/internal/perplexity"
	"github.com/gowtham-sai-yadav/entangle/internal/transfer"
)

const pxSample = `{"conversations":[{"context_uuid":"536f575f-e276-46b7-b809-0572b2f29640","context_title":"Géo",
"created_at":"2026-11-22T09:42:13Z","updated_at":"2026-11-22T09:50:00Z",
"entries":[{"query":"q","answer":"a","created_at":"2026-11-22T09:42:13Z","engine_mode":"pro","query_status":"COMPLETED"}]}]}`

func pxModel(t *testing.T, cfg string, roots map[agent.ID]agent.Roots) model {
	t.Helper()
	m := newModel(cfg, transfer.Config{}, "0.6.0", "")
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	mm, _ = mm.(model).Update(sessionsMsg{roots: roots})
	return mm.(model)
}

func TestPerplexityKeyOpensPathPrompt(t *testing.T) {
	m := press(t, pxModel(t, "", nil), "p")
	if m.mode != modePxPath {
		t.Fatalf("mode = %v, want modePxPath", m.mode)
	}
	if !strings.Contains(plain(m.View()), "Perplexity") {
		t.Error("prompt should name Perplexity")
	}
}

func TestPerplexityNeedsAnInstalledTool(t *testing.T) {
	m := pxModel(t, "", nil)
	mm, _ := m.Update(pxLoadedMsg{convs: []perplexity.Conversation{{ID: "x"}}})
	got := mm.(model)
	if got.mode != modeResult || !got.resErr {
		t.Fatalf("want an error result, got mode %v err %v", got.mode, got.resErr)
	}
}

func TestPerplexityImportEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ENTANGLE_INCLUDE_TEMP", "1")
	cfg := filepath.Join(home, "claude")
	if err := os.MkdirAll(filepath.Join(cfg, "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	convs, err := perplexity.Parse([]byte(pxSample))
	if err != nil {
		t.Fatal(err)
	}

	m := pxModel(t, cfg, map[agent.ID]agent.Roots{agent.ClaudeCode: {}})
	mm, _ := m.Update(pxLoadedMsg{convs: convs})
	m = mm.(model)
	if m.mode != modePxSelect {
		t.Fatalf("loading an export should ask which conversations, mode %v", m.mode)
	}
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // everything starts selected
	m = mm.(model)
	if m.mode != modePxTarget || len(m.pxTargets) != 1 {
		t.Fatalf("mode %v, targets %v", m.mode, m.pxTargets)
	}
	if v := plain(m.View()); !strings.Contains(v, "Claude Code") || !strings.Contains(v, "1 Perplexity") {
		t.Errorf("target screen missing info:\n%s", v)
	}

	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(model)
	if m.mode != modeBusy || !m.reload {
		t.Fatalf("enter should start the import: mode %v reload %v", m.mode, m.reload)
	}
	// Run the import command and wait for its result on the model's event channel.
	cmd2 := startPerplexityImport(m.events, mustBound(t, cfg), convs, false)
	cmd2()
	var done doneMsg
	for msg := range m.events {
		if d, ok := msg.(doneMsg); ok {
			done = d
			break
		}
	}
	if done.err != nil || !strings.Contains(done.body, "1 imported") {
		t.Fatalf("import result: %+v", done)
	}
	files, _ := filepath.Glob(filepath.Join(cfg, "projects", "*", "*.jsonl"))
	if len(files) != 1 {
		t.Fatalf("expected one session file, got %v", files)
	}
}

func mustBound(t *testing.T, cfg string) agent.Bound {
	t.Helper()
	b, err := agent.Resolve(agent.ClaudeCode, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTeleportToggleOnlyForClaudeCode(t *testing.T) {
	m := pxModel(t, "", map[agent.ID]agent.Roots{agent.ClaudeCode: {}, agent.Kilo: {}})
	mm, _ := m.Update(pxLoadedMsg{convs: []perplexity.Conversation{{ID: "x", Title: "t"}}})
	mm, _ = mm.(model).Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(model)
	if len(m.pxTargets) != 2 || m.pxTargets[0] != agent.ClaudeCode {
		t.Fatalf("targets %v", m.pxTargets)
	}
	m = press(t, m, "g")
	if !m.pxTeleport || !strings.Contains(plain(m.View()), "moving to claude.ai: on") {
		t.Fatal("g should switch teleport on for Claude Code")
	}
	m = press(t, m, "j") // move to Kilo
	m = press(t, m, "g")
	if !m.pxTeleport {
		t.Error("g must not change anything while another tool is selected")
	}
	if strings.Contains(plain(m.View()), "moving to claude.ai") {
		t.Error("teleport option should be hidden for Kilo")
	}
}

func TestAssistPicksAndReportsMissingClaude(t *testing.T) {
	convs, _ := perplexity.Parse([]byte(pxSample))
	m := pxModel(t, "", map[agent.ID]agent.Roots{agent.ClaudeCode: {}})
	m.pxConvs = convs
	mm, _ := m.Update(doneMsg{title: "ok", assist: "/tmp/perplexity-archive"})
	m = mm.(model)
	if m.mode != modePxAssist {
		t.Fatalf("a teleport-prepared import should open the assistant, mode %v", m.mode)
	}
	if v := plain(m.View()); !strings.Contains(v, "Géo") || !strings.Contains(v, "/teleport") {
		t.Errorf("assistant should list the conversation and say what to type:\n%s", v)
	}

	t.Setenv("PATH", t.TempDir()) // no claude here
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(model)
	if cmd != nil || !strings.Contains(m.pxNote, "claude is not on your PATH") {
		t.Errorf("missing claude must be reported, not crash: cmd=%v note=%q", cmd, m.pxNote)
	}

	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if mm.(model).mode != modeList {
		t.Error("esc should return to the list")
	}
}

func TestImportWithoutTeleportSkipsAssistant(t *testing.T) {
	m := pxModel(t, "", nil)
	mm, _ := m.Update(doneMsg{title: "done", body: "x"})
	if mm.(model).mode != modeResult {
		t.Error("a plain import should show the result screen")
	}
}

func manyConvs() []perplexity.Conversation {
	return []perplexity.Conversation{
		{ID: "a", Title: "alpha", Created: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Turns: []perplexity.Turn{{}}},
		{ID: "b", Title: "bravo", Created: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), Turns: []perplexity.Turn{{}}},
		{ID: "c", Title: "charlie", Created: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), Turns: []perplexity.Turn{{}}},
	}
}

func TestSelectionChoosesWhatIsImported(t *testing.T) {
	m := pxModel(t, "", map[agent.ID]agent.Roots{agent.ClaudeCode: {}})
	mm, _ := m.Update(pxLoadedMsg{convs: manyConvs()})
	m = mm.(model)
	if got := len(markedConvs(m.pxList)); got != 3 {
		t.Fatalf("all should start selected, got %d", got)
	}
	m = press(t, m, "n")
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(model)
	if m.mode != modePxSelect || m.pxNote == "" {
		t.Fatal("continuing with nothing selected must be refused")
	}
	m = press(t, m, " ") // newest row is first: charlie
	m = press(t, m, "j")
	m = press(t, m, "j")
	m = press(t, m, " ") // alpha
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(model)
	if m.mode != modePxTarget || len(m.pxConvs) != 2 || m.pxConvs[0].ID != "a" || m.pxConvs[1].ID != "c" {
		t.Fatalf("want alpha, charlie in import order; mode %v, got %+v", m.mode, m.pxConvs)
	}
}

func TestAssistRunsMarkedConversationsInTurn(t *testing.T) {
	m := pxModel(t, "", nil)
	m.pxConvs = manyConvs()
	m = m.enterAssist("/tmp/x")
	m = press(t, m, "a")
	t.Setenv("PATH", t.TempDir()) // no claude: the queue must stop, not loop
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(model)
	if len(m.pxQueue) != 0 || !strings.Contains(m.pxNote, "claude is not on your PATH") {
		t.Fatalf("queue %v note %q", m.pxQueue, m.pxNote)
	}
	// With a queue pending, a clean exit moves to the next one.
	m.pxQueue = manyConvs()[:2]
	_, cmd := m.Update(execDoneMsg{})
	if cmd != nil {
		t.Error("with claude missing, advancing must report rather than launch")
	}
	m.pxQueue = manyConvs()[:2]
	mm, _ = m.Update(execDoneMsg{err: errors.New("boom")})
	if len(mm.(model).pxQueue) != 0 {
		t.Error("a failure must clear the queue")
	}
}

// TestPickerUsesTheRoomItHas: a tall terminal must show many conversations, not
// the handful a fixed-height list allowed.
func TestPickerUsesTheRoomItHas(t *testing.T) {
	var convs []perplexity.Conversation
	for i := 0; i < 80; i++ {
		convs = append(convs, perplexity.Conversation{
			ID: fmt.Sprintf("c%02d", i), Title: fmt.Sprintf("conv-%02d", i),
			Created: time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC), Turns: []perplexity.Turn{{}},
		})
	}
	visible := func(h int) int {
		m := pxModel(t, "", map[agent.ID]agent.Roots{agent.ClaudeCode: {}})
		mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: h})
		mm, _ = mm.(model).Update(pxLoadedMsg{convs: convs})
		return strings.Count(plain(mm.(model).View()), "conv-")
	}
	tall, short := visible(70), visible(24)
	if tall < 15 {
		t.Errorf("a 70-row terminal shows only %d conversations", tall)
	}
	if short < 3 || short >= tall {
		t.Errorf("short terminal shows %d, tall %d", short, tall)
	}
}

func TestAssistOpensTheLocalSession(t *testing.T) {
	cmd := cloudMoveCmd("claude", "/work/archive", "abc-123")
	got := strings.Join(cmd.Args, " ")
	if got != "claude --resume abc-123" || cmd.Dir != "/work/archive" {
		t.Errorf("got %q in %q; --cloud rejects a local session id", got, cmd.Dir)
	}
}
