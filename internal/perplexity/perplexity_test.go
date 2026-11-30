package perplexity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
)

const sample = `{"conversations":[
 {"context_uuid":"536f575f-e276-46b7-b809-0572b2f29640","context_title":"Géo\nsecond line",
  "created_at":"2026-11-22T09:42:13.463968Z","updated_at":"2026-11-24T10:56:21.432880Z",
  "entries":[
   {"query":"second","answer":"réponse 2","created_at":"2026-11-22T10:00:00Z","engine_mode":"pro","query_status":"COMPLETED"},
   {"query":"first","answer":"réponse 1","created_at":"2026-11-22T09:42:13Z","engine_mode":null,"query_status":"COMPLETED"},
   {"query":"pending","answer":"","created_at":"2026-11-22T11:00:00Z","engine_mode":null,"query_status":"PENDING"}
  ]},
 {"context_uuid":"11111111-1111-4111-8111-111111111111","context_title":"only pending","created_at":"2026-01-01T00:00:00Z",
  "entries":[{"query":"q","answer":null,"created_at":"2026-01-01T00:00:00Z","query_status":"PENDING"}]}
]}`

func TestParseDropsUnanswered(t *testing.T) {
	cs, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 {
		t.Fatalf("want 1 conversation, got %d", len(cs))
	}
	c := cs[0]
	if c.Title != "Géo" {
		t.Errorf("title = %q", c.Title)
	}
	if len(c.Turns) != 2 || c.Turns[0].Query != "first" || c.Turns[1].Query != "second" {
		t.Errorf("turns not chronological/filtered: %+v", c.Turns)
	}
	if c.Messages() != 4 {
		t.Errorf("messages = %d", c.Messages())
	}
}

func TestLoadFromFileAndFolder(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "conversations-1.json")
	if err := os.WriteFile(f, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{f, dir} {
		cs, err := Load(p)
		if err != nil || len(cs) != 1 {
			t.Fatalf("Load(%s): %v, %d", p, err, len(cs))
		}
	}
}

func TestFilter(t *testing.T) {
	cs, _ := Parse([]byte(sample))
	if len(Filter(cs, "RÉPONSE 2")) != 1 || len(Filter(cs, "absent")) != 0 || len(Filter(cs, "")) != 1 {
		t.Error("filter misbehaves")
	}
}

func TestWriteClaudeIsReadableAndIdempotent(t *testing.T) {
	t.Setenv("ENTANGLE_INCLUDE_TEMP", "1") // t.TempDir lives in a temp folder, which listing hides by default
	cs, _ := Parse([]byte(sample))
	root := t.TempDir()
	projects := filepath.Join(root, "projects")
	proj := filepath.Join(root, "work")

	res, err := WriteClaude(projects, proj, "2.1.0", cs[0], false)
	if err != nil || res.Skipped {
		t.Fatalf("first write: %+v %v", res, err)
	}
	again, err := WriteClaude(projects, proj, "2.1.0", cs[0], false)
	if err != nil || !again.Skipped {
		t.Fatalf("second write should skip: %+v %v", again, err)
	}

	msgs, title := claudeMeta(t, res.Path)
	if msgs != 4 {
		t.Errorf("messages = %d", msgs)
	}
	if !strings.HasPrefix(title, "first") {
		t.Errorf("title = %q", title)
	}
	// The parent chain must be unbroken, or Claude Code resumes a truncated history.
	var prev any
	for _, rec := range readJSONL(t, res.Path) {
		if rec["type"] != "user" && rec["type"] != "assistant" {
			continue
		}
		if rec["parentUuid"] != prev {
			t.Fatalf("broken chain at %v: parent %v, want %v", rec["uuid"], rec["parentUuid"], prev)
		}
		prev = rec["uuid"]
	}
}

func claudeMeta(t *testing.T, path string) (int, string) {
	t.Helper()
	ss, err := claudedir.ListSessions(claudedir.Paths{ProjectsDir: filepath.Dir(filepath.Dir(path))})
	if err != nil || len(ss) != 1 {
		t.Fatalf("ListSessions: %v %d", err, len(ss))
	}
	return ss[0].Messages, ss[0].Title
}

func readJSONL(t *testing.T, path string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("bad line %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func TestBuildOpenCode(t *testing.T) {
	cs, _ := Parse([]byte(sample))
	raw, err := BuildOpenCode(cs[0], "/work")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Info     struct{ ID string }
		Messages []struct {
			Info  struct{ ID, Role string }
			Parts []struct{ Type, Text string }
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Info.ID != OpenCodeID(cs[0]) || !strings.HasPrefix(doc.Info.ID, "ses_") || len(doc.Info.ID) != 30 {
		t.Errorf("session id %q", doc.Info.ID)
	}
	if len(doc.Messages) != 4 {
		t.Fatalf("messages = %d", len(doc.Messages))
	}
	ids := make([]string, len(doc.Messages))
	for i, m := range doc.Messages {
		ids[i] = m.Info.ID
		if m.Parts[0].Text == "" {
			t.Errorf("message %d has no text", i)
		}
	}
	if !sort.StringsAreSorted(ids) {
		t.Errorf("message ids must sort in conversation order: %v", ids)
	}
	if doc.Messages[0].Info.Role != "user" || doc.Messages[1].Info.Role != "assistant" {
		t.Error("roles must alternate user/assistant")
	}
}

func TestRemoveClaudeKeepsContinuedSessions(t *testing.T) {
	t.Setenv("ENTANGLE_INCLUDE_TEMP", "1")
	cs, _ := Parse([]byte(sample))
	root := t.TempDir()
	projects, proj := filepath.Join(root, "projects"), filepath.Join(root, "work")

	if st, _ := RemoveClaude(projects, proj, cs[0]); st != NotThere {
		t.Fatalf("nothing imported yet, got %v", st)
	}
	res, _ := WriteClaude(projects, proj, "2.1.0", cs[0], false)
	// Bookkeeping lines Claude Code adds on open must not protect the session.
	f, _ := os.OpenFile(res.Path, os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(`{"type":"cost-state","sessionId":"x"}` + "\n")
	f.Close()
	if st, err := RemoveClaude(projects, proj, cs[0]); err != nil || st != Removed {
		t.Fatalf("pristine session: %v %v", st, err)
	}
	if _, err := os.Stat(res.Path); !os.IsNotExist(err) {
		t.Error("file should be gone")
	}

	// A message added by the user means real work: keep it.
	res, _ = WriteClaude(projects, proj, "2.1.0", cs[0], false)
	f, _ = os.OpenFile(res.Path, os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(`{"type":"user","uuid":"new-one","message":{"role":"user","content":"more"}}` + "\n")
	f.Close()
	if st, _ := RemoveClaude(projects, proj, cs[0]); st != Continued {
		t.Fatalf("continued session must be kept, got %v", st)
	}
	if _, err := os.Stat(res.Path); err != nil {
		t.Error("continued session was deleted")
	}
}
