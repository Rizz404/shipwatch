// Package notify records events worth a message and delivers them to Telegram.
package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
	"github.com/Rizz404/shipwatch/internal/sync"
)

// Event types, as named in SHIPWATCH_NOTIFY.
const (
	Release = "release" // N1: held or failed for 5 minutes
	CI      = "ci"      // N2: main CI failed where there is no production version
	Alert   = "alert"   // N3: new HIGH or CRITICAL alert
	Success = "success" // N4: production runs a new commit
)

var All = []string{Release, CI, Alert, Success}

const hold = 5 * time.Minute

// Types reads SHIPWATCH_NOTIFY: empty means every type, "none" means no message.
func Types(list string) (map[string]bool, error) {
	on := map[string]bool{}
	if strings.TrimSpace(list) == "" {
		for _, t := range All {
			on[t] = true
		}
		return on, nil
	}
	for _, t := range strings.Split(list, ",") {
		t = strings.TrimSpace(t)
		switch {
		case t == "none" || t == "":
		case slices.Contains(All, t):
			on[t] = true
		default:
			return nil, fmt.Errorf("SHIPWATCH_NOTIFY: unknown type %q, use %s or none", t, strings.Join(All, ", "))
		}
	}
	return on, nil
}

// seen is what earlier evaluations know about one repository.
type seen struct {
	Production string    `json:"production"` // newest known production commit
	Judged     bool      `json:"judged"`     // a state has been seen at least once
	Old        string    `json:"old"`        // was already held or failed at the first look
	Bad        string    `json:"bad"`        // held or failed key that is waiting
	Since      time.Time `json:"since"`
	CIStarted  bool      `json:"ci_started"` // CI results from before this are old news
	CIFailed   string    `json:"ci_failed"`  // main commit already judged
	Alerts     []int     `json:"alerts"`
	AlertsInit bool      `json:"alerts_init"`
}

type Notifier struct {
	Store   *store.Store
	Enabled map[string]bool
	Now     func() time.Time
	URL     string // public address of the pages
}

// Check compares the current facts with what was seen before and records new events.
// A repository is only judged on data that is not out of date.
func (n *Notifier) Check() error {
	repos, err := n.Store.Repos(store.Owner)
	if err != nil {
		return err
	}
	now := n.Now()
	for _, r := range repos {
		var s seen
		key := "seen:" + r.Name
		if _, err := n.Store.Meta(key, &s); err != nil {
			return err
		}
		runs, err := n.Store.Runs(store.Owner, r.Name, now.AddDate(0, 0, -90))
		if err != nil {
			return err
		}
		if r.Kind == release.Platform {
			err = n.ci(r, runs, &s, now)
		} else {
			err = n.release(r, runs, &s, now)
		}
		if err == nil {
			err = n.alerts(r, &s, now)
		}
		if err != nil {
			return err
		}
		if err := n.Store.SetMeta(key, s); err != nil {
			return err
		}
	}
	return nil
}

func (n *Notifier) add(kind, key string, m Message, now time.Time) error {
	if !n.Enabled[kind] {
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return n.Store.Enqueue(key, string(b), now)
}

// card builds a message: the first line is what a lock screen shows, so it names repository and state.
func card(square, name, state string, lines ...string) string {
	text := square + " <b>" + Escape(name) + "</b> · " + state
	for _, l := range lines {
		if l != "" {
			text += "\n" + l
		}
	}
	return text
}

// change quotes the commit subject, taken from the run that the push started.
func change(runs []store.Run, sha string) string {
	for _, r := range runs {
		if r.SHA == sha && r.Event == "push" && r.OnMain() && r.Title != "" {
			return "<blockquote>" + Escape(r.Title) + "</blockquote>"
		}
	}
	return ""
}

func commitButton(repo, sha string) Button {
	return Button{"Commit " + short(sha), "https://github.com/" + sync.Account + "/" + repo + "/commit/" + sha}
}

// runButton opens the failed or finished run of a commit, or the commit when no run is known.
func runButton(runs []store.Run, repo, sha string) Button {
	for _, r := range runs { // newest first
		if r.SHA == sha && r.OnMain() && r.Done() && r.URL != "" {
			return Button{"Open run", r.URL}
		}
	}
	return commitButton(repo, sha)
}

func (n *Notifier) release(r store.Repo, runs []store.Run, s *seen, now time.Time) error {
	state := r.State(runs, now)
	if state == release.Unknown {
		return nil // no message from out-of-date data, and nothing is forgotten
	}
	link := n.URL + "/repos/" + r.Name

	if live := r.Live().SHA; live != s.Production {
		// The server reports the change before the rollback run has finished.
		rolledBack := slices.ContainsFunc(runs, func(x store.Run) bool {
			return x.Path == release.RollbackWorkflow && (!x.Done() || x.Conclusion == "success" && now.Sub(x.Updated) < time.Hour)
		})
		// The first observation is history, not news.
		if s.Production != "" && !rolledBack {
			route := "main ✓ › production ✓"
			if r.Kind == release.Server {
				route = "main ✓ › staging ✓ › production ✓"
			}
			m := Message{card("🟩", r.Name, "Released", route, change(runs, live)),
				[]Button{{"Shipwatch", link}, commitButton(r.Name, live)}}
			if err := n.add(Success, "released:"+r.Name+":"+live, m, now); err != nil {
				return err
			}
		}
		s.Production = live
	}

	bad := ""
	if state == release.Held || state == release.Failed {
		bad = strings.ToLower(string(state)) + ":" + r.Name + ":" + r.Main.SHA
	}
	if !s.Judged {
		s.Judged, s.Old = true, bad
	}
	if bad == "" || bad == s.Old {
		s.Bad = ""
		return nil
	}
	if s.Bad != bad {
		s.Bad, s.Since = bad, now
		return nil
	}
	if now.Sub(s.Since) < hold {
		return nil
	}
	text := card("🟨", r.Name, "Held", "main ✓ › staging ✓ › production ✗", "Staging passed, production was not updated", change(runs, r.Main.SHA))
	if state == release.Failed {
		text = card("🟥", r.Name, "Release failed", "The release did not succeed"+Escape(failedStep(runs, r.Main.SHA)), change(runs, r.Main.SHA))
	}
	return n.add(Release, bad, Message{text, []Button{runButton(runs, r.Name, r.Main.SHA), {"Shipwatch", link}}}, now)
}

// ci covers repositories without a production version, so one failure never produces N1 and N2.
func (n *Notifier) ci(r store.Repo, runs []store.Run, s *seen, now time.Time) error {
	if r.Main.SHA == "" || now.Sub(r.Main.Seen) > release.GitHubLimit {
		return nil
	}
	result := release.MainCI(store.Rules(runs), r.Main.SHA)
	first := !s.CIStarted
	s.CIStarted = true
	if result != release.Failing || s.CIFailed == r.Main.SHA {
		return nil
	}
	s.CIFailed = r.Main.SHA
	if first {
		return nil
	}
	detail := ""
	if step := failedStep(runs, r.Main.SHA); step != "" {
		detail = "Failed" + Escape(step)
	}
	return n.add(CI, "ci:"+r.Name+":"+r.Main.SHA, Message{
		card("🟥", r.Name, "CI failed on main", detail, change(runs, r.Main.SHA)),
		[]Button{runButton(runs, r.Name, r.Main.SHA), {"Shipwatch", n.URL + "/repos/" + r.Name}}}, now)
}

func (n *Notifier) alerts(r store.Repo, s *seen, now time.Time) error {
	if r.AlertsAt.IsZero() || now.Sub(r.AlertsAt) > release.AlertLimit || r.AlertsError != "" {
		return nil
	}
	for _, a := range r.Alerts {
		if slices.Contains(s.Alerts, a.Number) {
			continue
		}
		s.Alerts = append(s.Alerts, a.Number)
		if !s.AlertsInit || a.Severity != "high" && a.Severity != "critical" {
			continue
		}
		fixed := "no fix yet"
		if a.Fixed != "" {
			fixed = "fixed in " + a.Fixed
		}
		m := Message{card("🟥", r.Name, "New "+strings.ToUpper(a.Severity)+" alert",
			"<code>"+Escape(a.Package)+"</code> · "+Escape(a.ID), Escape(strings.ToUpper(fixed[:1])+fixed[1:])),
			[]Button{{"Advisory", a.URL}, {"All alerts", n.URL + "/alerts"}}}
		if err := n.add(Alert, fmt.Sprintf("alert:%s:%d", r.Name, a.Number), m, now); err != nil {
			return err
		}
	}
	s.AlertsInit = true
	return nil
}

func failedStep(runs []store.Run, sha string) string {
	for _, r := range runs { // newest first
		if r.SHA == sha && r.OnMain() && r.Failed() && r.Step != "" {
			return fmt.Sprintf(" at %q", r.Step)
		}
	}
	return ""
}

func short(sha string) string { return sha[:min(7, len(sha))] }

// Run checks for events whenever asked and every 30 seconds, then delivers waiting messages.
func (n *Notifier) Run(ctx context.Context, changed <-chan struct{}, sender *Telegram, logf func(string, ...any)) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-tick.C:
		}
		if err := n.Check(); err != nil {
			logf("notify: %v", err)
		}
		if sender != nil {
			if err := sender.Deliver(ctx, n.Store, n.Now()); err != nil && ctx.Err() == nil {
				logf("telegram: %v", err)
			}
		}
	}
}
