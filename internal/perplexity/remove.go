package perplexity

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gowtham-sai-yadav/entangle/internal/paths"
)

// RemoveStatus is what Remove did with one conversation.
type RemoveStatus int

const (
	Removed RemoveStatus = iota
	NotThere
	// Continued means the session has messages beyond the import, so it holds work
	// that cannot be rebuilt from the export. It is left alone.
	Continued
)

// RemoveClaude deletes the Claude Code session a conversation was imported as,
// but only while its messages are still exactly the imported ones. Claude Code's
// own bookkeeping lines (titles, modes, cost) do not count as work.
func RemoveClaude(projectsDir, project string, c Conversation) (RemoveStatus, error) {
	file := filepath.Join(projectsDir, paths.Encode(project), c.ID+".jsonl")
	f, err := os.Open(file)
	if os.IsNotExist(err) {
		return NotThere, nil
	}
	if err != nil {
		return NotThere, err
	}

	ours := map[string]bool{}
	for i := range c.Turns {
		ours[uuidFrom(fmt.Sprintf("%s/%d/user", c.ID, i))] = true
		ours[uuidFrom(fmt.Sprintf("%s/%d/assistant", c.ID, i))] = true
	}
	pristine := true
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 256<<20)
	for sc.Scan() {
		var rec struct {
			Type string `json:"type"`
			UUID string `json:"uuid"`
		}
		if json.Unmarshal(sc.Bytes(), &rec) != nil {
			continue
		}
		if (rec.Type == "user" || rec.Type == "assistant") && !ours[rec.UUID] {
			pristine = false
			break
		}
	}
	scanErr := sc.Err()
	f.Close()
	if scanErr != nil {
		return NotThere, scanErr
	}
	if !pristine {
		return Continued, nil
	}
	if err := os.Remove(file); err != nil {
		return NotThere, err
	}
	// Claude Code keeps a folder per session next to the file for its own state.
	_ = os.RemoveAll(filepath.Join(projectsDir, paths.Encode(project), c.ID))
	// Tidy the project folder once nothing is left in it.
	_ = os.Remove(filepath.Join(projectsDir, paths.Encode(project)))
	return Removed, nil
}
