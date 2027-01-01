package cli

import (
	"slices"
	"testing"
)

// TestJoinLoadEnv checks that a file given after a space is attached to the
// flag, and that flags and launch targets are not mistaken for a file.
func TestJoinLoadEnv(t *testing.T) {
	// Each case is an argument list and what it must be rewritten to. The
	// rewrite has to stay conservative: swallowing a flag or a target would
	// change what gets launched.
	for _, c := range []struct{ in, want []string }{
		{[]string{"--load-env", "a.env"}, []string{"--load-env=a.env"}},
		// Nothing follows: the default file applies.
		{[]string{"claude-cli", "--load-env"}, []string{"claude-cli", "--load-env"}},
		{[]string{"--load-env", "--yes"}, []string{"--load-env", "--yes"}},
		// "cli" is a target, so it stays a word of its own.
		{[]string{"--load-env", "cli"}, []string{"--load-env", "cli"}},
	} {
		// Order matters on a command line, so the slices are compared as they are.
		if got := joinLoadEnv(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}
