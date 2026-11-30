package perplexity

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	"github.com/gowtham-sai-yadav/entangle/internal/agent/claudecode"
)

// Targets are the tools a Perplexity history can be imported into, in the order
// they are offered.
var Targets = []agent.ID{agent.ClaudeCode, agent.Kilo, agent.OpenCode}

// DefaultProject is the folder imported sessions are attached to when the user
// names none. A dedicated folder keeps hundreds of old chats out of the history
// of real projects.
func DefaultProject() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Perplexity"), nil
}

// Summary reports what an import did.
type Summary struct {
	Done, Skipped, Failed int
	Errors                []string // one line per failure
}

// ResumeHint is what to type to open the imported sessions.
func ResumeHint(tool agent.ID, project string) string {
	if tool == agent.ClaudeCode {
		return fmt.Sprintf("cd %q && claude --resume", project)
	}
	return fmt.Sprintf("cd %q && %s", project, tool)
}

// Import writes every conversation into the tool bound by b, attached to project
// (created if missing). progress, if set, is called after each conversation with
// how many have been handled so far. Conversations that fail are recorded in the
// summary rather than stopping the run.
func Import(b agent.Bound, convs []Conversation, project string, overwrite bool, progress func(done, total int)) (Summary, error) {
	var sum Summary
	if err := os.MkdirAll(project, 0o755); err != nil {
		return sum, err
	}
	step := func(i int) {
		if progress != nil {
			progress(i+1, len(convs))
		}
	}
	fail := func(c Conversation, err error) {
		sum.Failed++
		sum.Errors = append(sum.Errors, fmt.Sprintf("%s: %v", c.Title, err))
	}

	switch b.Provider.ID() {
	case agent.ClaudeCode:
		projects := claudecode.Unwrap(b.Roots).ProjectsDir
		ver := claudeVersion()
		for i, c := range convs {
			res, err := WriteClaude(projects, project, ver, c, overwrite)
			switch {
			case err != nil:
				fail(c, err)
			case res.Skipped:
				sum.Skipped++
			default:
				sum.Done++
			}
			step(i)
		}
	default:
		sh, ok := agent.SharerFor(b.Provider)
		if !ok {
			return sum, fmt.Errorf("%s cannot import sessions", b.Provider.DisplayName())
		}
		have := map[string]bool{}
		if existing, err := b.Provider.ListSessions(b.Roots); err == nil {
			for _, s := range existing {
				have[s.ID] = true
			}
		}
		for i, c := range convs {
			if have[OpenCodeID(c)] {
				sum.Skipped++
				step(i)
				continue
			}
			doc, err := BuildOpenCode(c, project)
			if err == nil {
				_, err = sh.Unpack(b.Roots, []agent.Entry{{Name: sh.BundlePrefix() + "session.json", Data: doc}}, project)
			}
			if err != nil {
				fail(c, err)
			} else {
				sum.Done++
			}
			step(i)
		}
	}
	return sum, nil
}

// claudeVersion asks the installed claude for its version, which each session
// line records. A fallback keeps the import working without it.
func claudeVersion() string {
	const fallback = "2.1.0"
	bin, err := exec.LookPath("claude")
	if err != nil {
		return fallback
	}
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		return fallback
	}
	if f := strings.Fields(string(out)); len(f) > 0 {
		return f[0]
	}
	return fallback
}
