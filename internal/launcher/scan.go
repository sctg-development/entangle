package launcher

import (
	"path/filepath"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	_ "github.com/gowtham-sai-yadav/entangle/internal/agent/claudecode" // registers the Claude Code provider
)

// ScanAll is agent.Scan across every Claude account.
//
// With only the stock ~/.claude it returns exactly what agent.Scan does, so a
// one-account machine sees no change. As soon as a named account exists, the
// Claude Code sessions of all accounts are merged into one list and each is
// tagged with its account.
//
// An explicit config directory (--config-dir) is a statement of intent about one
// directory, so it disables the merge.
func ScanAll(claudeConfigDir string) agent.Inventory {
	scanDir := claudeConfigDir
	if scanDir == "" && envRedirected() {
		// CLAUDE_CONFIG_DIR names a named account, which is listed below on its
		// own: the default account is still ~/.claude.
		if p, err := defaultPaths(); err == nil {
			scanDir = p.ConfigDir
		}
	}
	inv := agent.Scan(scanDir)
	if claudeConfigDir != "" {
		return inv
	}
	infos, err := List()
	if err != nil {
		return inv
	}
	named := false
	for _, i := range infos {
		if i.Nick != DefaultAccount {
			named = true
		}
	}
	if !named {
		return inv
	}

	defDir := ""
	if d, err := Lookup(DefaultAccount); err == nil {
		defDir = d.ConfigDir
	}
	for i := range inv.Sessions {
		if inv.Sessions[i].Provider == agent.ClaudeCode {
			inv.Sessions[i].Account, inv.Sessions[i].AccountDir = DefaultAccount, defDir
		}
	}

	p, ok := agent.Get(agent.ClaudeCode)
	if !ok {
		return inv
	}
	seen := map[string]bool{filepath.Clean(defDir): true}
	added := false
	for _, info := range infos {
		inv.Accounts = append(inv.Accounts, agent.Account{Nick: info.Nick, ConfigDir: info.ConfigDir})
		if info.Nick == DefaultAccount || seen[filepath.Clean(info.ConfigDir)] {
			continue
		}
		seen[filepath.Clean(info.ConfigDir)] = true
		roots, _, err := p.Locate(info.ConfigDir)
		if err != nil {
			inv.Problems = append(inv.Problems, "Claude Code ("+info.Nick+"): "+err.Error())
			continue
		}
		got, err := p.ListSessions(roots)
		if err != nil {
			inv.Problems = append(inv.Problems, "Claude Code ("+info.Nick+"): "+err.Error())
			continue
		}
		for _, s := range got {
			s.Account, s.AccountDir = info.Nick, info.ConfigDir
			inv.Sessions = append(inv.Sessions, s)
			added = true
		}
	}
	if added {
		hasClaude := false
		for _, id := range inv.Present {
			hasClaude = hasClaude || id == agent.ClaudeCode
		}
		if !hasClaude {
			inv.Present = append([]agent.ID{agent.ClaudeCode}, inv.Present...)
		}
		agent.SortSessions(inv.Sessions)
		agent.AssignShortIDs(inv.Sessions, agent.ShortIDMin)
	}
	return inv
}
