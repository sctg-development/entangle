// Package webui serves entangle's browser UI on localhost: the list of every
// coding session on this machine, and a point-and-click wizard for restoring a
// whole-machine export onto it.
//
// Built entirely on the standard library, with the page embedded, so it ships
// inside the single binary and works with no network at all. `entangle gui`
// starts it and opens the browser; the page calls the same agent and importer
// code the CLI and the cockpit use, so the three cannot disagree about what is
// on disk.
package webui

import (
	"embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gowtham-sai-yadav/entangle/internal/agent"
	"github.com/gowtham-sai-yadav/entangle/internal/agent/claudecode"
	"github.com/gowtham-sai-yadav/entangle/internal/agentshare"
	"github.com/gowtham-sai-yadav/entangle/internal/claudedir"
	"github.com/gowtham-sai-yadav/entangle/internal/importer"
	"github.com/gowtham-sai-yadav/entangle/internal/launcher"
	"github.com/gowtham-sai-yadav/entangle/internal/paths"
)

// errForeignBundle explains, rather than showing an empty wizard, why a bundle
// this page cannot handle produced no projects.
//
// The wizard's whole job is choosing which projects of a whole-machine Claude
// export to restore where. A single session from another agent has no projects to
// pick and attaches to one directory instead, so there is nothing here to click -
// point the user at the one command that does it.
func errForeignBundle(name string) error {
	return fmt.Errorf("this bundle holds one %s session, and this wizard restores whole Claude Code exports.\n"+
		"Import it from a terminal instead, standing in the project folder it should attach to:\n"+
		"    entangle import <bundle>", name)
}

// checkBundleKind reports a foreign single-session bundle before any planning
// work, so both API handlers fail the same way.
func checkBundleKind(bundlePath string) error {
	id, foreign, err := agentshare.PeekAgent(bundlePath)
	if err != nil {
		return err
	}
	if foreign {
		name := string(id)
		if p, ok := agent.Get(id); ok {
			name = p.DisplayName()
		}
		return errForeignBundle(name)
	}
	return nil
}

//go:embed index.html
var assets embed.FS

// Serve starts the GUI on 127.0.0.1:<port> (port 0 picks a free one), opens the
// browser, and blocks until interrupted.
//
// version is shown in the masthead. It is passed in rather than read here because
// it is stamped at build time and only the cli package knows it.
func Serve(port int, bundle, version string) error {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return err
	}
	url := "http://" + ln.Addr().String()

	mux := http.NewServeMux()
	mux.HandleFunc("/", serveIndex)
	mux.HandleFunc("/api/env", envHandler(bundle, version))
	mux.HandleFunc("/api/sessions", sessionsHandler)
	mux.HandleFunc("/api/plan", planHandler)
	mux.HandleFunc("/api/import", importHandler)
	mux.HandleFunc("/api/launchers", launchersHandler)
	mux.HandleFunc("/api/launch", launchHandler)
	mux.HandleFunc("/api/usage", usageHandler)
	mux.HandleFunc("/api/copy", copyHandler)
	mux.HandleFunc("/api/account/new", accountNewHandler)
	mux.HandleFunc("/api/account/rename", accountRenameHandler)
	mux.HandleFunc("/api/account/delete", accountDeleteHandler)

	fmt.Println("entangle GUI is running at", url)
	fmt.Println("Your browser should open automatically. Press Ctrl+C here to stop.")
	openBrowser(url)
	return http.Serve(ln, mux)
}

func serveIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, err := assets.ReadFile("index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func envHandler(bundle, version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tp, err := claudedir.Locate("")
		home := ""
		if err == nil {
			home = tp.Home
		}
		writeJSON(w, map[string]any{
			"home":    home,
			"os":      runtime.GOOS,
			"bundle":  bundle,
			"version": version,
		})
	}
}

// sessionRow is the wire shape of one session, declared here rather than
// marshalling agent.Session directly.
//
// agent.Session carries a Ref, which is a provider-private handle to open files
// and internal state - documented as opaque and never serialised. Encoding the
// struct as-is would either fail on it or publish it to a browser. A hand-written
// row also keeps this page's contract independent of a struct that changes
// whenever a new tool is added.
type sessionRow struct {
	Tool     string `json:"tool"`
	Account  string `json:"account,omitempty"` // Claude account, when there are several
	ID       string `json:"id"`
	ShortID  string `json:"shortId"`
	Title    string `json:"title"`
	Project  string `json:"project"`
	Messages int    `json:"messages"`
	Modified string `json:"modified"` // RFC3339; the browser knows the local zone
	Bytes    int64  `json:"bytes"`
}

// sessionsHandler lists what is on this machine, across every tool.
//
// The wizard used to be the whole page, which made the GUI a thing you opened
// once while moving laptops. The list is what makes it somewhere you can look at
// your work, and it is the same sweep the cockpit runs.
func sessionsHandler(w http.ResponseWriter, r *http.Request) {
	inv := launcher.ScanAll("")
	rows := make([]sessionRow, 0, len(inv.Sessions))
	for _, s := range inv.Sessions {
		rows = append(rows, sessionRow{
			Tool:     string(s.Provider),
			Account:  s.Account,
			ID:       s.ID,
			ShortID:  s.ShortID,
			Title:    s.Title,
			Project:  s.ProjectPath,
			Messages: s.Messages,
			Modified: s.ModTime.Format(time.RFC3339),
			Bytes:    s.Size,
		})
	}
	tools := make([]string, 0, len(inv.Present))
	for _, id := range inv.Present {
		tools = append(tools, string(id))
	}
	// Problems ride along instead of becoming an error: one tool failing must not
	// blank a list that still has everything else in it.
	accounts := make([]string, 0, len(inv.Accounts))
	for _, a := range inv.Accounts {
		accounts = append(accounts, a.Nick)
	}
	writeJSON(w, map[string]any{
		"labels":   accountLabels(accounts),
		"sessions": rows,
		"tools":    tools,
		"accounts": accounts, // only with several Claude accounts
		"problems": inv.Problems,
	})
}

// requireJSON rejects a state-changing request that is not JSON. A page on
// another site can POST text/plain to localhost without a preflight, but not
// application/json, so this keeps a stray tab from launching programs or
// copying sessions through this server.
func requireJSON(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeErr(w, fmt.Errorf("POST application/json required"))
		return false
	}
	return true
}

// launchersHandler describes the launch screen: the accounts, and for each of
// CLI, VS Code and the desktop app whether it is installed and, if not, how to
// install it.
func launchersHandler(w http.ResponseWriter, r *http.Request) {
	type target struct {
		Target    string `json:"target"`
		Label     string `json:"label"`
		Installed bool   `json:"installed"`
		Help      string `json:"help,omitempty"`
	}
	var targets []target
	for _, e := range launcher.Entries {
		t := target{Target: string(e.Target), Label: e.Label, Installed: true}
		if err := launcher.Installed(e.Target); err != nil {
			t.Installed, t.Help = false, err.Error()
		}
		targets = append(targets, t)
	}
	accounts := []string{launcher.DefaultAccount}
	if infos, err := launcher.List(); err == nil {
		accounts = accounts[:0]
		hasDefault := false
		for _, i := range infos {
			accounts = append(accounts, i.Nick)
			hasDefault = hasDefault || i.Nick == launcher.DefaultAccount
		}
		if !hasDefault {
			accounts = append([]string{launcher.DefaultAccount}, accounts...)
		}
	}
	writeJSON(w, map[string]any{"accounts": accounts, "targets": targets, "labels": accountLabels(accounts)})
}

// usageHandler reports, for every account that exists, how much of its 5-hour
// and weekly limits is used and when each resets. It is a separate request from
// /api/launchers because it waits on the network: the launch panel must appear at
// once and fill the figures in when they arrive. Accounts that cannot be read
// (not logged in, login expired) carry an "error" in place of figures.
func usageHandler(w http.ResponseWriter, r *http.Request) {
	type window struct {
		Percent  float64 `json:"percent"`
		ResetsAt string  `json:"resets_at,omitempty"` // RFC 3339
		Summary  string  `json:"summary"`             // "42% - resets in 3h12m (00:20)"
	}
	type row struct {
		Account string  `json:"account"`
		Session *window `json:"session,omitempty"`
		Week    *window `json:"week,omitempty"`
		Error   string  `json:"error,omitempty"`
	}
	conv := func(win *launcher.Window) *window {
		if win == nil {
			return nil
		}
		out := &window{Percent: win.Percent, Summary: win.Summary()}
		if !win.ResetsAt.IsZero() {
			out.ResetsAt = win.ResetsAt.Format(time.RFC3339)
		}
		return out
	}
	infos, err := launcher.List()
	if err != nil {
		writeErr(w, err)
		return
	}
	accts := make([]launcher.Account, 0, len(infos))
	for _, i := range infos {
		accts = append(accts, i.Account)
	}
	res := launcher.LookupUsage(r.Context(), accts)
	rows := []row{}
	for _, a := range accts {
		u := res[a.Nick]
		x := row{Account: a.Nick}
		if u.Err != nil {
			x.Error = u.Err.Error()
		} else {
			x.Session, x.Week = conv(u.Session), conv(u.Week)
		}
		rows = append(rows, x)
	}
	writeJSON(w, map[string]any{"usage": rows})
}

// accountLabels maps each account name to how people see it ("alias (name)"
// when it has an alias). The name stays the identifier in every request.
func accountLabels(nicks []string) map[string]string {
	labels := make(map[string]string, len(nicks))
	for _, n := range nicks {
		labels[n] = launcher.DisplayName(n)
	}
	return labels
}

type launchReq struct {
	Account string `json:"account"`
	Target  string `json:"target"`
	// LoadEnv asks for a dotenv file in Claude's environment. EnvFile is its
	// path; empty means the account's remembered file, else .env.
	LoadEnv bool   `json:"loadEnv"`
	EnvFile string `json:"envFile"`
}

// launchHandler starts Claude CLI / VS Code / the desktop app for an account.
// A browser has no terminal, so the CLI opens in a new terminal window.
func launchHandler(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var req launchReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, err)
		return
	}
	t, err := launcher.ParseTarget(req.Target)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := launcher.Installed(t); err != nil {
		writeErr(w, err)
		return
	}
	a, err := launcher.Lookup(req.Account)
	if err != nil {
		writeErr(w, err)
		return
	}
	// The page only ever names the file: its content is never sent back to it.
	// A browser has no project directory, so relative paths start where
	// entangle was run.
	envPath := ""
	if req.LoadEnv {
		name := req.EnvFile
		if name == "" {
			name = launcher.EnvFileSetting(a.Nick)
		}
		if envPath, err = launcher.ResolveEnvPath(name, ""); err == nil {
			err = launcher.CheckEnvFile(envPath)
		}
		if err != nil {
			writeErr(w, err)
			return
		}
	}
	if !a.Exists {
		if err := launcher.Create(a); err != nil {
			writeErr(w, err)
			return
		}
	}
	if t == launcher.CLI {
		args := []string{"launch", "claude-cli", "--account", a.Nick, "--yes"}
		// The new terminal reads the file itself, so the secrets never appear in
		// its command line or script, and a 1Password pipe is read only once.
		if envPath != "" {
			args = append(args, "--load-env="+envPath)
		}
		if err := launcher.OpenInTerminal(args); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]string{"message": "Opened Claude in a new terminal window for " + a.Nick + "."})
		return
	}
	if t == launcher.Code {
		launcher.SeedVSCode(a)
	}
	spec, err := launcher.Plan(t, a, nil)
	if err != nil {
		writeErr(w, err)
		return
	}
	note := ""
	if envPath != "" {
		env, err := launcher.LoadEnvFile(envPath)
		if err != nil {
			writeErr(w, err)
			return
		}
		spec.AddEnv(env)
		note = fmt.Sprintf(" Loaded %d variable(s). %s", len(env.Vars), launcher.EnvCaveat(t))
	}
	cmd := spec.Cmd()
	if err := cmd.Start(); err != nil {
		writeErr(w, err)
		return
	}
	go func() { _ = cmd.Wait() }()
	writeJSON(w, map[string]string{"message": "Started " + launcher.Label(t) + " for " + a.Nick + "." + note})
}

type copyReq struct {
	From string `json:"from"`
	To   string `json:"to"`
	ID   string `json:"id"`
}

// copyHandler copies one Claude session from one account to another. The session
// is found by rescanning, never by a path from the page, so the browser cannot
// point it at an arbitrary file.
func copyHandler(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var req copyReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, err)
		return
	}
	inv := launcher.ScanAll("")
	var dst *agent.Account
	for i := range inv.Accounts {
		if inv.Accounts[i].Nick == req.To {
			dst = &inv.Accounts[i]
		}
	}
	if dst == nil || req.To == req.From {
		writeErr(w, fmt.Errorf("choose a different, existing account to copy to"))
		return
	}
	for _, s := range inv.Sessions {
		if s.Provider != agent.ClaudeCode || s.Account != req.From || s.ID != req.ID {
			continue
		}
		cs, ok := claudecode.SessionRef(s)
		if !ok {
			break
		}
		if _, err := launcher.CopySession(cs, dst.ConfigDir); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, map[string]string{"message": "Copied to " + dst.Nick + "."})
		return
	}
	writeErr(w, fmt.Errorf("that Claude session was not found in account %q", req.From))
}

type accountReq struct {
	Account string `json:"account"`
	NewName string `json:"newName"`
	// Confirm must equal Account for a delete. Enforced here, not only in the
	// page, so no client can delete an account without typing its name.
	Confirm string `json:"confirm"`
}

// accountNewHandler creates an empty account (no login, no sessions).
func accountNewHandler(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var req accountReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, err)
		return
	}
	a, err := launcher.CreateEmpty(req.NewName)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"message": "Created empty account " + a.Nick + ". Launch it, then log in once with /login."})
}

// accountRenameHandler renames a named account.
func accountRenameHandler(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var req accountReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, err)
		return
	}
	note, err := launcher.Rename(req.Account, req.NewName)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"message": strings.TrimSpace("Renamed " + req.Account + " to " + req.NewName + ". " + note)})
}

// accountDeleteHandler permanently deletes a named account, but only when the
// request carries the account's exact name as confirmation.
func accountDeleteHandler(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var req accountReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, err)
		return
	}
	if !launcher.ConfirmedBy(req.Account, req.Confirm) {
		writeErr(w, fmt.Errorf("not confirmed: type the account name to delete it"))
		return
	}
	note, err := launcher.Delete(req.Account)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"message": strings.TrimSpace("Deleted account " + req.Account + ". " + note)})
}

type planReq struct {
	Bundle     string          `json:"bundle"`
	TargetHome string          `json:"targetHome"`
	TargetOS   string          `json:"targetOS"`
	Maps       []paths.Mapping `json:"maps"`
}

type importReq struct {
	planReq
	Projects  []string `json:"projects"`
	Deep      bool     `json:"deep"`
	Overwrite bool     `json:"overwrite"`
}

func planHandler(w http.ResponseWriter, r *http.Request) {
	var req planReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, err)
		return
	}
	if err := checkBundleKind(req.Bundle); err != nil {
		writeErr(w, err)
		return
	}
	man, err := importer.LoadManifest(req.Bundle)
	if err != nil {
		writeErr(w, err)
		return
	}
	tp, err := claudedir.Locate("")
	if err != nil {
		writeErr(w, err)
		return
	}
	plan := importer.BuildPlan(man, tp, importer.Options{
		Bundle:     req.Bundle,
		TargetHome: req.TargetHome,
		TargetOS:   req.TargetOS,
		Maps:       req.Maps,
	})
	writeJSON(w, plan)
}

func importHandler(w http.ResponseWriter, r *http.Request) {
	var req importReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, err)
		return
	}
	if err := checkBundleKind(req.Bundle); err != nil {
		writeErr(w, err)
		return
	}
	man, err := importer.LoadManifest(req.Bundle)
	if err != nil {
		writeErr(w, err)
		return
	}
	tp, err := claudedir.Locate("")
	if err != nil {
		writeErr(w, err)
		return
	}
	opts := importer.Options{
		Bundle:     req.Bundle,
		TargetHome: req.TargetHome,
		TargetOS:   req.TargetOS,
		Maps:       req.Maps,
		Projects:   req.Projects,
		Deep:       req.Deep,
		Overwrite:  req.Overwrite,
		AssumeYes:  true,
	}
	plan := importer.BuildPlan(man, tp, opts)
	res, err := importer.Import(tp, plan, opts)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, res)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func openBrowser(url string) {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		cmd, args = "open", []string{url}
	case "windows":
		cmd, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	default:
		cmd, args = "xdg-open", []string{url}
	}
	_ = exec.Command(cmd, args...).Start() // best effort; harmless if it fails
}
