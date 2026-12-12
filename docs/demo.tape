# Records docs/demo.gif - the README hero.
# Requires VHS (brew install vhs), then from the repo root: vhs docs/demo.tape
#
# It records the cockpit rather than the flag-driven commands, because typing
# `entangle` with no arguments is what almost everyone actually does, and the
# hero should show the screen they will land in.
#
# Runs against seeded demo stores for all three tools (docs/demo-seed.sh), so the
# recording never shows anyone's real sessions.
#
# A second Claude account ("work") is seeded under ENTANGLE_ACCOUNTS_DIR so the
# recording can show several accounts, the launch screen, and creating, renaming
# and deleting an account. HOME is redirected too, so nothing touches the real
# ~/.entangle or ~/.claude.
#
# All three isolations are required and each uses a different mechanism:
# CLAUDE_CONFIG_DIR, CODEX_HOME, and OPENCODE_DB. Miss one and that tool quietly
# falls back to the real store, which is how a first take of this recording ended
# up with 171 genuine sessions and their project paths in it.
#
# ENTANGLE_NO_UPDATE_CHECK is set for two reasons: the header would otherwise
# carry whatever release happened to be out on the day of recording, dating the
# GIF the moment the next one ships, and the run would make a GitHub request
# nobody asked for.

Output "docs/demo.gif"

Set Shell "bash"
Set FontSize 15
Set Width 1180
Set Height 850
Set Padding 26
Set Theme "TokyoNight"
Set PlaybackSpeed 0.9

Hide
Type "mkdir -p /tmp/entangle-demo-bin && go build -ldflags=-X=github.com/gowtham-sai-yadav/entangle/internal/cli.version=$(git describe --tags --abbrev=0 | sed 's/^v//') -o /tmp/entangle-demo-bin/entangle . && DEMO_CODEX_HOME=/tmp/entangle-demo-codex DEMO_OPENCODE_DB=/tmp/entangle-demo-oc.db DEMO_ACCOUNTS_DIR=/tmp/entangle-demo-accounts bash docs/demo-seed.sh /tmp/entangle-demo-home && clear"
Enter
Sleep 6s
Type "export PATH=/tmp/entangle-demo-bin:$PATH CLAUDE_CONFIG_DIR=/tmp/entangle-demo-home CODEX_HOME=/tmp/entangle-demo-codex OPENCODE_DB=/tmp/entangle-demo-oc.db ENTANGLE_ACCOUNTS_DIR=/tmp/entangle-demo-accounts HOME=/tmp/entangle-demo-userhome ENTANGLE_NO_UPDATE_CHECK=1 && clear"
Enter
Sleep 1s
Show

# No flags, no ids to look up: one command, and every coding agent on the
# machine is in the same list.
Type "entangle"
Enter
Sleep 4s

# `t` narrows to one tool at a time and comes back to all of them, so the
# per-tool grouping is visible without leaving the list.
#
# One press per tool present, plus one to return to all of them. This take had
# Claude Code and Codex (three presses): opencode is only listed when its CLI is
# installed, so with `opencode` on PATH there are four presses instead. Get the count
# wrong and the recording simply ends on a one-row view, which is how a take of
# this GIF went out showing a single tool under a header that had just promised
# all of them.
Type "t"
Sleep 1800ms
Type "t"
Sleep 1800ms
Type "t"
Sleep 1500ms

# Several accounts: every account's sessions are in one list, tagged with the
# account. `a` narrows to one account and back to all.
Type "a"
Sleep 1800ms
Type "a"
Sleep 1800ms
Type "a"
Sleep 1200ms

# The launch screen (`l`): pick an account and what to open. Then manage the
# accounts from it: `n` a new empty account, `r` rename it, `d` delete it - which
# only goes through once its exact name is typed.
Type "l"
Sleep 2s
Type "n"
Sleep 800ms
Type "perso"
Sleep 1s
Enter
Sleep 2s
Type "r"
Sleep 800ms
Type "side"
Sleep 1s
Enter
Sleep 2s
Type "d"
Sleep 800ms
Type "side"
Sleep 1500ms
Enter
Sleep 2500ms
Escape
Sleep 1200ms

# Hand one to a teammate: what will be sent, then the code to read out. Changing
# the filter puts the cursor back on the first row, so one Down is the second
# session in the merged list - here one from the "work" account. The preview card
# names the tool the session will land back in.
Down
Sleep 900ms
Enter
Sleep 3s
Enter
Sleep 9s
