package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	"github.com/gowtham-sai-yadav/entangle/internal/agent/claudecode"
	"github.com/gowtham-sai-yadav/entangle/internal/perplexity"
)

// runImportPerplexity turns a Perplexity.ai data export into sessions of a coding
// tool, so old research threads can be reopened and continued there.
func runImportPerplexity(args []string) error {
	fs := flag.NewFlagSet("import-perplexity", flag.ContinueOnError)
	to := fs.String("to", "claude", "target tool: claude, kilo or opencode")
	project := fs.String("project", "", "folder the sessions are attached to (default ~/Perplexity)")
	cfg := fs.String("config-dir", "", "override the target tool's config dir")
	match := fs.String("match", "", "only conversations whose title or text contains this")
	limit := fs.Int("limit", 0, "only the N most recent conversations")
	list := fs.Bool("list", false, "list the conversations in the export and stop")
	dry := fs.Bool("dry-run", false, "show what would be imported without writing anything")
	overwrite := fs.Bool("overwrite", false, "replace sessions imported earlier (claude only; kilo/opencode always skip)")
	yes := fs.Bool("yes", false, "skip the confirmation prompt")
	remove := fs.Bool("remove", false, "undo an earlier import: delete the sessions this export created (claude only; sessions you continued are kept)")
	teleport := fs.Bool("teleport", false, "prepare the sessions for moving to claude.ai (the move itself is done in Claude Code): attach them to a private GitHub repo made with gh (claude only)")
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: entangle import-perplexity <export.zip | conversations.json | folder> [--to claude|kilo|opencode]")
	}

	convs, err := perplexity.Load(pos[0])
	if err != nil {
		return err
	}
	convs = perplexity.Filter(convs, *match)
	if *limit > 0 && len(convs) > *limit {
		convs = convs[len(convs)-*limit:] // Load orders oldest first
	}
	if len(convs) == 0 {
		fmt.Println("No conversations to import.")
		return nil
	}

	if *list {
		tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "STARTED\tMSGS\tTITLE")
		for _, c := range convs {
			fmt.Fprintf(tw, "%s\t%d\t%s\n", c.Created.Format("2006-01-02"), c.Messages(), c.Title)
		}
		tw.Flush()
		fmt.Printf("\n%d conversation(s).\n", len(convs))
		return nil
	}

	var toolID agent.ID
	switch strings.ToLower(*to) {
	case "claude", "claude-code":
		toolID = agent.ClaudeCode
	case "kilo":
		toolID = agent.Kilo
	case "opencode":
		toolID = agent.OpenCode
	default:
		return fmt.Errorf("unknown --to %q (use claude, kilo or opencode)", *to)
	}
	bound, err := agent.Resolve(toolID, *cfg)
	if err != nil {
		return err
	}

	if *teleport && toolID != agent.ClaudeCode {
		return fmt.Errorf("--teleport only applies to Claude Code")
	}
	dir := *project
	if dir == "" {
		if *teleport {
			dir, err = perplexity.DefaultAnchorDir()
		} else {
			dir, err = perplexity.DefaultProject()
		}
		if err != nil {
			return err
		}
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return err
	}

	if *remove {
		return removeImported(bound, convs, dir, *yes, *dry)
	}

	fmt.Printf("%d Perplexity conversation(s) -> %s, attached to %s\n", len(convs), bound.Provider.DisplayName(), dir)
	if *teleport {
		fmt.Println("Teleport: that folder will be a checkout of a private GitHub repository (made with gh if it does not exist).")
		fmt.Println("The repository holds no conversations; they stay in Claude Code's own folder.")
	}
	if *dry {
		fmt.Println("Dry run - nothing was written.")
		return nil
	}
	if !*yes && !confirm("Import them?") {
		fmt.Println("Aborted - nothing was written.")
		return nil
	}
	if *teleport {
		a, err := perplexity.PrepareAnchor(dir)
		if err != nil {
			return err
		}
		if a.Created {
			fmt.Println("Created private repository", a.Remote)
		}
	}

	sum, err := perplexity.Import(bound, convs, dir, *overwrite, func(done, total int) {
		if done%10 == 0 && done < total {
			fmt.Printf("  %d/%d...\n", done, total)
		}
	})
	if err != nil {
		return err
	}
	for _, e := range sum.Errors {
		fmt.Println("  failed  ", e)
	}
	fmt.Printf("\nImported %d, skipped %d already there, %d failed.\n", sum.Done, sum.Skipped, sum.Failed)
	if sum.Done > 0 {
		if *teleport {
			fmt.Println(perplexity.TeleportSteps(dir))
		} else {
			fmt.Println("Open one with:", perplexity.ResumeHint(toolID, dir))
		}
	}
	if sum.Failed > 0 {
		return fmt.Errorf("%d conversation(s) failed", sum.Failed)
	}
	return nil
}

// removeImported undoes an import into Claude Code. It only touches sessions whose
// messages are still the imported ones; anything continued since is reported and
// kept, because that is work the export cannot restore.
func removeImported(bound agent.Bound, convs []perplexity.Conversation, dir string, yes, dry bool) error {
	if bound.Provider.ID() != agent.ClaudeCode {
		return fmt.Errorf("--remove only supports Claude Code; delete %s sessions from inside the tool", bound.Provider.DisplayName())
	}
	projects := claudecode.Unwrap(bound.Roots).ProjectsDir
	fmt.Printf("Remove the Perplexity sessions imported from this export out of %s (project %s).\n", bound.Provider.DisplayName(), dir)
	if dry {
		fmt.Println("Dry run - nothing was removed.")
		return nil
	}
	if !yes && !confirm("Delete them? (the export itself is untouched, so you can import again)") {
		fmt.Println("Aborted - nothing was removed.")
		return nil
	}
	var removed, absent, kept int
	for _, c := range convs {
		st, err := perplexity.RemoveClaude(projects, dir, c)
		if err != nil {
			fmt.Printf("  failed  %s: %v\n", c.Title, err)
			continue
		}
		switch st {
		case perplexity.Removed:
			removed++
		case perplexity.Continued:
			kept++
			fmt.Printf("  kept    %s (you continued it)\n", c.Title)
		default:
			absent++
		}
	}
	fmt.Printf("\nRemoved %d, %d were not imported, %d kept.\n", removed, absent, kept)
	return nil
}
