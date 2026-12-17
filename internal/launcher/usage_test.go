package launcher

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A trimmed copy of what the endpoint really answers: the two windows we read,
// plus fields we must ignore, plus a window the plan does not have (null).
const usageJSON = `{
 "five_hour": {"utilization": 2.0, "resets_at": "2026-12-18T00:20:00+00:00", "limit_dollars": null},
 "seven_day": {"utilization": 9.6, "resets_at": "2026-12-18T09:00:00+00:00"},
 "seven_day_opus": null,
 "something_new": {"a": 1}
}`

func TestParseUsage(t *testing.T) {
	u, err := parseUsage(strings.NewReader(usageJSON))
	if err != nil {
		t.Fatal(err)
	}
	if u.Session == nil || u.Session.Percent != 2 || !u.Session.ResetsAt.Equal(time.Date(2026, 12, 18, 0, 20, 0, 0, time.UTC)) {
		t.Errorf("session = %+v", u.Session)
	}
	if u.Week == nil || u.Week.Percent != 9.6 {
		t.Errorf("week = %+v", u.Week)
	}
	u, err = parseUsage(strings.NewReader(`{"five_hour": null}`))
	if err != nil || u.Session != nil || u.Week != nil {
		t.Errorf("absent windows must be nil, got %+v, %v", u, err)
	}
	if _, err := parseUsage(strings.NewReader("<html>")); err == nil {
		t.Error("garbage accepted")
	}
}

// The service name is how a named account's login is found in the Keychain. The
// expected suffix was read off a real Keychain for this exact directory.
func TestCredentialsService(t *testing.T) {
	if got := credentialsService(""); got != "Claude Code-credentials" {
		t.Errorf("default = %q", got)
	}
	got := credentialsService("/Users/rlemeill/.entangle/claude-accounts/office-dietsch/config")
	if got != "Claude Code-credentials-9d8386d1" {
		t.Errorf("named = %q", got)
	}
}

// stubUsage points the package at a fake endpoint and a fake Keychain, and
// restores them afterwards. It returns how many requests the endpoint served.
func stubUsage(t *testing.T, status int, keychain map[string]string) *int32 {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		if r.Header.Get("Authorization") != "Bearer tok-live" || r.Header.Get("anthropic-beta") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(usageJSON))
	}))
	oldEP, oldKC, oldGOOS, oldRefresh := usageEndpoint, readKeychain, goos, runClaudeRefresh
	// Never run a real `claude` from a test: by default renewal is impossible.
	runClaudeRefresh = func(context.Context, Account) error { return errors.New("claude not available") }
	usageEndpoint = srv.URL
	readKeychain = func(svc string) string { return keychain[svc] }
	goos = "darwin"
	usageMu.Lock()
	usageCache = map[string]cacheEntry{}
	usageMu.Unlock()
	t.Cleanup(func() {
		srv.Close()
		usageEndpoint, readKeychain, goos, runClaudeRefresh = oldEP, oldKC, oldGOOS, oldRefresh
	})
	return &hits
}

func cred(token string, expires time.Time) string {
	return `{"claudeAiOauth":{"accessToken":"` + token + `","expiresAt":` + itoa(expires.UnixMilli()) + `}}`
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestFetchUsageFromKeychain(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	stubUsage(t, 200, map[string]string{
		credentialsService(a.ConfigDir): cred("tok-live", time.Now().Add(time.Hour)),
	})
	u, err := FetchUsage(context.Background(), a)
	if err != nil || u.Session == nil || u.Session.Percent != 2 {
		t.Fatalf("got %+v, %v", u, err)
	}
}

func TestFetchUsageFromCredentialsFile(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	stubUsage(t, 200, nil) // empty Keychain: the file is the fallback
	if err := os.MkdirAll(a.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.ConfigDir, ".credentials.json"), []byte(cred("tok-live", time.Now().Add(time.Hour))), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := FetchUsage(context.Background(), a); err != nil {
		t.Fatal(err)
	}
}

func TestFetchUsageAccountStates(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	hits := stubUsage(t, 200, map[string]string{
		credentialsService(a.ConfigDir): cred("tok-live", time.Now().Add(-time.Minute)),
	})
	if _, err := FetchUsage(context.Background(), a); !errors.Is(err, ErrLoginExpired) {
		t.Errorf("expired token: err = %v", err)
	}
	if *hits != 0 {
		t.Error("an expired token must not be sent anywhere")
	}
	b, _ := Lookup("nobody")
	if _, err := FetchUsage(context.Background(), b); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("no credentials: err = %v", err)
	}
	// Valid locally, refused by the server (revoked): same advice as expired.
	stubUsage(t, 200, map[string]string{credentialsService(a.ConfigDir): cred("tok-revoked", time.Now().Add(time.Hour))})
	if _, err := FetchUsage(context.Background(), a); !errors.Is(err, ErrLoginExpired) {
		t.Errorf("server 401: err = %v", err)
	}
	stubUsage(t, 500, map[string]string{credentialsService(a.ConfigDir): cred("tok-live", time.Now().Add(time.Hour))})
	if _, err := FetchUsage(context.Background(), a); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("server 500: err = %v", err)
	}
}

// One broken account must not hide the others, and a repeat lookup within the
// minute must not hit the network again.
func TestLookupUsageIsPerAccountAndCached(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	good, _ := Lookup("good")
	bad, _ := Lookup("bad")
	hits := stubUsage(t, 200, map[string]string{
		credentialsService(good.ConfigDir): cred("tok-live", time.Now().Add(time.Hour)),
	})
	res := LookupUsage(context.Background(), []Account{good, bad})
	if res["good"].Err != nil || res["good"].Session == nil {
		t.Errorf("good = %+v", res["good"])
	}
	if !errors.Is(res["bad"].Err, ErrNotLoggedIn) {
		t.Errorf("bad = %+v", res["bad"])
	}
	LookupUsage(context.Background(), []Account{good, bad})
	if *hits != 1 {
		t.Errorf("endpoint hit %d times, want 1 (second lookup is cached)", *hits)
	}
}

// An expired login is renewed by running claude once, and then the lookup works.
func TestFetchUsageRenewsExpiredLogin(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	svc := credentialsService(a.ConfigDir)
	kc := map[string]string{svc: cred("tok-old", time.Now().Add(-time.Hour))}
	hits := stubUsage(t, 200, kc)
	runs := 0
	runClaudeRefresh = func(context.Context, Account) error {
		runs++
		kc[svc] = cred("tok-live", time.Now().Add(8*time.Hour)) // what claude does
		return nil
	}
	u, err := FetchUsage(context.Background(), a)
	if err != nil || u.Session == nil {
		t.Fatalf("got %+v, %v", u, err)
	}
	if runs != 1 || *hits != 1 {
		t.Errorf("claude ran %d times and the endpoint was hit %d times, want 1 and 1", runs, *hits)
	}
}

// The server refusing a token that looks valid locally also triggers a renewal,
// but a renewal that does not help is reported, not retried forever.
func TestFetchUsageGivesUpWhenRenewalDoesNotHelp(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("work")
	kc := map[string]string{credentialsService(a.ConfigDir): cred("tok-revoked", time.Now().Add(time.Hour))}
	stubUsage(t, 200, kc)
	runs := 0
	runClaudeRefresh = func(context.Context, Account) error { runs++; return nil } // "succeeds", token unchanged
	if _, err := FetchUsage(context.Background(), a); !errors.Is(err, ErrLoginExpired) {
		t.Errorf("err = %v", err)
	}
	if runs != 1 {
		t.Errorf("claude ran %d times, want exactly 1", runs)
	}
}

// A missing login is not something claude can renew: never run it for that.
func TestFetchUsageDoesNotRenewMissingLogin(t *testing.T) {
	t.Setenv("ENTANGLE_ACCOUNTS_DIR", t.TempDir())
	a, _ := Lookup("nobody")
	stubUsage(t, 200, nil)
	runClaudeRefresh = func(context.Context, Account) error { t.Error("claude must not run"); return nil }
	if _, err := FetchUsage(context.Background(), a); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("err = %v", err)
	}
}

func TestSummaryAndHumanReset(t *testing.T) {
	ref := time.Date(2026, 12, 17, 20, 0, 0, 0, time.Local)
	cases := []struct {
		in   time.Duration
		want string
	}{
		{30 * time.Second, "in <1m"},
		{42 * time.Minute, "in 42m"},
		{3*time.Hour + 12*time.Minute, "in 3h12m"},
		{3 * 24 * time.Hour, "in 3d 0h"},
	}
	for _, c := range cases {
		if got := humanReset(ref.Add(c.in), ref); !strings.HasPrefix(got, c.want) {
			t.Errorf("humanReset(+%v) = %q, want prefix %q", c.in, got, c.want)
		}
	}
	if got := humanReset(ref.Add(-time.Minute), ref); got != "now" {
		t.Errorf("past reset = %q", got)
	}
	// Same day: just the clock time; another day: weekday and date too.
	if got := humanReset(ref.Add(2*time.Hour-time.Minute), ref); !strings.Contains(got, "21:59") || strings.Contains(got, "Dec") {
		t.Errorf("same-day reset = %q", got)
	}
	if got := humanReset(ref.Add(6*time.Hour), ref); !strings.Contains(got, "Fri 18 Dec 02:00") {
		t.Errorf("next-day reset = %q", got)
	}
	var none *Window
	if none.Summary() != "-" {
		t.Error("nil window")
	}
	if got := (&Window{Percent: 41.6}).Summary(); got != "42%" {
		t.Errorf("no reset time: %q", got)
	}
}
