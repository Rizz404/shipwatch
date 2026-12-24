// Package sync decides what to load from where, and when.
package sync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	stdsync "sync"
	"time"

	"github.com/Rizz404/shipwatch/internal/github"
	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
)

const (
	historyDays  = 90
	alertEvery   = 15 * time.Minute
	tagEvery     = time.Hour
	detailedRuns = 30 // newest runs that get job and step names; also the delivery checks per pass
	dependabot   = "dependabot[bot]"
)

type Tag struct {
	Name string `json:"name"`
	SHA  string `json:"sha"`
}

// Tags is stored under the meta key "tags".
type Tags struct {
	At   time.Time `json:"at"`
	List []Tag     `json:"list"`
}

type Syncer struct {
	Store      *store.Store
	GitHub     *github.Client // nil when no token is configured
	Targets    []Target
	StatusFile string
	Now        func() time.Time

	mu     stdsync.Mutex
	urgent map[string]bool
}

// All loads every repository and the status file once.
func (s *Syncer) All(ctx context.Context) error {
	errs := []error{s.Status()}
	if s.GitHub != nil {
		errs = append(errs, s.tags(ctx))
		for _, t := range s.Targets {
			errs = append(errs, s.Repo(ctx, t))
		}
	} else {
		for _, t := range s.Targets {
			errs = append(errs, s.noToken(t))
		}
	}
	errs = append(errs, s.Store.Prune(s.Now()))
	return errors.Join(errs...)
}

func (s *Syncer) noToken(t Target) error {
	return s.Store.Update(t.Name, func(r *store.Repo) {
		r.Kind, r.GitHubError = t.Kind, "no GitHub token is configured"
	})
}

// Repo loads one repository from GitHub. A failure is stored with the repository,
// and the data that could not be loaded keeps its old age.
func (s *Syncer) Repo(ctx context.Context, t Target) error {
	r, _, err := s.Store.Repo(store.Owner, t.Name)
	if err != nil {
		return err
	}
	r.Name, r.Kind = t.Name, t.Kind
	loadErr := s.load(ctx, &r)
	r.GitHubError = describe(loadErr)
	s.alerts(ctx, &r)
	// The status file is loaded on its own schedule; do not write old values back over it.
	err = s.Store.Update(t.Name, func(p *store.Repo) {
		r.Production, r.Staging, r.StatusError = p.Production, p.Staging, p.StatusError
		*p = r
	})
	if loadErr != nil {
		loadErr = fmt.Errorf("%s: %w", t.Name, loadErr)
	}
	return errors.Join(loadErr, err)
}

func describe(err error) string {
	if err == nil {
		return ""
	}
	var api *github.Error
	var limit *github.RateLimited
	switch {
	case errors.As(err, &limit):
		return limit.Error()
	case errors.As(err, &api) && api.Status == http.StatusNotFound:
		return "GitHub answered 404: the data is missing or the token may not read it"
	case errors.As(err, &api):
		return api.Error()
	}
	return "GitHub could not be reached or answered something unexpected"
}

func (s *Syncer) load(ctx context.Context, r *store.Repo) error {
	base := "/repos/" + Account + "/" + r.Name

	var info struct {
		Private    bool   `json:"private"`
		Visibility string `json:"visibility"`
	}
	if err := s.GitHub.Get(ctx, base, &info); err != nil {
		var api *github.Error
		// Refused or gone: the visibility is no longer certain.
		if errors.As(err, &api) && (api.Status == http.StatusNotFound || api.Status == http.StatusForbidden) {
			r.Public = false
		}
		return err
	}
	r.Public = !info.Private && info.Visibility == "public"

	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := s.GitHub.Get(ctx, base+"/git/ref/heads/main", &ref); err != nil {
		return err
	}
	main := ref.Object.SHA

	runs, err := s.loadRuns(ctx, base, r)
	if err != nil {
		return err
	}
	if err := s.loadPulls(ctx, base, r, main, runs); err != nil {
		return err
	}
	detailErr := s.details(ctx, base, r.Kind, runs)
	if err := s.saveRuns(r.Name, runs); err != nil {
		return err
	}
	r.HistoryLoaded = true // only now is the history known to be stored
	r.Main = release.Version{SHA: main, Seen: s.Now()}
	r.SyncedAt = s.Now()

	// What follows may fail without making the data above out of date.
	return errors.Join(detailErr, s.vercel(ctx, base, r), s.behind(ctx, base, r), s.pins(ctx, base, r))
}

type apiRun struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	DisplayTitle string    `json:"display_title"`
	Path         string    `json:"path"`
	Event        string    `json:"event"`
	HeadBranch   string    `json:"head_branch"`
	HeadSHA      string    `json:"head_sha"`
	Status       string    `json:"status"`
	Conclusion   string    `json:"conclusion"`
	RunNumber    int       `json:"run_number"`
	RunAttempt   int       `json:"run_attempt"`
	WorkflowID   int64     `json:"workflow_id"`
	HTMLURL      string    `json:"html_url"`
	CreatedAt    time.Time `json:"created_at"`
	StartedAt    time.Time `json:"run_started_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type runList struct {
	Runs []apiRun `json:"workflow_runs"`
}

// runSet holds the known runs of one repository and which of them GitHub just sent.
type runSet struct {
	all   map[int64]store.Run
	fresh map[int64]bool
}

func (rs *runSet) add(list []apiRun) {
	for _, a := range list {
		path, _, _ := strings.Cut(a.Path, "@")
		old := rs.all[a.ID]
		rs.all[a.ID] = store.Run{
			Run: release.Run{WorkflowID: a.WorkflowID, Path: path, Event: a.Event, Branch: a.HeadBranch, SHA: a.HeadSHA,
				Status: a.Status, Conclusion: a.Conclusion, Number: a.RunNumber, Attempt: a.RunAttempt, Updated: a.UpdatedAt,
				NoDelivery: old.NoDelivery && old.Attempt == a.RunAttempt},
			ID: a.ID, Name: a.Name, Title: a.DisplayTitle, URL: a.HTMLURL, Created: a.CreatedAt, Started: a.StartedAt,
			Job: old.Job, Step: old.Step, DetailAttempt: old.DetailAttempt,
		}
		rs.fresh[a.ID] = true
	}
}

func (rs *runSet) rules() []release.Run {
	out := make([]release.Run, 0, len(rs.all))
	for _, r := range rs.all {
		out = append(out, r.Run)
	}
	return out
}

func (s *Syncer) loadRuns(ctx context.Context, base string, r *store.Repo) (*runSet, error) {
	since := s.Now().AddDate(0, 0, -historyDays)
	stored, err := s.Store.Runs(store.Owner, r.Name, since)
	if err != nil {
		return nil, err
	}
	rs := &runSet{all: map[int64]store.Run{}, fresh: map[int64]bool{}}
	for _, run := range stored {
		rs.all[run.ID] = run
	}
	if !r.HistoryLoaded {
		path := base + "/actions/runs?branch=main&per_page=100&created=" + url.QueryEscape(">="+since.UTC().Format(time.DateOnly))
		err := s.GitHub.Pages(ctx, path, func(body []byte) error {
			var page runList
			if err := json.Unmarshal(body, &page); err != nil {
				return err
			}
			rs.add(page.Runs)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var latest runList
	if err := s.GitHub.Get(ctx, base+"/actions/runs?per_page=100", &latest); err != nil {
		return nil, err
	}
	rs.add(latest.Runs)
	// A run still marked as running that left the newest page is asked for by itself.
	for id, run := range rs.all {
		if run.Done() || rs.fresh[id] {
			continue
		}
		var one apiRun
		err := s.GitHub.Get(ctx, base+"/actions/runs/"+strconv.FormatInt(id, 10), &one)
		var api *github.Error
		if errors.As(err, &api) && api.Status == http.StatusNotFound {
			if err := s.Store.DeleteRun(id); err != nil {
				return nil, err
			}
			delete(rs.all, id)
			continue
		}
		if err != nil {
			return nil, err
		}
		rs.add([]apiRun{one})
	}
	return rs, nil
}

func (s *Syncer) saveRuns(repo string, rs *runSet) error {
	var changed []store.Run
	for id := range rs.fresh {
		changed = append(changed, rs.all[id])
	}
	return s.Store.SaveRuns(repo, changed)
}

// details adds the job and step names of running and failed runs, and finds the
// release runs of a server application that succeeded without delivering.
func (s *Syncer) details(ctx context.Context, base string, kind release.Kind, rs *runSet) error {
	recent := make([]store.Run, 0, len(rs.all))
	for _, r := range rs.all {
		recent = append(recent, r)
	}
	slices.SortFunc(recent, func(a, b store.Run) int { return b.Created.Compare(a.Created) })
	checked := 0
	for i, run := range recent {
		named := i < detailedRuns && (run.Status == "in_progress" || run.Failed() && run.DetailAttempt != run.Attempt)
		// Older history is checked a few runs per pass, so a new database also gets it right.
		delivery := kind == release.Server && checked < detailedRuns && run.Path == release.ReleaseWorkflow &&
			run.Event == "push" && run.Branch == "main" && run.Conclusion == "success" && run.DetailAttempt != run.Attempt
		if delivery {
			checked++
		}
		if !named && !delivery {
			continue
		}
		var out struct {
			Jobs []struct {
				Name       string `json:"name"`
				Status     string `json:"status"`
				Conclusion string `json:"conclusion"`
				Steps      []struct {
					Name       string `json:"name"`
					Conclusion string `json:"conclusion"`
				} `json:"steps"`
			} `json:"jobs"`
		}
		if err := s.GitHub.Get(ctx, fmt.Sprintf("%s/actions/runs/%d/jobs?filter=latest&per_page=100", base, run.ID), &out); err != nil {
			return err
		}
		run.Job, run.Step = "", ""
		run.NoDelivery = false
		for _, j := range out.Jobs {
			// The calling job keeps its own name only when it is skipped as a whole.
			if run.Conclusion == "success" && j.Name == "Delivery" && j.Conclusion == "skipped" {
				run.NoDelivery = true
			}
			if run.Failed() && (j.Conclusion == "failure" || j.Conclusion == "timed_out") {
				run.Job = j.Name
				for _, st := range j.Steps {
					if st.Conclusion == "failure" || st.Conclusion == "timed_out" {
						run.Step = st.Name
						break
					}
				}
				break
			}
			if !run.Done() && j.Status == "in_progress" {
				run.Job = j.Name
				break
			}
		}
		if run.Done() {
			run.DetailAttempt = run.Attempt
		}
		rs.all[run.ID] = run
		rs.fresh[run.ID] = true
	}
	return nil
}

type apiPull struct {
	Number    int    `json:"number"`
	Title     string `json:"title"`
	HTMLURL   string `json:"html_url"`
	Draft     bool   `json:"draft"`
	UpdatedAt string `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

func (s *Syncer) loadPulls(ctx context.Context, base string, r *store.Repo, main string, rs *runSet) error {
	list, err := github.List[apiPull](ctx, s.GitHub, base+"/pulls?state=open&per_page=100")
	if err != nil {
		return err
	}
	old := map[int]store.Pull{}
	for _, p := range r.Pulls {
		old[p.Number] = p
	}
	pulls := []store.Pull{}
	for _, p := range list {
		var head runList
		if err := s.GitHub.Get(ctx, base+"/actions/runs?per_page=100&head_sha="+url.QueryEscape(p.Head.SHA), &head); err != nil {
			return err
		}
		rs.add(head.Runs)
		var statuses struct {
			State string `json:"state"`
			Total int    `json:"total_count"`
		}
		if err := s.GitHub.Get(ctx, base+"/commits/"+url.PathEscape(p.Head.SHA)+"/status", &statuses); err != nil {
			return err
		}
		checks := release.Checks(rs.rules(), p.Head.SHA)
		if statuses.Total > 0 {
			switch {
			case statuses.State == "failure" || statuses.State == "error":
				checks = release.Failing
			case statuses.State == "pending" && checks != release.Failing:
				checks = release.Running
			case checks == release.NoRuns:
				checks = release.Passing
			}
		}
		pull := store.Pull{Number: p.Number, Title: p.Title, URL: p.HTMLURL, Author: p.User.Login, Head: p.Head.SHA,
			Draft: p.Draft, Key: strings.Join([]string{p.UpdatedAt, p.Head.SHA, main, checks}, "|")}
		pull.Updated, _ = time.Parse(time.RFC3339, p.UpdatedAt)
		if o := old[p.Number]; o.Key == pull.Key && o.MergeState != "unknown" && o.MergeState != "" {
			pull.MergeState = o.MergeState
		} else {
			var one struct {
				MergeableState string `json:"mergeable_state"`
			}
			if err := s.GitHub.Get(ctx, fmt.Sprintf("%s/pulls/%d", base, p.Number), &one); err != nil {
				return err
			}
			pull.MergeState = one.MergeableState
		}
		pull.Status = release.PullStatus(pull.Draft, pull.MergeState, checks)
		pulls = append(pulls, pull)
	}
	r.Pulls = pulls
	return nil
}

// vercel finds the newest production deployment that Vercel reported as successful.
func (s *Syncer) vercel(ctx context.Context, base string, r *store.Repo) error {
	if r.Kind != release.Vercel {
		return nil
	}
	var list []struct {
		ID      int64  `json:"id"`
		SHA     string `json:"sha"`
		Creator struct {
			Login string `json:"login"`
		} `json:"creator"`
	}
	if err := s.GitHub.Get(ctx, base+"/deployments?environment=Production&per_page=20", &list); err != nil {
		return err
	}
	tried := 0
	for _, d := range list {
		if d.Creator.Login != "vercel[bot]" {
			continue
		}
		var statuses []struct {
			State string `json:"state"`
		}
		if err := s.GitHub.Get(ctx, fmt.Sprintf("%s/deployments/%d/statuses?per_page=30", base, d.ID), &statuses); err != nil {
			return err
		}
		for _, st := range statuses {
			if st.State == "success" {
				r.Vercel = release.Version{SHA: d.SHA, Seen: s.Now()}
				return nil
			}
		}
		if tried++; tried == 5 {
			break
		}
	}
	return nil
}

// behind counts how many commits production is behind main.
func (s *Syncer) behind(ctx context.Context, base string, r *store.Repo) error {
	if r.Kind == release.Platform {
		return nil
	}
	live, main := r.Live().SHA, r.Main.SHA
	if live == "" || main == "" {
		return nil
	}
	key := live + "..." + main
	if r.BehindFor == key {
		return nil
	}
	n := 0
	if live != main {
		var out struct {
			AheadBy int `json:"ahead_by"`
		}
		if err := s.GitHub.Get(ctx, base+"/compare/"+key+"?per_page=1", &out); err != nil {
			return err
		}
		n = out.AheadBy
	}
	r.BehindBy, r.BehindFor = n, key
	return nil
}

var pinned = regexp.MustCompile(`(?m)uses:\s*["']?` + Account + `/` + PlatformRepo + `/\.github/workflows/[\w.-]+@([\w./-]+)`)

// pins reads which platform-workflows refs the workflows on main use.
func (s *Syncer) pins(ctx context.Context, base string, r *store.Repo) error {
	if r.PinsFor == r.Main.SHA {
		return nil
	}
	var files []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	err := s.GitHub.Get(ctx, base+"/contents/.github/workflows?ref="+r.Main.SHA, &files)
	var api *github.Error
	if errors.As(err, &api) && api.Status == http.StatusNotFound {
		r.Pins, r.PinsFor = nil, r.Main.SHA // no workflows
		return nil
	}
	if err != nil {
		return err
	}
	var pins []string
	for _, f := range files {
		if f.Type != "file" || !strings.HasSuffix(f.Name, ".yaml") && !strings.HasSuffix(f.Name, ".yml") {
			continue
		}
		var file struct {
			Content string `json:"content"`
		}
		if err := s.GitHub.Get(ctx, base+"/contents/.github/workflows/"+url.PathEscape(f.Name)+"?ref="+r.Main.SHA, &file); err != nil {
			return err
		}
		text, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
		if err != nil {
			return err
		}
		for _, m := range pinned.FindAllStringSubmatch(string(text), -1) {
			pins = append(pins, m[1])
		}
	}
	slices.Sort(pins)
	r.Pins, r.PinsFor = slices.Compact(pins), r.Main.SHA
	return nil
}

func (s *Syncer) tags(ctx context.Context) error {
	var saved Tags
	if _, err := s.Store.Meta("tags", &saved); err != nil {
		return err
	}
	if s.Now().Sub(saved.At) < tagEvery {
		return nil
	}
	var list []struct {
		Name   string `json:"name"`
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := s.GitHub.Get(ctx, "/repos/"+Account+"/"+PlatformRepo+"/tags?per_page=100", &list); err != nil {
		return fmt.Errorf("tags: %w", err)
	}
	saved = Tags{At: s.Now()}
	for _, t := range list {
		saved.List = append(saved.List, Tag{t.Name, t.Commit.SHA})
	}
	return s.Store.SetMeta("tags", saved)
}

// alerts refreshes the Dependabot alerts every 15 minutes.
func (s *Syncer) alerts(ctx context.Context, r *store.Repo) {
	if s.Now().Sub(r.AlertsTried) < alertEvery {
		return
	}
	r.AlertsTried = s.Now()
	type apiAlert struct {
		Number     int    `json:"number"`
		HTMLURL    string `json:"html_url"`
		Dependency struct {
			Package struct {
				Name string `json:"name"`
			} `json:"package"`
		} `json:"dependency"`
		Advisory struct {
			GHSA string `json:"ghsa_id"`
			CVE  string `json:"cve_id"`
		} `json:"security_advisory"`
		Vulnerability struct {
			Severity string `json:"severity"`
			Fixed    *struct {
				Identifier string `json:"identifier"`
			} `json:"first_patched_version"`
		} `json:"security_vulnerability"`
	}
	list, err := github.List[apiAlert](ctx, s.GitHub, "/repos/"+Account+"/"+r.Name+"/dependabot/alerts?state=open&per_page=100")
	var api *github.Error
	if errors.As(err, &api) && api.Status == http.StatusForbidden && strings.Contains(strings.ToLower(api.Message), "disabled") {
		r.Alerts, r.AlertsOff, r.AlertsAt, r.AlertsError = nil, true, s.Now(), ""
		return
	}
	if err != nil {
		r.AlertsError = describe(err)
		log.Printf("alerts %s: %v", r.Name, err)
		return
	}
	r.Alerts = []store.Alert{}
	for _, a := range list {
		x := store.Alert{Number: a.Number, URL: a.HTMLURL, Package: a.Dependency.Package.Name,
			Severity: a.Vulnerability.Severity, ID: a.Advisory.CVE}
		if x.ID == "" {
			x.ID = a.Advisory.GHSA
		}
		if a.Vulnerability.Fixed != nil {
			x.Fixed = a.Vulnerability.Fixed.Identifier
		}
		r.Alerts = append(r.Alerts, x)
	}
	r.AlertsOff, r.AlertsAt, r.AlertsError = false, s.Now(), ""
}
