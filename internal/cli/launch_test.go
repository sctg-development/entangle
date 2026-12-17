package cli

import (
	"strings"
	"testing"
)

// The launch command rejects option combinations that would silently ignore one
// of the two things asked for.
func TestLaunchOptionConflicts(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--usage"}, "--usage only goes with --account-list"},
		{[]string{"claude-foo", "--account", "x"}, "unknown launch target"},
		{[]string{"--account-list", "claude-cli"}, "only lists"},
		{[]string{"--account-list", "--dock"}, "only lists"},
		{[]string{"--account-list", "--account", "x", "--delete"}, "only lists"},
	}
	for _, c := range cases {
		err := runLauncherArgs(c.args)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: err = %v, want it to contain %q", c.args, err, c.want)
		}
	}
	// Listing itself is fine, with or without usage, even with no account at all.
	for _, args := range [][]string{{"--account-list"}, {"--account-list", "--usage"}} {
		if err := runLauncherArgs(args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// The flags that preceded the launch command must keep being recognised: Dock
// apps and shortcuts made by older versions still call them.
func TestLegacyLauncherFlags(t *testing.T) {
	for _, a := range []string{"--claude-launch", "--launch-claude", "-launch-claude", "--claude-launch=cli"} {
		if !isLegacyLauncherArg(a) {
			t.Errorf("%q should still be recognised", a)
		}
	}
	for _, a := range []string{"launch", "--launch", "--claude-lauch", "sessions"} {
		if isLegacyLauncherArg(a) {
			t.Errorf("%q must not be taken for the legacy flag", a)
		}
	}
}
