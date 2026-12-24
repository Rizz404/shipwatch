package web

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
	"github.com/Rizz404/shipwatch/internal/sync"
)

const (
	stagingTooLong = 90 * time.Minute
	recentRuns     = 25
	dependabot     = "dependabot[bot]"
)

var severities = []string{"critical", "high", "medium", "low"}

func repoURL(name string) string { return "https://github.com/" + sync.Account + "/" + name }

func short(sha string) string { return sha[:min(7, len(sha))] }

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// ago says how old something is.
func ago(t, now time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	}
	return plural(int(d/(24*time.Hour)), "day") + " ago"
}

type Commit struct{ Short, URL string }

func commit(repo, sha string) Commit {
	if sha == "" {
		return Commit{}
	}
	return Commit{short(sha), repoURL(repo) + "/commit/" + sha}
}

type RunView struct {
	Repo, Name, Title, URL, Branch, Event, Result, Job, Step, Age string
	ID                                                            int64
}

func runView(repo string, r store.Run, now time.Time) RunView {
	result := r.Conclusion
	if !r.Done() {
		result = strings.ReplaceAll(r.Status, "_", " ")
	}
	return RunView{Repo: repo, Name: r.Name, Title: r.Title, URL: r.URL, Branch: r.Branch, Event: r.Event,
		Result: strings.ReplaceAll(result, "_", " "), Job: r.Job, Step: r.Step, Age: ago(r.Created, now), ID: r.ID}
}

type PullView struct {
	Repo, Title, URL, Author, Status, Age string
	Number                                int
	Dependabot                            bool
}

type PinView struct {
	Label string
	Old   bool // a newer platform-workflows tag exists
}

type RepoView struct {
	Name, URL    string
	App          bool
	Server       bool
	State        string
	StateURL     string
	Reason       string
	Route        []Stop
	Attention    bool
	Main, Live   Commit
	Behind       string
	CI, CIURL    string
	Pulls        []PullView
	Workflows    []PinView
	Mixed        bool
	Age          string
	Stale        bool
	Errors       []string
	Running      []RunView
	Recent       []RunView
	ReadyPulls   int
	BlockedPulls int
}

// version compares tag names such as v0.8.2. A pre-release suffix is not ranked:
// v0.10.0-rc.1 counts as v0.10.0.
func version(tag string) [3]int {
	var v [3]int
	for i, part := range strings.SplitN(strings.TrimPrefix(tag, "v"), ".", 3) {
		v[i], _ = strconv.Atoi(part)
	}
	return v
}

func pinViews(pins []string, tags []sync.Tag) []PinView {
	var latest [3]int
	for _, t := range tags {
		if v := version(t.Name); slices.Compare(v[:], latest[:]) > 0 {
			latest = v
		}
	}
	var out []PinView
	for _, p := range pins {
		view := PinView{Label: p, Old: len(tags) > 0}
		if len(p) == 40 {
			view.Label = short(p)
		}
		for _, t := range tags {
			if t.SHA == p || t.Name == p {
				view.Label, view.Old = t.Name, version(t.Name) != latest
				break
			}
		}
		out = append(out, view)
	}
	return out
}

// stateRun finds the run that explains a state.
func stateRun(state release.State, main string, runs []store.Run) (store.Run, bool) {
	for _, r := range runs { // newest first
		if !r.OnMain() {
			continue
		}
		releases := r.Path == release.ReleaseWorkflow && r.Event == "push" || r.Path == release.PromoteWorkflow
		switch state {
		case release.UpToDate:
			if releases && r.SHA == main && r.NoDelivery {
				return r, true
			}
		case release.Releasing:
			if releases && r.SHA == main && !r.Done() {
				return r, true
			}
		case release.Failed, release.Held:
			if releases && r.SHA == main && r.Done() {
				return r, true
			}
		case release.RolledBack:
			if r.Path == release.RollbackWorkflow && r.Conclusion == "success" {
				return r, true
			}
		}
	}
	return store.Run{}, false
}

func failedAt(r store.Run) string {
	if r.Step != "" {
		return fmt.Sprintf("Failed at %q in job %q", r.Step, r.Job)
	}
	if r.Job != "" {
		return fmt.Sprintf("Failed in job %q", r.Job)
	}
	return ""
}

func unknownReason(r store.Repo, now time.Time) string {
	source := "the server"
	if r.Kind == release.Vercel {
		source = "Vercel"
	}
	switch {
	case r.Main.SHA == "":
		return "The main commit has not been loaded from GitHub"
	case now.Sub(r.Main.Seen) > release.GitHubLimit:
		return "GitHub data is out of date, last confirmed " + ago(r.Main.Seen, now)
	case r.Live().SHA == "":
		return "The production version from " + source + " is missing"
	}
	return "The production version from " + source + " is out of date, last confirmed " + ago(r.Live().Seen, now)
}

// repoView turns the stored facts into what a page shows. Staging and alert details are not
// part of it, so a visitor's pages cannot reveal them by content or by order.
func repoView(r store.Repo, runs []store.Run, tags []sync.Tag, now time.Time) RepoView {
	v := RepoView{Name: r.Name, URL: repoURL(r.Name), App: r.Kind != release.Platform, Server: r.Kind == release.Server,
		Main: commit(r.Name, r.Main.SHA), Workflows: pinViews(r.Pins, tags), Mixed: len(r.Pins) > 1,
		Age: ago(r.SyncedAt, now), Stale: now.Sub(r.SyncedAt) > release.GitHubLimit}
	for _, msg := range []string{r.GitHubError, r.StatusError} {
		if msg != "" {
			v.Errors = append(v.Errors, msg)
		}
	}
	rules := store.Rules(runs)
	v.CI = release.MainCI(rules, r.Main.SHA)
	v.CIURL = repoURL(r.Name) + "/actions?query=branch%3Amain"
	for _, run := range runs {
		if run.OnMain() && run.SHA == r.Main.SHA && run.Failed() {
			v.CIURL = run.URL
			break
		}
	}
	for _, run := range runs {
		if !run.Done() {
			v.Running = append(v.Running, runView(r.Name, run, now))
		}
	}
	for _, run := range runs[:min(recentRuns, len(runs))] {
		v.Recent = append(v.Recent, runView(r.Name, run, now))
	}
	for _, p := range r.Pulls {
		v.Pulls = append(v.Pulls, PullView{Repo: r.Name, Number: p.Number, Title: p.Title, URL: p.URL, Author: p.Author,
			Status: p.Status, Age: ago(p.Updated, now), Dependabot: p.Author == dependabot})
		switch p.Status {
		case "ready":
			v.ReadyPulls++
		case "conflict", "failing", "behind", "blocked":
			v.BlockedPulls++
		}
	}

	if v.App {
		state := r.State(runs, now)
		v.State, v.Attention = string(state), state.NeedsAction()
		v.Live = commit(r.Name, r.Live().SHA)
		if r.Live().SHA != "" && r.BehindFor == r.Live().SHA+"..."+r.Main.SHA {
			v.Behind = plural(r.BehindBy, "commit")
		}
		v.Route = route(state, v.Server, v.Main, v.Live, v.Behind)
		v.StateURL = repoURL(r.Name) + "/actions"
		run, found := stateRun(state, r.Main.SHA, runs)
		if found {
			v.StateURL = run.URL
		}
		switch state {
		case release.Unknown:
			v.Reason = unknownReason(r, now)
		case release.UpToDate:
			if r.Live().SHA == r.Main.SHA {
				v.Reason, v.StateURL = "Production runs main", v.Live.URL
			} else {
				v.Reason = "The latest commit does not affect the application"
			}
		case release.Releasing:
			v.Reason = "A release is running"
			if run.Job != "" {
				v.Reason = fmt.Sprintf("Running job %q", run.Job)
			}
		case release.RolledBack:
			v.Reason = "Production was rolled back"
		case release.Held:
			v.Reason = "Staging passed, production was not updated"
		case release.Failed:
			v.Reason = cmp.Or(failedAt(run), "The release run did not succeed")
		case release.Behind:
			v.Reason = "Production does not run main and no release is running"
			if r.Live().SHA != "" {
				v.StateURL = repoURL(r.Name) + "/compare/" + r.Live().SHA + "..." + r.Main.SHA
			}
		}
	}
	if v.CI == release.Failing {
		v.Attention = true
		if !v.App {
			v.Reason = "CI failed on main"
			for _, run := range runs {
				if run.OnMain() && run.SHA == r.Main.SHA && run.Failed() {
					v.Reason = cmp.Or(failedAt(run), v.Reason)
					break
				}
			}
		}
	}
	if len(v.Errors) > 0 || v.Stale {
		v.Attention = true // unknown is never shown as healthy
	}
	return v
}

type Count struct {
	Severity string
	N        int
}

func alertTotals(repos []store.Repo) (totals []Count, unknown int) {
	n := map[string]int{}
	for _, r := range repos {
		if r.AlertsAt.IsZero() {
			unknown++
		}
		for _, a := range r.Alerts {
			n[a.Severity]++
		}
	}
	for _, s := range severities {
		totals = append(totals, Count{s, n[s]})
	}
	return totals, unknown
}

func stagingRunning(repos []store.Repo) (n int) {
	for _, r := range repos {
		if r.Kind == release.Server && r.Staging.Running {
			n++
		}
	}
	return n
}

type Source struct {
	Name, Age string
	Stale     bool
}

// sources reports the oldest data of each source among the visible repositories.
func sources(repos []store.Repo, now time.Time) []Source {
	oldest := func(name string, limit time.Duration, pick func(store.Repo) (time.Time, bool)) (Source, bool) {
		var t time.Time
		found := false
		for _, r := range repos {
			if at, ok := pick(r); ok && (!found || at.Before(t)) {
				t, found = at, true
			}
		}
		return Source{name, ago(t, now), now.Sub(t) > limit}, found
	}
	var out []Source
	add := func(s Source, ok bool) {
		if ok {
			out = append(out, s)
		}
	}
	add(oldest("GitHub", release.GitHubLimit, func(r store.Repo) (time.Time, bool) { return r.SyncedAt, true }))
	add(oldest("Server status", release.ServerLimit, func(r store.Repo) (time.Time, bool) { return r.Production.Seen, r.Kind == release.Server }))
	add(oldest("Dependabot alerts", release.AlertLimit, func(r store.Repo) (time.Time, bool) { return r.AlertsAt, true }))
	return out
}

type AlertRow struct {
	Repo, Severity, Package, ID, Fixed, URL string
}

type AlertsView struct {
	Totals []Count
	Rows   []AlertRow
	Off    []string
	Errors []string
}

func alertsView(repos []store.Repo, now time.Time) AlertsView {
	var v AlertsView
	v.Totals, _ = alertTotals(repos)
	for _, r := range repos {
		switch {
		case r.AlertsOff:
			v.Off = append(v.Off, r.Name)
		case r.AlertsError != "":
			v.Errors = append(v.Errors, r.Name+": "+r.AlertsError+" (last loaded "+ago(r.AlertsAt, now)+")")
		case r.AlertsAt.IsZero():
			v.Errors = append(v.Errors, r.Name+": not loaded yet")
		case now.Sub(r.AlertsAt) > release.AlertLimit:
			v.Errors = append(v.Errors, r.Name+": out of date, last loaded "+ago(r.AlertsAt, now))
		}
		for _, a := range r.Alerts {
			v.Rows = append(v.Rows, AlertRow{r.Name, a.Severity, a.Package, a.ID, a.Fixed, a.URL})
		}
	}
	slices.SortStableFunc(v.Rows, func(a, b AlertRow) int {
		return slices.Index(severities, a.Severity) - slices.Index(severities, b.Severity)
	})
	return v
}

type StagingRow struct {
	Repo, Environment, Since, Age string
	Commit                        Commit
	Running, TooLong, Pending     bool
	Stale                         bool
}

func stagingView(repos []store.Repo, now time.Time) []StagingRow {
	var out []StagingRow
	for _, r := range repos {
		if r.Kind != release.Server {
			continue
		}
		for _, e := range []struct {
			name string
			t    store.Target
		}{{"staging", r.Staging}, {"production", r.Production}} {
			// Production is listed only when something blocks it.
			if e.name == "production" && !e.t.Pending {
				continue
			}
			row := StagingRow{Repo: r.Name, Environment: e.name, Commit: commit(r.Name, e.t.SHA), Running: e.t.Running,
				Pending: e.t.Pending, Age: ago(e.t.Seen, now), Stale: now.Sub(e.t.Seen) > release.ServerLimit}
			if e.t.Running && !e.t.Started.IsZero() {
				row.Since = ago(e.t.Started, now)
				row.TooLong = e.name == "staging" && now.Sub(e.t.Started) > stagingTooLong
			}
			out = append(out, row)
		}
	}
	// What blocks a deployment comes first, then staging that was not cleaned up.
	rank := func(r StagingRow) int {
		switch {
		case r.Pending:
			return 0
		case r.TooLong:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b StagingRow) int { return rank(a) - rank(b) })
	return out
}
