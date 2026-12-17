package launcher

// Per-account plan usage: how much of the 5-hour session limit and of the weekly
// limit an account has used, and when each window resets.
//
// Where the numbers come from. Claude's own apps show them from an endpoint of
// the Anthropic API that is authenticated with the account's OAuth access token,
// the one `claude` stores at login. We call that same endpoint with the token of
// each account, so the figures are exactly the ones Claude shows for it. The
// token is only ever sent to api.anthropic.com, never logged or written anywhere.
//
// Where the token lives (it is what separates one account from another):
//
//	macOS    the login Keychain, service "Claude Code-credentials" followed by
//	         "-<8 hex chars>" for an account that has its own CLAUDE_CONFIG_DIR;
//	         the suffix is the start of the SHA-256 of that directory path.
//	others   <config dir>/.credentials.json (also tried on macOS as a fallback).
//
// Expired tokens. An access token only lives for a few hours and only `claude`
// renews it, so an account used through the desktop app (which has its own
// session) would almost always look expired. We do NOT refresh tokens ourselves:
// refresh tokens are single-use, and spending one without being able to hand
// the new pair back to Claude's own storage would log the account out. Instead
// we ask `claude` itself to do it, by running its local `/usage` command for
// that account (see refreshLogin): it renews the token as a side effect, writes
// it where it keeps it, and costs no model call.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Usage problems that are states of the account rather than failures of entangle.
// Callers show their text as is, so each one says what to do.
var (
	// ErrNotLoggedIn: no credentials were found for the account.
	ErrNotLoggedIn = errors.New("not logged in")
	// ErrLoginExpired: the stored token is out of date and only Claude can renew it.
	ErrLoginExpired = errors.New("login expired (run `claude` once for this account to renew it)")
)

// Window is one usage limit: how much of it is used and when it starts over.
type Window struct {
	// Percent is the share of the limit used so far, 0-100 (it may exceed 100
	// transiently when the account is over its limit).
	Percent float64
	// ResetsAt is when the window starts over; the zero time when unknown.
	ResetsAt time.Time
}

// Usage is the current consumption of one account.
type Usage struct {
	Session *Window // the rolling 5-hour limit; nil when the plan reports none
	Week    *Window // the 7-day limit; nil when the plan reports none
}

// AccountUsage is the outcome of looking up one account: either Usage or Err.
type AccountUsage struct {
	Usage
	Err error
}

// usageEndpoint and usageHTTP are variables so tests can point them at a stub.
var (
	usageEndpoint = "https://api.anthropic.com/api/oauth/usage"
	usageHTTP     = &http.Client{Timeout: 8 * time.Second}
	// readKeychain returns the secret stored under a Keychain service name, or
	// "" when there is none. Only used on macOS.
	//
	// Claude stores its login under the current user's name, and a service can
	// have several items with other account names (a stale one written by a root
	// shell, say). Asking for the service alone returns whichever comes first -
	// possibly that stale one - so the user's own item is requested first.
	readKeychain = func(service string) string {
		var accounts []string
		if u, err := user.Current(); err == nil && u.Username != "" {
			accounts = append(accounts, u.Username)
		}
		accounts = append(accounts, "") // any item of that service, as a last resort
		for _, acct := range accounts {
			args := []string{"find-generic-password", "-s", service, "-w"}
			if acct != "" {
				args = append(args, "-a", acct)
			}
			if out, err := exec.Command("security", args...).Output(); err == nil {
				return strings.TrimSpace(string(out))
			}
		}
		return ""
	}
	now = time.Now
	// runClaudeRefresh makes `claude` renew the account's login. A variable so
	// tests do not need a real CLI.
	runClaudeRefresh = defaultClaudeRefresh
)

// refreshTimeout bounds one renewal: `claude` normally answers in about a
// second, so this only matters when the network is down.
const refreshTimeout = 30 * time.Second

// refreshLocks serialises renewals per account. The cockpit and the web page can
// ask at the same moment; two `claude` processes renewing one login at once would
// race on its single-use refresh token.
var (
	refreshLocksMu sync.Mutex
	refreshLocks   = map[string]*sync.Mutex{}
)

func refreshLock(key string) *sync.Mutex {
	refreshLocksMu.Lock()
	defer refreshLocksMu.Unlock()
	if refreshLocks[key] == nil {
		refreshLocks[key] = &sync.Mutex{}
	}
	return refreshLocks[key]
}

// defaultClaudeRefresh runs `claude -p /usage` for the account.
//
//   - /usage is answered locally by claude after it fetches the usage itself, so
//     it must have a valid token (hence the renewal) but does not call the model:
//     it consumes none of the account's limits.
//   - --no-session-persistence keeps it from writing a transcript, which would
//     show up as a phantom session in the account.
//   - It runs from the temp directory because claude registers the working
//     directory as a project; entangle already hides projects under temp dirs.
func defaultClaudeRefresh(ctx context.Context, a Account) error {
	spec, err := Plan(CLI, a, []string{"-p", "--no-session-persistence", "/usage"})
	if err != nil {
		return err // claude is not installed
	}
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, spec.Path, spec.Args...)
	cmd.Env = spec.Cmd().Env
	cmd.Dir = os.TempDir()
	return cmd.Run() // stdin is /dev/null and the output is of no interest
}

// credentialsService is the Keychain service name Claude uses for an account.
// configDir is the value of CLAUDE_CONFIG_DIR the account runs with, or "" for
// the stock ~/.claude (which has no suffix).
func credentialsService(configDir string) string {
	const base = "Claude Code-credentials"
	if configDir == "" {
		return base
	}
	sum := sha256.Sum256([]byte(configDir))
	return base + "-" + hex.EncodeToString(sum[:])[:8]
}

// credentials is the part of Claude's stored login that we need.
type credentials struct {
	OAuth struct {
		AccessToken string `json:"accessToken"`
		ExpiresAt   int64  `json:"expiresAt"` // Unix milliseconds
	} `json:"claudeAiOauth"`
}

// loadToken returns the account's access token, or ErrNotLoggedIn /
// ErrLoginExpired.
func loadToken(a Account) (string, error) {
	// The default account is launched with no CLAUDE_CONFIG_DIR, so its secret has
	// no suffix - unless the user chose a custom directory for it, in which case
	// Claude suffixes it like any other.
	hashedDir := a.ConfigDir
	if a.Nick == DefaultAccount {
		hashedDir = ""
		if v := getenv("CLAUDE_CONFIG_DIR"); v != "" && !envRedirected() {
			hashedDir = v
		}
	}
	var raw string
	if goos == "darwin" {
		raw = readKeychain(credentialsService(hashedDir))
	}
	if raw == "" {
		if data, err := os.ReadFile(filepath.Join(a.ConfigDir, ".credentials.json")); err == nil {
			raw = string(data)
		}
	}
	var c credentials
	if raw == "" || json.Unmarshal([]byte(raw), &c) != nil || c.OAuth.AccessToken == "" {
		return "", ErrNotLoggedIn
	}
	if c.OAuth.ExpiresAt > 0 && time.UnixMilli(c.OAuth.ExpiresAt).Before(now()) {
		return "", ErrLoginExpired
	}
	return c.OAuth.AccessToken, nil
}

// FetchUsage asks Anthropic how much of its limits the account has used.
// The returned error is ErrNotLoggedIn / ErrLoginExpired for account states, or
// a plain error for network and server problems.
//
// When the login turns out to be expired (according to its stored expiry, or
// because the server refuses it) claude is asked to renew it once and the
// request is retried; ErrLoginExpired is only returned if that did not help.
func FetchUsage(ctx context.Context, a Account) (Usage, error) {
	u, err := fetchUsageOnce(ctx, a)
	if !errors.Is(err, ErrLoginExpired) {
		return u, err
	}
	lock := refreshLock(a.ConfigDir)
	lock.Lock()
	defer lock.Unlock()
	// Someone else may have renewed it while we waited for the lock.
	if u, err := fetchUsageOnce(ctx, a); !errors.Is(err, ErrLoginExpired) {
		return u, err
	}
	if rerr := runClaudeRefresh(ctx, a); rerr != nil {
		return Usage{}, err
	}
	return fetchUsageOnce(ctx, a)
}

func fetchUsageOnce(ctx context.Context, a Account) (Usage, error) {
	token, err := loadToken(a)
	if err != nil {
		return Usage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, usageEndpoint, nil)
	if err != nil {
		return Usage{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	// Required by this endpoint for OAuth tokens (as opposed to API keys).
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("User-Agent", "entangle")
	resp, err := usageHTTP.Do(req)
	if err != nil {
		return Usage{}, fmt.Errorf("usage unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		// The token looked valid locally but the server disagrees (revoked, or the
		// clock is off): to the user it is the same thing as an expired login.
		return Usage{}, ErrLoginExpired
	}
	if resp.StatusCode != http.StatusOK {
		return Usage{}, fmt.Errorf("usage unavailable: HTTP %d", resp.StatusCode)
	}
	return parseUsage(resp.Body)
}

// parseUsage reads the endpoint's answer. Only the two windows people care about
// are kept; the many other fields are ignored so that a change in them cannot
// break this.
func parseUsage(r io.Reader) (Usage, error) {
	type win struct {
		Utilization *float64 `json:"utilization"`
		ResetsAt    *string  `json:"resets_at"`
	}
	var body struct {
		FiveHour *win `json:"five_hour"`
		SevenDay *win `json:"seven_day"`
	}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return Usage{}, fmt.Errorf("usage unavailable: unreadable answer: %w", err)
	}
	conv := func(w *win) *Window {
		if w == nil || w.Utilization == nil {
			return nil
		}
		out := &Window{Percent: *w.Utilization}
		if w.ResetsAt != nil {
			if t, err := time.Parse(time.RFC3339, *w.ResetsAt); err == nil {
				out.ResetsAt = t
			}
		}
		return out
	}
	return Usage{Session: conv(body.FiveHour), Week: conv(body.SevenDay)}, nil
}

// usage lookups are cached briefly: the cockpit and the web page ask again every
// time their launch screen opens, and the figures move slowly.
const usageTTL = time.Minute

type cacheEntry struct {
	at  time.Time
	res AccountUsage
}

var (
	usageMu    sync.Mutex
	usageCache = map[string]cacheEntry{}
)

// LookupUsage returns the usage of every given account, keyed by nickname.
// Accounts are queried in parallel; one slow or broken account never delays or
// hides the others. Results (errors included) are cached for a minute.
func LookupUsage(ctx context.Context, accounts []Account) map[string]AccountUsage {
	out := make(map[string]AccountUsage, len(accounts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, a := range accounts {
		// Key on the config dir too: renaming an account and reusing its old name
		// must not show the previous owner's figures.
		key := a.Nick + "\x00" + a.ConfigDir
		usageMu.Lock()
		e, ok := usageCache[key]
		usageMu.Unlock()
		if ok && now().Sub(e.at) < usageTTL {
			out[a.Nick] = e.res
			continue
		}
		wg.Add(1)
		go func(a Account, key string) {
			defer wg.Done()
			u, err := FetchUsage(ctx, a)
			res := AccountUsage{Usage: u, Err: err}
			// A cancelled lookup says nothing about the account: do not cache it.
			if ctx.Err() == nil {
				usageMu.Lock()
				usageCache[key] = cacheEntry{at: now(), res: res}
				usageMu.Unlock()
			}
			mu.Lock()
			out[a.Nick] = res
			mu.Unlock()
		}(a, key)
	}
	wg.Wait()
	return out
}

// Summary renders a window for people: "42% - resets in 3h12m (00:20)".
// A nil window (the plan reports no such limit) renders as "-".
func (w *Window) Summary() string {
	if w == nil {
		return "-"
	}
	s := fmt.Sprintf("%.0f%%", w.Percent)
	if w.ResetsAt.IsZero() {
		return s
	}
	return s + " - resets " + humanReset(w.ResetsAt, now())
}

// humanReset describes a reset instant relative to now, with the local clock
// time (and the weekday/date once it is more than a day away) so that it can be
// compared with the user's own watch.
func humanReset(t, ref time.Time) string {
	d := t.Sub(ref)
	if d <= 0 {
		return "now"
	}
	t = t.Local()
	var in, at string
	switch {
	case d < time.Minute:
		in = "in <1m"
	case d < time.Hour:
		in = fmt.Sprintf("in %dm", int(d.Minutes()))
	case d < 48*time.Hour:
		in = fmt.Sprintf("in %dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		in = fmt.Sprintf("in %dd %dh", int(d.Hours())/24, int(d.Hours())%24)
	}
	if t.Format("2006-01-02") == ref.Local().Format("2006-01-02") {
		at = t.Format("15:04")
	} else {
		at = t.Format("Mon 2 Jan 15:04")
	}
	return in + " (" + at + ")"
}

// Describe is the one-line state of an account's usage, for lists: both
// windows, or the reason there are none ("not logged in", "login expired...").
func (r AccountUsage) Describe() string {
	if r.Err != nil {
		return r.Err.Error()
	}
	return "5h: " + r.Session.Summary() + "   7d: " + r.Week.Summary()
}
