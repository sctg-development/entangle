package launcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Account management: create an empty account, rename one, delete one.
//
// All three operate on the named accounts under Root() only. The reserved
// "default" account is the user's real ~/.claude, which entangle does not own,
// so it can never be moved, deleted or "created"; "renaming" it only sets an
// alias stored in its .entangle.json (see config.go).

// errDefaultAccount is returned whenever an operation targets "default".
var errDefaultAccount = errors.New(`the "default" account is your regular ~/.claude directory; entangle never renames or deletes it`)

// accountBase returns the directory that holds everything of a named account
// (<Root>/<nick>), after checking that it really is a direct child of Root().
//
// The double check (ValidName and a containment test) matters because the
// result is handed to os.RemoveAll: a bug in name validation must not be able
// to turn into "delete something outside the accounts folder".
func accountBase(nick string) (string, error) {
	if nick == DefaultAccount {
		return "", errDefaultAccount
	}
	if err := ValidName(nick); err != nil {
		return "", err
	}
	root, err := Root()
	if err != nil {
		return "", err
	}
	base := filepath.Join(root, nick)
	if filepath.Dir(filepath.Clean(base)) != filepath.Clean(root) {
		return "", fmt.Errorf("refusing account location %q", base)
	}
	return base, nil
}

// CreateEmpty creates a new, empty named account (config, VS Code and desktop
// directories, no login, no sessions). Unlike Create it refuses an existing
// name, so a typo cannot silently "succeed" on someone else's account.
func CreateEmpty(nick string) (Account, error) {
	if _, err := accountBase(nick); err != nil {
		return Account{}, err
	}
	if aliasOwner(nick) {
		return Account{}, fmt.Errorf("%q is the alias of the default account", nick)
	}
	a, err := Lookup(nick)
	if err != nil {
		return Account{}, err
	}
	base, _ := accountBase(nick)
	// Any leftover directory counts as taken, even one without a config dir:
	// List() would not show it, but reusing it would mix old and new data.
	if _, err := os.Stat(base); err == nil {
		return Account{}, fmt.Errorf("an account named %q already exists", nick)
	}
	if err := Create(a); err != nil {
		return Account{}, err
	}
	a.Exists = true
	return a, nil
}

// Rename renames the named account oldNick to newNick by moving its whole
// directory, so the login, the sessions and the VS Code / desktop profiles all
// follow.
//
// The Dock apps / Start-menu shortcuts of the old name embed it and would stop
// working, so they are removed and, if there were any, regenerated for the new
// name. The returned note says what happened to them ("" when there were none).
//
// Edge cases: either name being "default", an invalid new name, a missing old
// account and an already-used new name are all errors and change nothing.
func Rename(oldNick, newNick string) (note string, err error) {
	if oldNick == DefaultAccount || aliasOwner(oldNick) {
		return renameDefault(newNick)
	}
	if aliasOwner(newNick) {
		return "", fmt.Errorf("%q is the alias of the default account", newNick)
	}
	oldBase, err := accountBase(oldNick)
	if err != nil {
		return "", err
	}
	newBase, err := accountBase(newNick)
	if err != nil {
		return "", err
	}
	if oldNick == newNick {
		return "", errors.New("the new name is the same as the current one")
	}
	if !dirExists(oldBase) {
		return "", fmt.Errorf("account %q does not exist", oldNick)
	}
	// Case-insensitive file systems (macOS, Windows) treat "Work" and "work" as
	// one directory; os.Rename would silently succeed in-place there, which is
	// fine, but a genuine clash must be refused first.
	if _, err := os.Stat(newBase); err == nil && !strings.EqualFold(oldNick, newNick) {
		return "", fmt.Errorf("an account named %q already exists", newNick)
	}
	if err := os.Rename(oldBase, newBase); err != nil {
		return "", err
	}
	return refreshDock(oldNick, newNick), nil
}

// renameDefault gives the default account an alias instead of renaming it:
// ~/.claude cannot move (Claude Code and VS Code expect it there), so the new
// name is stored in ~/.claude/.entangle.json and shown wherever the account is
// listed. Renaming it to "default" clears the alias.
func renameDefault(alias string) (string, error) {
	if alias == DefaultAccount {
		return "The alias of the default account was cleared.", SetAlias(DefaultAccount, "")
	}
	if err := ValidName(alias); err != nil {
		return "", err
	}
	// The alias must stay unambiguous with real account directories.
	if root, err := Root(); err == nil && dirExists(filepath.Join(root, alias)) {
		return "", fmt.Errorf("an account named %q already exists", alias)
	}
	if err := SetAlias(DefaultAccount, alias); err != nil {
		return "", err
	}
	return `The default account (~/.claude) keeps its directory; "` + alias + `" is stored as its alias in ` + ConfigFileName + ".", nil
}

// refreshDock replaces the launchers of oldNick with ones for newNick. Dock
// integration only exists on macOS and Windows and is entirely optional, so
// every failure here degrades to a note instead of failing the rename.
func refreshDock(oldNick, newNick string) string {
	gone, err := RemoveDock([]string{oldNick})
	if err != nil || len(gone) == 0 {
		return "" // no dock on this system, or none was ever made
	}
	if _, err := InstallDock([]string{newNick}); err != nil {
		return fmt.Sprintf("The old Dock/Start-menu launchers were removed but new ones could not be created (%v). Run: entangle --launch-claude --dock --account %s", err, newNick)
	}
	return "The Dock/Start-menu launchers were recreated under the new name."
}

// Delete permanently removes a named account: its login, every session of
// that account, and its VS Code and desktop profiles. It cannot be undone.
//
// Callers must obtain an explicit confirmation from the user BEFORE calling it
// (see ConfirmedBy); this function deliberately does not prompt, so that every
// front end (CLI, cockpit, web page) can ask in its own way.
//
// Its Dock/Start-menu launchers are removed too. The returned note mentions
// them when that step failed.
func Delete(nick string) (note string, err error) {
	if aliasOwner(nick) {
		return "", errDefaultAccount
	}
	base, err := accountBase(nick)
	if err != nil {
		return "", err
	}
	if !dirExists(base) {
		return "", fmt.Errorf("account %q does not exist", nick)
	}
	if err := os.RemoveAll(base); err != nil {
		return "", err
	}
	if _, err := RemoveDock([]string{nick}); err != nil && !isNoDock(err) {
		return "Account deleted, but its Dock/Start-menu launchers could not be removed: " + err.Error(), nil
	}
	return "", nil
}

// isNoDock reports the "no dock on this OS" error, which is not a failure.
func isNoDock(err error) bool {
	return err != nil && strings.Contains(err.Error(), "only available on macOS and Windows")
}

// ConfirmedBy reports whether typed is an explicit confirmation to delete the
// account nick: the exact account name, nothing else. A "y" or an Enter is not
// enough on purpose; deleting a login and its history must not be one
// reflexive keystroke away.
func ConfirmedBy(nick, typed string) bool {
	return nick != "" && strings.TrimSpace(typed) == nick
}
