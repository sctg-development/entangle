package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Per-account entangle configuration.
//
// Every account directory may hold a ".entangle.json" with settings that belong
// to that account and to entangle only (Claude itself never reads it). Today it
// holds the account's alias and dotenv path; it is meant to grow.
//
// Where the file lives:
//
//	named account  <Root>/<nick>/.entangle.json   (beside config/, NOT inside it,
//	               so a backup of config/ never carries it and it moves with a rename)
//	default        ~/.claude/.entangle.json        (the default account has no wrapper
//	               directory; its config directory is the only place that is its own)
//
// Unknown keys are preserved when the file is rewritten, so a newer entangle's
// settings survive an older one editing the alias.

// ConfigFileName is the per-account entangle configuration file.
const ConfigFileName = ".entangle.json"

// configPath returns where nick's .entangle.json lives.
func configPath(nick string) (string, error) {
	if nick == DefaultAccount {
		p, err := claudeDefaultDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(p, ConfigFileName), nil
	}
	base, err := accountBase(nick)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, ConfigFileName), nil
}

// readRaw loads the file as a generic map; a missing or unreadable file is an
// empty configuration, since the file is optional and entangle must still work
// when someone hand-edits it badly.
func readRaw(path string) map[string]json.RawMessage {
	raw := map[string]json.RawMessage{}
	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &raw) != nil || raw == nil {
			raw = map[string]json.RawMessage{}
		}
	}
	return raw
}

// Alias returns the display alias of an account, or "" when none is set.
func Alias(nick string) string {
	path, err := configPath(nick)
	if err != nil {
		return ""
	}
	var s string
	if v, ok := readRaw(path)["alias"]; ok && json.Unmarshal(v, &s) == nil {
		return s
	}
	return ""
}

// SetAlias stores (or, with "", clears) an account's alias, keeping every other
// key of the file. The directory must already exist.
func SetAlias(nick, alias string) error {
	return setSetting(nick, "alias", alias)
}

// EnvFileSetting returns the dotenv path remembered for an account, or "" when
// the default one applies. It only says which file to use, never that it must
// be loaded: that stays a choice made at each launch.
func EnvFileSetting(nick string) string {
	path, err := configPath(nick)
	if err != nil {
		return ""
	}
	var s string
	if v, ok := readRaw(path)["envFile"]; ok && json.Unmarshal(v, &s) == nil {
		return s
	}
	return ""
}

// SetEnvFile remembers (or, with "", forgets) the dotenv path of an account.
func SetEnvFile(nick, envFile string) error {
	return setSetting(nick, "envFile", envFile)
}

// setSetting writes one string key of an account's configuration, removing the
// key when value is empty and the file when nothing is left in it.
func setSetting(nick, key, value string) error {
	path, err := configPath(nick)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw := readRaw(path)
	if value == "" {
		delete(raw, key)
	} else {
		b, _ := json.Marshal(value)
		raw[key] = b
	}
	if len(raw) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// DisplayName is how an account is shown to people: "nick", or "alias (nick)"
// when it has an alias, so the name people chose comes first.
func DisplayName(nick string) string {
	if a := Alias(nick); a != "" {
		return fmt.Sprintf("%s (%s)", a, nick)
	}
	return nick
}

// aliasOwner reports whether name is the alias of the default account, so that
// "--account myalias" reaches ~/.claude.
func aliasOwner(name string) bool {
	return name != "" && Alias(DefaultAccount) == name
}

// claudeDefaultDir is the default account's config directory.
func claudeDefaultDir() (string, error) {
	p, err := defaultPaths()
	if err != nil {
		return "", err
	}
	return p.ConfigDir, nil
}
