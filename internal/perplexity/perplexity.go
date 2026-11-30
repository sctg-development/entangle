// Package perplexity reads the data export Perplexity.ai gives you ("Download
// your data": a zip holding conversations-*.json and a spreadsheet of account
// details) and turns each conversation into a session another coding tool can
// open: Claude Code, or opencode and its fork Kilo Code.
//
// Only the conversations file is read. The spreadsheet holds profile, billing
// and memory rows that have no place in a chat history, so it is never opened.
package perplexity

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Conversation is one Perplexity thread: a title and a run of question/answer
// turns, oldest first.
type Conversation struct {
	ID      string // Perplexity's context_uuid; stable, so re-imports are idempotent
	Title   string
	Created time.Time
	Updated time.Time
	Turns   []Turn
}

// Turn is one question and the answer it received.
type Turn struct {
	Query  string
	Answer string
	Time   time.Time
	Mode   string // Perplexity's engine_mode (pro, reasoning, deep_research, ...)
}

// Messages is how many chat messages the conversation becomes (a question and an
// answer each count).
func (c Conversation) Messages() int { return len(c.Turns) * 2 }

type rawFile struct {
	Conversations []rawConversation `json:"conversations"`
}

type rawConversation struct {
	ContextUUID  string     `json:"context_uuid"`
	ContextTitle string     `json:"context_title"`
	CreatedAt    string     `json:"created_at"`
	UpdatedAt    string     `json:"updated_at"`
	Entries      []rawEntry `json:"entries"`
}

type rawEntry struct {
	Query       string  `json:"query"`
	Answer      *string `json:"answer"`
	CreatedAt   string  `json:"created_at"`
	EngineMode  *string `json:"engine_mode"`
	QueryStatus string  `json:"query_status"`
}

// Load reads an export from the zip Perplexity sends, from the conversations
// JSON inside it, or from a folder where that zip was extracted.
func Load(path string) ([]Conversation, error) {
	data, err := readConversationsJSON(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

func readConversationsJSON(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	switch {
	case fi.IsDir():
		m, _ := filepath.Glob(filepath.Join(path, "conversations*.json"))
		if len(m) == 0 {
			return nil, fmt.Errorf("no conversations-*.json in %s", path)
		}
		sort.Strings(m)
		return os.ReadFile(m[len(m)-1])
	case strings.EqualFold(filepath.Ext(path), ".zip"):
		zr, err := zip.OpenReader(path)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", path, err)
		}
		defer zr.Close()
		for _, f := range zr.File {
			base := filepath.Base(f.Name)
			if strings.HasPrefix(base, "conversations") && strings.HasSuffix(base, ".json") {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(rc)
			}
		}
		return nil, errors.New("this zip has no conversations-*.json; is it a Perplexity data export?")
	default:
		return os.ReadFile(path)
	}
}

// Parse decodes the conversations JSON. Conversations with nothing answerable in
// them are dropped, and the result is ordered oldest first.
func Parse(data []byte) ([]Conversation, error) {
	var f rawFile
	if err := json.Unmarshal(data, &f); err != nil {
		// Tolerate a bare array, in case the wrapper object goes away.
		var arr []rawConversation
		if json.Unmarshal(data, &arr) != nil {
			return nil, fmt.Errorf("not a Perplexity conversations file: %w", err)
		}
		f.Conversations = arr
	}
	var out []Conversation
	for _, rc := range f.Conversations {
		if rc.ContextUUID == "" {
			continue
		}
		c := Conversation{
			ID:      rc.ContextUUID,
			Title:   cleanTitle(rc.ContextTitle),
			Created: parseTime(rc.CreatedAt),
			Updated: parseTime(rc.UpdatedAt),
		}
		for _, e := range rc.Entries {
			// A question still PENDING when the export was taken has no answer.
			// Keeping it would leave a user message with nothing after it.
			if e.Answer == nil || strings.TrimSpace(*e.Answer) == "" || strings.TrimSpace(e.Query) == "" {
				continue
			}
			t := Turn{Query: e.Query, Answer: *e.Answer, Time: parseTime(e.CreatedAt)}
			if e.EngineMode != nil {
				t.Mode = *e.EngineMode
			}
			c.Turns = append(c.Turns, t)
		}
		if len(c.Turns) == 0 {
			continue
		}
		// Keep turns chronological and guarantee strictly increasing times, so the
		// target tool never sees two messages claiming the same instant.
		sort.SliceStable(c.Turns, func(i, j int) bool { return c.Turns[i].Time.Before(c.Turns[j].Time) })
		if c.Created.IsZero() {
			c.Created = c.Turns[0].Time
		}
		if c.Updated.IsZero() {
			c.Updated = c.Turns[len(c.Turns)-1].Time
		}
		if c.Title == "" {
			c.Title = cleanTitle(c.Turns[0].Query)
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out, nil
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

const titleMax = 80

func cleanTitle(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			r := []rune(line)
			if len(r) > titleMax {
				return strings.TrimSpace(string(r[:titleMax])) + "…"
			}
			return line
		}
	}
	return ""
}

// Filter keeps conversations whose title or text contains needle (any case).
func Filter(in []Conversation, needle string) []Conversation {
	needle = strings.ToLower(strings.TrimSpace(needle))
	if needle == "" {
		return in
	}
	var out []Conversation
	for _, c := range in {
		if strings.Contains(strings.ToLower(c.Title), needle) {
			out = append(out, c)
			continue
		}
		for _, t := range c.Turns {
			if strings.Contains(strings.ToLower(t.Query), needle) || strings.Contains(strings.ToLower(t.Answer), needle) {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// stamp returns the time of message n in a conversation: strictly increasing,
// one millisecond apart at minimum, anchored to the turn's real time.
func (c Conversation) stamp(turn, role int) time.Time {
	base := c.Turns[turn].Time
	if base.IsZero() {
		base = c.Created
	}
	return base.Add(time.Duration(role) * time.Millisecond)
}
