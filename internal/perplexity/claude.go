package perplexity

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gowtham-sai-yadav/entangle/internal/paths"
)

// ClaudeResult reports what writing one conversation did.
type ClaudeResult struct {
	SessionID string
	Path      string
	Skipped   bool // already imported earlier
}

// WriteClaude writes the conversation as a Claude Code session under
// projectsDir, attached to project (an absolute directory). It resumes with
// `claude --resume <id>` from that directory.
//
// The session id is derived from Perplexity's own id, so running the import
// again leaves existing sessions alone unless overwrite is set.
func WriteClaude(projectsDir, project, claudeVersion string, c Conversation, overwrite bool) (ClaudeResult, error) {
	id := c.ID // already a UUID, which is what Claude Code names sessions with
	dir := filepath.Join(projectsDir, paths.Encode(project))
	file := filepath.Join(dir, id+".jsonl")
	res := ClaudeResult{SessionID: id, Path: file}

	if _, err := os.Stat(file); err == nil && !overwrite {
		res.Skipped = true
		return res, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return res, err
	}

	// Write beside the target and rename, so an interrupted import never leaves a
	// half-written session that Claude Code would try to resume.
	tmp, err := os.CreateTemp(dir, ".entangle-*.tmp")
	if err != nil {
		return res, err
	}
	defer os.Remove(tmp.Name())
	w := bufio.NewWriter(tmp)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)

	parent := any(nil)
	emit := func(rec map[string]any) error {
		return enc.Encode(rec)
	}
	for i, t := range c.Turns {
		uid := uuidFrom(fmt.Sprintf("%s/%d/user", c.ID, i))
		if err := emit(map[string]any{
			"parentUuid":  parent,
			"isSidechain": false,
			"type":        "user",
			"message": map[string]any{
				"role":    "user",
				"content": []map[string]any{{"type": "text", "text": t.Query}},
			},
			"uuid":           uid,
			"timestamp":      c.stamp(i, 0).UTC().Format("2006-01-02T15:04:05.000Z"),
			"userType":       "external",
			"entrypoint":     "cli",
			"cwd":            project,
			"sessionId":      id,
			"version":        claudeVersion,
			"gitBranch":      "",
			"permissionMode": "default",
		}); err != nil {
			tmp.Close()
			return res, err
		}
		aid := uuidFrom(fmt.Sprintf("%s/%d/assistant", c.ID, i))
		model := "perplexity"
		if t.Mode != "" {
			model += "-" + t.Mode
		}
		if err := emit(map[string]any{
			"parentUuid":  uid,
			"isSidechain": false,
			"type":        "assistant",
			"message": map[string]any{
				"id":            "msg_" + hashChars(aid, 24),
				"type":          "message",
				"role":          "assistant",
				"model":         model,
				"content":       []map[string]any{{"type": "text", "text": t.Answer}},
				"stop_reason":   "end_turn",
				"stop_sequence": nil,
				"usage":         map[string]any{"input_tokens": 0, "output_tokens": 0},
			},
			"uuid":       aid,
			"timestamp":  c.stamp(i, 1).UTC().Format("2006-01-02T15:04:05.000Z"),
			"userType":   "external",
			"entrypoint": "cli",
			"cwd":        project,
			"sessionId":  id,
			"version":    claudeVersion,
			"gitBranch":  "",
		}); err != nil {
			tmp.Close()
			return res, err
		}
		parent = aid
	}
	// Claude Code's picker prefers a stored title over the first prompt.
	if err := emit(map[string]any{"type": "ai-title", "aiTitle": c.Title, "sessionId": id}); err != nil {
		tmp.Close()
		return res, err
	}
	if err := w.Flush(); err != nil {
		tmp.Close()
		return res, err
	}
	if err := tmp.Close(); err != nil {
		return res, err
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return res, err
	}
	// Sort by when the conversation was last active, not by when it was imported.
	if !c.Updated.IsZero() {
		_ = os.Chtimes(file, c.Updated, c.Updated)
	}
	return res, nil
}
