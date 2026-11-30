package perplexity

import (
	"encoding/json"
	"fmt"
)

// Provider names recorded on imported messages. They only label where the text
// came from; whichever model the user continues with is chosen in the tool.
const providerID = "perplexity"

// OpenCodeID returns the session id an opencode/Kilo import of c will have.
// Callers use it to skip conversations that are already there.
//
// opencode ids are "ses_" then twelve hex digits and fourteen base62 characters.
// The hex part carries the creation time, which is what keeps ids ordered.
func OpenCodeID(c Conversation) string {
	return fmt.Sprintf("ses_%012x%s", c.Created.UnixMilli(), hashChars(c.ID, 14))
}

// BuildOpenCode renders c in the JSON shape `opencode export` writes and
// `opencode import` reads, which Kilo Code's CLI shares. project is the
// directory the session is meant to belong to; the importer re-homes it to the
// directory it is run from anyway.
func BuildOpenCode(c Conversation, project string) ([]byte, error) {
	sid := OpenCodeID(c)
	ms := func(i, role int) int64 { return c.stamp(i, role).UnixMilli() }

	type m = map[string]any
	var msgs []m
	for i, t := range c.Turns {
		model := modelName(t)
		uid := oid("msg_", ms(i, 0), 0, fmt.Sprintf("%s/%d/u", c.ID, i))
		aid := oid("msg_", ms(i, 1), 1, fmt.Sprintf("%s/%d/a", c.ID, i))
		upart := oid("prt_", ms(i, 0), 0, fmt.Sprintf("%s/%d/up", c.ID, i))
		apart := oid("prt_", ms(i, 1), 1, fmt.Sprintf("%s/%d/ap", c.ID, i))

		msgs = append(msgs, m{
			"info": m{
				"role":      "user",
				"time":      m{"created": ms(i, 0)},
				"agent":     "code",
				"model":     m{"providerID": providerID, "modelID": model},
				"summary":   m{"diffs": []any{}},
				"id":        uid,
				"sessionID": sid,
			},
			"parts": []m{{
				"type": "text", "text": t.Query,
				"id":        upart,
				"sessionID": sid, "messageID": uid,
			}},
		})
		msgs = append(msgs, m{
			"info": m{
				"parentID":   uid,
				"role":       "assistant",
				"mode":       "code",
				"agent":      "code",
				"path":       m{"cwd": project, "root": project},
				"cost":       0,
				"tokens":     m{"total": 0, "input": 0, "output": 0, "reasoning": 0, "cache": m{"write": 0, "read": 0}},
				"modelID":    model,
				"providerID": providerID,
				"time":       m{"created": ms(i, 1), "completed": ms(i, 1)},
				"finish":     "stop",
				"id":         aid,
				"sessionID":  sid,
			},
			"parts": []m{{
				"type": "text", "text": t.Answer,
				"time":      m{"start": ms(i, 1), "end": ms(i, 1)},
				"id":        apart,
				"sessionID": sid, "messageID": aid,
			}},
		})
	}

	last := len(c.Turns) - 1
	doc := m{
		"info": m{
			"id":        sid,
			"slug":      "perplexity-" + hashChars(c.ID, 6),
			"projectID": hashChars("project/"+project, 40),
			"directory": project,
			"path":      "",
			"title":     c.Title,
			"agent":     "code",
			"model":     m{"id": modelName(c.Turns[last]), "providerID": providerID},
			"version":   "entangle-import",
			"summary":   m{"additions": 0, "deletions": 0, "files": 0},
			"cost":      0,
			"tokens":    m{"input": 0, "output": 0, "reasoning": 0, "cache": m{"read": 0, "write": 0}},
			"time":      m{"created": c.Created.UnixMilli(), "updated": c.Updated.UnixMilli()},
		},
		"messages": msgs,
	}
	return json.MarshalIndent(doc, "", " ")
}

// oid builds a message or part id. The twelve hex digits are the creation time in
// milliseconds and the next four a per-turn counter, so ids sort in conversation
// order, which is how the tool sequences a session's messages.
func oid(prefix string, ms int64, n int, seed string) string {
	return fmt.Sprintf("%s%012x%04x%s", prefix, ms, n, hashChars(seed, 10))
}

func modelName(t Turn) string {
	if t.Mode == "" {
		return "default"
	}
	return t.Mode
}
