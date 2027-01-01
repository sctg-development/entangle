<div align="center">

# entangle

**Hand a live coding session to anyone.**

Claude Code, Codex, and opencode.

Encrypted, no account, three spoken words.

[![CI](https://github.com/sctg-development/entangle/actions/workflows/ci.yml/badge.svg)](https://github.com/sctg-development/entangle/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/sctg-development/entangle?sort=semver)](https://github.com/sctg-development/entangle/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/sctg-development/entangle)](https://goreportcard.com/report/github.com/sctg-development/entangle)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

<img src="docs/demo.gif" alt="typing entangle opens the cockpit: Claude Code, Codex and opencode sessions interleaved in one list, filtered a tool at a time, then a hand-off preview and the three-word code a teammate reads back" width="820">

<sub>If this saves you a hand-off, a star helps other people find it.</sub>

</div>

---

Your coding sessions live only on the machine that made them. So the day you want to
hand a conversation to a teammate, or move to a new laptop, you are stuck: copying the
folder by hand does not work, because every session is pinned to the exact path your
project sat at, and that path is different everywhere else.

entangle makes it one command. Send a live session straight to someone with a short
code they type in, or pack your whole history and carry it to a new machine, with every
path rewritten so the conversation opens where it left off.

It works across coding agents, not just one. A Claude Code session goes to Claude Code,
a Codex session to Codex, an opencode session to opencode - listed together, shared the
same way. (Opening one tool's session *inside another* is a different problem, and not
one this solves yet.)

Two scopes, and it matters which you need. **Sharing one session covers all three tools.**
**Packing a whole machine covers Claude Code only so far** - move a Codex or opencode
session with `entangle share` instead. `entangle export` tells you what it left out rather
than letting you discover it on the new laptop.

It is private by construction. Nothing is uploaded, there is no account and no server in
the middle; a direct transfer is end-to-end encrypted, likely secrets are scrubbed before
anything leaves your machine, and your login never travels at all. The one exception is an
anonymous once-a-day check for a new release, which sends nothing about you and
[can be turned off](#updating).

> **Renamed.** This project was `claude-teleport` until it outgrew a single vendor.
> The old command still works and still updates itself; it will tell you how to switch.

## Install

macOS and Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/sctg-development/entangle/refs/heads/main/install.sh | sh
```

With Homebrew:

```bash
brew install sctg-development/tap/entangle
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/sctg-development/entangle/refs/heads/main/install.ps1 | iex
```

Each one fetches the right prebuilt binary, verifies its checksum, and puts it on your PATH. Confirm with `entangle version`.

<details>
<summary>Other ways: Go, direct download, from source</summary>

**With Go:**

```bash
go install github.com/sctg-development/entangle@latest
```

This installs into `$(go env GOPATH)/bin` (usually `~/go/bin`). If the command is not found afterward, that folder is not on your PATH yet: `echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc`.

**Direct download:** grab the file for your machine from the [latest release](https://github.com/sctg-development/entangle/releases/latest) (`...-darwin-arm64` for Apple Silicon, `-darwin-amd64` for Intel Macs, `-linux-amd64`, or `-windows-amd64.exe`), then on macOS/Linux `chmod +x` it and move it onto your PATH.

**Windows installers (optional server settings):** both the `.exe` and the `.msi` installer can set the `ENTANGLE_RENDEZVOUS`, `ENTANGLE_RELAY` and `ENTANGLE_WORDLIST` environment variables (see [Run your own relay](#run-your-own-relay)). The wizard has an optional page for them; leave fields empty for the public defaults. Unattended installs take the same values (quote anything containing `/` in the `.exe` form):

```powershell
.\entangle-windows-amd64.exe /S /RENDEZVOUS="wss://wormhole.example.org/v1" /RELAY="wormhole.example.org:4001" /WORDLIST=fr
msiexec /i entangle-windows-amd64.msi /qn ENTANGLE_RENDEZVOUS=wss://wormhole.example.org/v1 ENTANGLE_RELAY=wormhole.example.org:4001 ENTANGLE_WORDLIST=fr
```

The variables follow the install scope (all users: system, current user: user) and are removed by the uninstaller.

**From source:**

```bash
git clone https://github.com/sctg-development/entangle
cd entangle && go build -o entangle .
```

</details>

## Start here: the interactive cockpit

The quickest way in is to just run:

```bash
entangle
```

<p align="center">
  <img src="docs/tui-home.png" alt="the entangle cockpit: a searchable session list with send, share, receive, export, import and update a keypress away" width="820">
</p>

With a terminal attached, that opens a full-screen cockpit: your sessions in a searchable list, with every action a keypress away. Send one to a teammate over an encrypted code, share it to a file, receive one, export or import a backup, or update in place, all without remembering a single flag. Press `?` for what each key does. Run `entangle tui` to open it explicitly; piped or scripted, the same binary behaves like a normal CLI.

<p align="center">
  <img src="docs/tui-help.png" alt="the ? overlay explaining every key, grouped into handing a session to a teammate versus moving your own history between machines" width="820">
</p>

Prefer typing the commands yourself? Everything below works on its own too.

## Share a session with a teammate

Hand one conversation to someone else, with all its context intact, so they can carry it forward. Find the session first:

```bash
entangle sessions
```

Then send it one of two ways.

**Straight across, by code** (no file to move, nothing uploaded anywhere):

```bash
entangle send <id>
```

**With a different wordlist** (higher entropy, easier to dictate):

```bash
entangle send <id> --wordlist=eff      # EFF diceware (English, 7776 words)
entangle send <id> --wordlist=fr       # French diceware (7775 words)
entangle send <id> --wordlist=custom.txt  # custom wordlist file
```

The receiver does not need the `--wordlist` flag; the sender generates the code.

You read out the short code it prints; they run `entangle receive <code>` from their copy of the project. The transfer is end-to-end encrypted, so no server can read it.

If they do not have entangle, you do not have to talk them through installing it. Both `send` and the cockpit's `c` key give you a message that is ready to paste into chat, with the install line and the receive command already in it:

```text
Run these from inside your copy of the project
(skip the first line if you already have entangle):

  curl -fsSL https://raw.githubusercontent.com/sctg-development/entangle/refs/heads/main/install.sh | sh
  entangle receive 6-pioneer-village

Windows PowerShell: irm https://raw.githubusercontent.com/sctg-development/entangle/refs/heads/main/install.ps1 | iex
```

Received sessions attach to the directory they are run in, and every file path in the conversation is rewritten to match. That is why it says to run it from inside their copy of the project. From the wrong folder it still imports, but the paths in it point at files that are not there.

This is what they see. It shows the rewrite it is about to do before it does it, then confirms the session can actually be resumed rather than leaving you to find out:

```text
Path remapping:
  /Users/alex/work/dashboard  ->  /Users/sam/projects/dashboard
  /Users/sam  ->  /Users/sam
  /Users/alex  ->  /Users/sam

Projects:
     OLD                         NEW                            SESSIONS
  +  /Users/alex/work/dashboard  /Users/sam/projects/dashboard  1

Done. 1 file(s) written, 0 skipped (already present); 0 project entries merged into .claude.json.

Verify: 1/1 migrated project(s) look resume-ready.

IMPORTANT: your login was NOT transferred - credentials never are.
Open Claude Code, log in once, then run `claude --resume` inside a project.
```

<p align="center">
  <img src="docs/tui-send.png" alt="the hand-off preview: session, project, message count, and confirmation that secrets are scrubbed before it streams over an encrypted connection" width="720">
</p>

**As a file**, if they are not around right now:

```bash
entangle share <id>
```

They import it later with `entangle import <file>`.

Either way, likely secrets (keys, tokens, passwords) are scrubbed before anything leaves your machine, and your login is never included. `--last` picks your most recent session, and `--with-context` also includes the project's memory files.

## Run your own relay

By default `send`/`receive` use the public magic-wormhole servers. Your data stays end-to-end encrypted, but those servers see connection metadata (IP addresses, timing, volume). To keep that on your own infrastructure, self-host the mailbox and transit relay: [Docker Compose, Helm, Argo CD or a plain Ubuntu server](deploy/README.md). Then point entangle at them (a browser page for people without entangle is optional, see `deploy/web`):

```bash
export ENTANGLE_RENDEZVOUS=wss://wormhole.example.org/v1
export ENTANGLE_RELAY=wormhole.example.org:4001
```

## Move to a new machine

Moving all of your work to a new computer is two commands, one on each.

**On the old machine**, pack everything into a file:

```bash
entangle export
```

Copy the file it creates to the new machine any way you like: AirDrop, a USB stick, `scp`.

**On the new machine**, install Claude Code and sign in once, then restore:

```bash
entangle import entangle-backup-*.tgz
```

It shows you every project and where it will land, asks you to confirm, fixes the paths, and checks your sessions are resume-ready. Add `--dry-run` to preview without writing anything, and `--map /old/path=/new/path` if it guesses a location wrong.

### Or import by clicking

```bash
entangle gui
```

does the same restore in a browser: point it at a bundle, see every project as a *from → to* row, untick what you do not want, and nothing is written until you confirm. Add a bundle path to skip straight to the review, or `--port N` to pin the port. It serves on `127.0.0.1` only and needs no network.

Then open a project and carry on:

```bash
cd ~/path/to/your/project
claude --resume
```

> Your login does not transfer, on purpose. Credentials are locked to each machine, so just sign in once on the new one.

## Bring your Perplexity history

Perplexity lets you download your data (Settings, then "Download your data"). That zip
holds every thread you ever had; entangle turns each one into a session you can reopen
and keep working on.

```bash
entangle import-perplexity user_data_export_....zip --list          # what is in there
entangle import-perplexity user_data_export_....zip                 # into Claude Code
entangle import-perplexity user_data_export_....zip --to kilo       # into Kilo Code
```

`--to` takes `claude` (default), `kilo` or `opencode`. Sessions are attached to
`~/Perplexity` unless you pass `--project DIR`, so they do not crowd your real projects'
history; open them with `cd ~/Perplexity && claude --resume` (or `kilo`).
`--match TEXT` and `--limit N` narrow what is imported, `--dry-run` writes nothing.
`--teleport` (or `g` in the cockpit) prepares sessions for moving to claude.ai: Claude Code needs
a folder with a GitHub remote, so entangle uses your `gh` login to create (or reuse) a private
`perplexity-archive` repo and attaches the sessions to it. The repo holds no conversations, and
nothing is ever deleted.

> **Known limitation: sending a session to claude.ai does not work today.** That step belongs to
> Claude Code, and entangle cannot drive it. Claude Code 2.1.327 describes `/teleport` as
> "Send this session to the cloud, or resume one from claude.ai"; 2.1.333 describes it as
> "Resume a cloud session here". In practice neither version uploads a local session: `/teleport`
> only lists cloud sessions to bring down, and `claude --cloud --resume <local id>` is refused
> ("not a cloud session ID"). The repo and the assistant below still work and are ready for the day
> Claude Code supports it; until then, `claude --resume` in the folder reopens any imported
> conversation locally.

In the cockpit you tick the conversations to import (space, `a` all, `n` none, `/` search); the CLI
imports everything unless narrowed with `--match` or `--limit`. After a `g` import an assistant
lists them: tick one or several and Claude Code opens on each in turn; exit it to go to the next.
`--remove` undoes an import (Claude Code only): it deletes the sessions an export created, and
keeps any you have continued.
Running it again skips what is already there. In the cockpit, press `p` instead: it asks for
the zip, then which installed tool to import into.

Only the conversations file is read. Profile, billing and memory rows in the spreadsheet
are never opened. Perplexity's export has no source links, so citation markers like `[1]`
stay as plain text.

## Run Claude with several accounts

Each account gets its own config directory (`~/.entangle/claude-accounts/<nick>/config`, set as
`CLAUDE_CONFIG_DIR`), so logins and sessions never mix. VS Code and the desktop app also get their own
profile (`--user-data-dir`), which is what lets two accounts run side by side.

Everything goes through one command, `entangle launch`. Its targets are `claude-cli`, `claude-code` (VS Code)
and `claude-desktop`.

```bash
entangle launch claude-cli     --account work
entangle launch claude-code    --account perso
entangle launch claude-desktop --account perso
entangle launch claude-cli --account work -- --resume   # after "--": passed to claude
# When a claude-cli started this way exits (also from the cockpit or the web page), entangle offers
# to save the session(s) of that run in ./.private.session/ (unscrubbed, git-ignored by itself).

entangle launch --account-list                      # list accounts (default = ~/.claude); launches nothing
entangle launch --account-list --usage              # ... with each account's usage and reset time
entangle launch --account work --send               # send its history to another computer
entangle launch --account work --export             # or write it to a tarball (--out FILE)
```

> The first releases used `--claude-launch cli|code|desktop` and `--launch-claude`. They are no longer
> documented but still work, so Dock apps and shortcuts made back then keep running; run
> `entangle launch --dock` once to regenerate them with the new command.

### Load a `.env` file into Claude

```bash
entangle launch claude-cli --account work --load-env                 # ./.env
entangle launch claude-cli --account work --load-env=secrets/dev.env # another file
```

- **Cockpit:** on the launch screen (`l`), `e` switches loading on or off and `E` changes the file of the selected
  account. `e` also works in the "open with which account?" screen (`o`), where `.env` is the session's project's.
- **Web page:** tick *Load env file* in the *Launch Claude* panel.
- The file may be a regular file or a [1Password mounted `.env`](https://developer.1password.com/docs/environments/local-env-file)
  (macOS and Linux; 1Password does not offer it on Windows). entangle waits up to 60 s for you to approve the read,
  and reads it once.
- Nothing is loaded unless you ask: the `.env` of a repository you did not write could redirect Claude's API calls.
  Values are never printed, stored or put on a command line.
- Variables from the file override those of your shell, except `CLAUDE_CONFIG_DIR`, which the chosen account decides.
- VS Code and the desktop app must not already be running for that account, or they keep their old environment.
- Dock icons and Start-menu shortcuts do not load any file.

### Usage and reset time per account

`--account-list --usage` adds, for each account, how much of its **5-hour session limit** and **weekly limit**
is used and when each one resets:

```
ACCOUNT     LOGIN                SESSION (5H)                              WEEK (7D)                                  ...
highcanfly  me@highcanfly.club   4% - resets in 4h41m (Fri 18 Dec 01:20)   10% - resets in 13h21m (Fri 18 Dec 10:00)
work        me@example.org       login expired (open Claude for this ...   -
```

The cockpit (`l`) and the web page (*Launch Claude* panel) show the same figures **by default**, one line per
existing account, filled in a moment after the screen opens.

- The figures are the ones Claude itself shows. entangle reads each account's own login (macOS Keychain, or
  `.credentials.json` in its config directory elsewhere) and asks `api.anthropic.com` for that account only.
  The token goes nowhere else and is never stored or printed. On macOS the Keychain may ask once whether
  `security` can read the item.
- Logins are short-lived (a few hours) and only `claude` renews them, which a desktop-only account never does
  by itself. So when a login has expired, entangle runs `claude -p /usage` for that account: `claude` renews its
  own login and stores it where it keeps it, and the figures come back. `/usage` is answered by `claude` without
  calling the model, so it uses none of the account's limits, and `--no-session-persistence` keeps it from
  writing a session (it runs from the temp directory, which entangle hides). entangle never touches a refresh
  token itself (they are single-use: spending one without storing the new pair would log the account out).
  If `claude` is not installed, or cannot renew the login (the sign-in itself has ended), the account shows
  **login expired**; run `claude auth login` for it.
- Answers are cached for a minute, and one unreadable account never hides the others.

### Rename, add or delete an account

| | Command line | Cockpit (`l`, then…) | Web page (*Launch Claude* panel) |
|---|---|---|---|
| Rename | `--account OLD --rename NEW` | `r` | *Rename…* |
| Add an empty account | (launching a new name creates it) | `n` | *New empty account…* |
| Delete | `--account NICK --delete` | `d` | *Delete…* |

```bash
entangle launch --account work --rename job
entangle launch --account job --delete                  # you must type: job
entangle launch --account job --delete --confirm job    # same, for scripts
```

- Renaming moves the whole account (login, sessions, VS Code and desktop profiles) and recreates its Dock /
  Start-menu launchers under the new name.
- **Deleting is permanent** (login, every session of that account, its profiles) and always needs an explicit
  confirmation: you type the account's exact name. `--yes` does not skip it; scripts pass `--confirm NICK`.
  The web server refuses a delete that does not carry the name too.
- The `default` account is your regular `~/.claude`: it cannot be moved or deleted. "Renaming" it sets an
  **alias** instead (`--account default --rename perso`; `--rename default` clears it). The alias is shown in
  every list and works as a second name (`--account perso`).
- Each account directory can hold a `.entangle.json`, entangle's own per-account settings (Claude never reads
  it; unknown keys are preserved). It holds the alias today. It sits in `~/.entangle/claude-accounts/<nick>/`
  beside `config/`, or in `~/.claude/` for the default account; it is not part of a session backup.

### Dock icons and Start-menu shortcuts

```bash
entangle launch --dock            # every account (or --account NICK for one)
entangle launch --dock --pin      # macOS: also add them to the Dock
entangle launch --dock --remove
entangle launch --menu            # the same choice as a terminal menu
```

- **macOS:** one app per account in `~/Applications/Entangle Claude/`, each with its own coloured icon.
  Click it for a menu (Claude Desktop, Claude CLI, VS Code); right-click it while it is running for the
  same menu in the Dock. macOS only shows custom Dock menus for running apps, which is why a first click
  is needed. Building them needs `swiftc` (Xcode command line tools).
- **Windows:** the installers add a Start-menu entry, *Entangle Claude (choose)*. `--dock` adds one shortcut per
  account and target under *Entangle Claude* in the Start menu; right-click > Pin to taskbar.

### When a tool is missing

If Claude Code, VS Code or the Claude desktop app is not installed, entangle says so and prints the install
steps for your system with the current download links, instead of a bare "not found". This holds on the command
line, in the Dock and Start-menu launchers (shown as an alert), in the cockpit and in the web page, where a missing
tool is flagged before you click it. `entangle launch --account-list` lists what is missing. Nothing is created for a
launch that cannot happen.

### Several accounts in the cockpit and the web page

Once a second account exists, `entangle` (cockpit) and `entangle gui` list **every account's Claude sessions
together**, each tagged with its account.

| | Cockpit | Web page |
|---|---|---|
| Show one account, or all | `a` | account chips above the list |
| Resume a session with any account | `o`, then pick the account | |
| Copy a Claude session to another account | `m`, then pick the account | "Copy to account…" on the row |
| Launch Claude CLI / VS Code / desktop, with each account's usage | `l` (`←→` account, `↑↓` tool) | the *Launch Claude* panel |

Copying keeps the original, brings the sub-agent logs along, never replaces a session that is already in the
destination, and never touches a login. Open the copy with `entangle launch claude-cli --account NICK -- --resume`.
`o` runs `claude --resume` in the session's project with the account you pick. Nothing is duplicated: the other
account gets a hard link to the same transcript, so both see what is added (a copy is made only if the accounts
are on different volumes). The project memory comes along, as a link to the same directory. A session that is open in a running Claude is refused; exit it first.

`entangle sessions`, `share` and `send` cover every account too. `--account NICK` narrows them to one, and is
required when the same conversation id exists in several accounts (after a copy, for instance).

In the web page the CLI opens in a new terminal window. With a single account none of this appears, except launching.

A new nickname is created on first launch (after a confirmation), then log in once with `/login`.
Backups carry the sessions, never the login. Restore with `entangle receive <code> --config-dir DIR`
or `entangle import <file> --config-dir DIR`. `ENTANGLE_ACCOUNTS_DIR` moves the accounts folder;
`ENTANGLE_CLAUDE_DESKTOP` points at the desktop executable (needed on Linux).

## In your editor

Prefer to stay in VS Code? The [entangle extension](vscode/) adds the same actions to the Command Palette, a status-bar button, and a sidebar: send a session by code, receive one, share to a file, or browse your sessions. It drives the CLI under the hood and offers to install it for you on first use.

It is not on the VS Code marketplace yet ([#41](https://github.com/sctg-development/entangle/issues/41)). Until it is, run it from this repo: open `vscode/` in VS Code and press <kbd>F5</kbd>. The CLI above is the supported way in.

## Updating

```bash
entangle update
```

checks for a newer release and swaps the binary in place. **If you installed with Homebrew, run `brew upgrade entangle` instead.** Replacing the file inside a keg works, but leaves brew still believing the old version is installed, and a later `brew upgrade` can then put an older build back over the top. `entangle` warns you before doing this.

You will also be told when a release exists, so a stale copy is a choice rather than an accident:

```
note: entangle 0.7.0 is available (you have 0.6.0). Update with: entangle update
```

The cockpit shows the same thing in its header. The rules behind it:

- **It never makes you wait.** The check runs *after* your command has finished and only writes down what it found; the note appears the next time you run something. Your session list is never behind a network round trip.
- **It asks at most once a day**, and stays quiet for a day after a failure too, so an offline machine does not retry on every command.
- **It never writes to stdout.** The note goes to stderr, and only when a terminal is attached. `entangle sessions --json` stays machine-readable, and scripts and CI never see it.
- **It says nothing when it fails.** No network errors you did not ask for.
- **It is off for builds from source** (`dev` versions), which would otherwise be told forever that they are behind.

This is the one thing entangle asks the network about on its own: an anonymous, unauthenticated `GET api.github.com/repos/.../releases/latest`. No account, no identifier, and nothing about your sessions. To turn off both the message and the request:

```bash
export ENTANGLE_NO_UPDATE_CHECK=1
```

## What moves, and what doesn't

**Moves:** your Claude Code sessions, project memory, settings, prompt history, and the portable parts of `~/.claude.json`, all re-pathed for the new machine. Codex and opencode sessions move one at a time with `entangle share`.

**Never moves:** your login. Credentials are machine-locked and deliberately left out.

**Skipped:** caches, telemetry, and other throwaway files that rebuild themselves.

## Different operating systems

Import runs on the destination, so it detects the OS and translates everything, including Windows drive letters and backslashes. Linux and macOS paths look like `/home/you` or `/Users/you`; Windows uses `C:\Users\you`. You do not have to do anything special, it just works in any direction.

## Wordlists for transfer codes

`entangle send` and `entangle send-file` generate a short spoken code by picking random words from a wordlist. Three built-in wordlists are included in the binary, so no external files are needed:

| Wordlist | Flag | Words | Entropy (2 words) |
|----------|------|-------|-------------------|
| English (EFF diceware) | `--wordlist=en` (or `eff`) | 7,776 | ~25.8 bits |
| French | `--wordlist=fr` | 7,775 | ~25.8 bits |
| German | `--wordlist=de` | 7,776 | ~25.8 bits |
| Spanish | `--wordlist=es` | 8,192 | 26 bits |
| Italian | `--wordlist=it` | 8,192 | 26 bits |
| Portuguese | `--wordlist=pt` | 7,776 | ~25.8 bits |

All lists are embedded in the binary: no external files to install. When no
wordlist is requested (no `--wordlist`, no `ENTANGLE_WORDLIST`), entangle picks
one from your system language (`LC_ALL`/`LANG`, macOS preferences, Windows
locale) and falls back to English. Sources and licenses: `internal/wordlist/NOTICE.md`.

```bash
entangle send <id> --wordlist=de                  # force German
entangle send <id> --wordlist=/path/to/list.txt   # custom file (tab-separated: number\tword)
```

**Run your own servers.** To keep the connection metadata off the public magic-wormhole servers, self-host the mailbox and transit relay with Docker Compose, Helm, Argo CD or a plain Ubuntu server: see [`deploy/`](deploy/README.md).

The receiver does not need `--wordlist`; the sender generates the code. Set `ENTANGLE_WORDLIST` (e.g. `fr`) in your shell config to override the automatic choice.

<details>
<summary>Is it safe, and how does it work?</summary>

**Safe by default:**

- It never overwrites an existing file. It merges and tells you what it skipped; `--overwrite` backs up each replaced file first.
- `--dry-run` shows exactly what will happen before anything is written.
- The file-based flow is fully offline. Sharing scrubs likely secrets (best effort, so glance at what you send) and never includes your login.

**How it works:**

A bundle is a `.tgz` with a manifest that records each project's true absolute path, the piece the folder name throws away, read from `~/.claude.json` and the `cwd` stored inside each transcript. On import it re-encodes the folder names for the target OS, rewrites the in-file paths (matching Windows paths in their JSON-escaped form so none are missed), merges without overwriting, and verifies every session is resume-ready.

The full design and reasoning is in [DESIGN.md](DESIGN.md).

</details>

<details>
<summary>All commands and flags</summary>

```
entangle                    open the interactive cockpit (default when a terminal is attached)
entangle tui                open the interactive cockpit explicitly
entangle export   [--out FILE] [--config-dir DIR]
entangle import   <bundle> [flags]
entangle inspect  <bundle>
entangle verify   [--config-dir DIR]
entangle sessions [--tool T] [--project P] [--account NICK] [--config-dir DIR] [--json]
entangle share    <session-id | --last> [--tool T] [--project P] [--out FILE] [--with-context] [--no-redact] [--yes]
entangle send     <session-id | --last> [--tool T] [--project P] [--with-context] [--no-redact] [--rendezvous URL] [--relay HOST:PORT] [--wordlist en|fr|de|es|it|pt|custom.txt] [--yes]
entangle send-file <file> [--output NAME] [--rendezvous URL] [--relay HOST:PORT] [--wordlist en|fr|de|es|it|pt|custom.txt] [--yes]
entangle receive  <code> [--config-dir DIR] [--map OLD=NEW]... [--rendezvous URL] [--relay HOST:PORT] [--yes]
entangle receive-file <code> [--output NAME] [--rendezvous URL] [--relay HOST:PORT] [--yes]
entangle update   [--check] [--yes]
entangle gui      [bundle] [--port N]
```

`import` flags:

| Flag | What it does |
|---|---|
| `--dry-run` | Show the plan and write nothing. A good first run. |
| `--map OLD=NEW` | Remap a path prefix (repeatable). The most specific match wins. |
| `--project P` | Import only this project, by path or folder (repeatable). |
| `--target-home DIR` | Override the detected home directory. |
| `--target-os OS` | Render paths for `linux`, `darwin`, or `windows`. |
| `--overwrite` | Replace existing files (each is backed up first). |
| `--deep` | Rewrite old paths everywhere in transcripts, not just the `cwd` field. |
| `--yes` | Skip the confirmation prompt. |

`--tool` takes `claude-code`, `codex`, `opencode`, `kilo`, `cline`, or `all`. It defaults to `all`, so you rarely need it: `sessions` shows every agent on the machine, and `share`/`send` work out which one an id belongs to. Pass it when you want a listing narrowed to a single tool.

`inspect` shows what is inside a bundle. `verify` checks the sessions already on this machine are resume-ready (Claude Code only, like `export`). `send`/`receive` use the public magic-wormhole servers by default; point them at your own with `--rendezvous`/`--relay` or the `ENTANGLE_RENDEZVOUS`/`ENTANGLE_RELAY` environment variables. `ENTANGLE_WORDLIST` sets the default wordlist for `send` and `send-file` (e.g., `en`, `fr`, `de`, `es`, `it`, `pt`, or a path). `ENTANGLE_APP_ID` (or `--app-id`) overrides the wormhole AppID (default `github.com/sctg-development/entangle`, shared with the browser page in `deploy/web`; v0.8.0 and earlier used `github.com/gowtham-sai-yadav/claude-teleport`, see [Compatibility](#compatibility-with-older-versions)). `ENTANGLE_NO_UPDATE_CHECK=1` silences the [release check](#updating).

</details>

<details>
<summary>FAQ</summary>

**Will this delete anything on my old machine?** No. `export` only reads.

**Do I need Claude Code on the new machine first?** Yes. Install it and sign in once so your account is set up, then import.

**My new username or OS is different.** That is handled. Preview with `--dry-run` and adjust with `--map` if a guess is off.

**I only want a few projects.** Use `--project <path-or-folder>` (repeatable), or tick just those in the GUI.

**Where does Claude Code keep all this?** Under `~/.claude/` and `~/.claude.json` (`%USERPROFILE%` on Windows). Set `CLAUDE_CONFIG_DIR` to relocate it; entangle respects that variable.

**Some sessions are missing from the list.** Sessions recorded inside a temporary directory are hidden, since they are throwaway (some tools run Claude Code from a scratch folder and leave hundreds behind). Set `ENTANGLE_INCLUDE_TEMP=1` to show them.

**Do other coding agents work?** Yes, and you do not have to say so. [OpenAI Codex CLI](https://github.com/openai/codex) and [opencode](https://github.com/anomalyco/opencode), [Kilo Code](https://kilo.ai) (its CLI, installed as `kilo` or `kilocode`) and [Cline](https://cline.bot) (3.x, CLI and VS Code) sessions are listed alongside your Claude Code ones by default, and share and send the same way:

```bash
entangle sessions                   # every tool on this machine
entangle send <id>                  # the tool is worked out from the id
entangle sessions --tool codex      # narrow it when you want only one
```

In the cockpit (`entangle` on its own) the list starts with every tool merged together; press `t` to step through one tool at a time and back to all.

The receiving side needs no flag either: which tool a session came from travels with it, so `receive` and `import` put it back where it belongs. They do need that tool installed. Two things are not covered yet - opening a session from one tool inside a different one (a Codex session goes to Codex), and whole-machine `export`/`verify`, which read the Claude Code layout only. Move a Codex or opencode session with `share`/`send` instead; both say so when they leave something out.

</details>

## Why "entangle"?

Quantum teleportation needs two things that are useless apart: a link between two places, and a few words sent the ordinary way. Same here.

## Compatibility with older versions

Since v0.8.1 the default wormhole AppID is `github.com/sctg-development/entangle`. Two peers only meet when their AppID is identical, so a v0.8.1+ entangle cannot exchange with v0.8.0 or earlier by default. To talk to an older version, either update both sides, or run the newer one with the old AppID:

```bash
entangle send <id> --app-id github.com/gowtham-sai-yadav/claude-teleport
entangle receive <code> --app-id github.com/gowtham-sai-yadav/claude-teleport
# or once, in your shell config:
export ENTANGLE_APP_ID=github.com/gowtham-sai-yadav/claude-teleport
```

## Contributing

Issues and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) covers setup, what CI checks, where each package lives, and the promises the code has to keep. The architecture and the reasoning behind it are in [DESIGN.md](DESIGN.md).

Looking for something to pick up? [`help wanted`](https://github.com/sctg-development/entangle/issues?q=is%3Aissue+is%3Aopen+label%3A%22help+wanted%22) is unclaimed work, and [`good first issue`](https://github.com/sctg-development/entangle/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) is where to start if you are new here.

```bash
go build -o /tmp/entangle .   # the main package is the repo root
go test ./...
```

CI runs on Linux, macOS, and Windows. Tagging `vX.Y.Z` builds and publishes the release automatically.

## License

[MIT](LICENSE) © Gowtham Sai Yadav

---

<sub>An independent, unofficial community project. Not affiliated with, endorsed by, or sponsored by Anthropic. "Claude" and "Claude Code" are trademarks of Anthropic, PBC, used here only to describe what this tool works with.</sub>
