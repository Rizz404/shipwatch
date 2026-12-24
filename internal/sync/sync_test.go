package sync

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Rizz404/shipwatch/internal/github"
	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
)

var now = time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

const (
	mainSHA = "1111111111111111111111111111111111111111"
	liveSHA = "2222222222222222222222222222222222222222"
)

// fake answers like GitHub for one invented application and one invented site.
func fake(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		repo, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/repos/"+Account+"/"), "/")
		body := ""
		switch {
		case rest == "":
			body = fmt.Sprintf(`{"private":%t,"visibility":"%s"}`, repo == "secret-tool", map[bool]string{true: "private", false: "public"}[repo == "secret-tool"])
		case rest == "git/ref/heads/main":
			body = `{"object":{"sha":"` + mainSHA + `"}}`
		case rest == "actions/runs":
			body = `{"workflow_runs":[{"id":` + map[string]string{"web-shop": "7", "site": "8", "secret-tool": "9"}[repo] + `,"name":"CI","path":".github/workflows/ci.yaml","event":"push","head_branch":"main","head_sha":"` + mainSHA + `",
				"status":"completed","conclusion":"failure","run_number":3,"run_attempt":1,"workflow_id":1,"created_at":"2026-12-23T23:00:00Z","updated_at":"2026-12-23T23:05:00Z"}]}`
		case strings.HasPrefix(rest, "actions/runs/") && strings.HasSuffix(rest, "/jobs"):
			body = `{"jobs":[{"name":"Build","conclusion":"success"},{"name":"Scan","status":"completed","conclusion":"failure",
				"steps":[{"name":"Checkout","conclusion":"success"},{"name":"Enforce vulnerability policy","conclusion":"failure"}]}]}`
		case rest == "pulls":
			body = `[{"number":5,"title":"Bump a thing","draft":false,"updated_at":"2026-12-23T00:00:00Z","user":{"login":"dependabot[bot]"},"head":{"sha":"3333"}}]`
		case rest == "pulls/5":
			body = `{"mergeable_state":"clean"}`
		case rest == "commits/3333/status":
			body = `{"state":"success","total_count":1}`
		case rest == "dependabot/alerts" && repo == "secret-tool":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Dependabot alerts are disabled for this repository."}`)
			return
		case rest == "dependabot/alerts":
			body = `[{"number":1,"dependency":{"package":{"name":"leftpad"}},"security_advisory":{"ghsa_id":"GHSA-x","cve_id":"CVE-2026-1"},
				"security_vulnerability":{"severity":"high","first_patched_version":{"identifier":"2.0.0"}}}]`
		case rest == "compare/"+liveSHA+"..."+mainSHA:
			body = `{"ahead_by":4}`
		case rest == "contents/.github/workflows":
			body = `[{"name":"ci.yaml","type":"file"}]`
		case rest == "contents/.github/workflows/ci.yaml":
			text := "    uses: Rizz404/platform-workflows/.github/workflows/ci-go.yaml@aaaa # v1\n    uses: Rizz404/platform-workflows/.github/workflows/deploy.yaml@bbbb\n    uses: actions/checkout@cccc\n"
			body = `{"content":"` + base64.StdEncoding.EncodeToString([]byte(text)) + `"}`
		case rest == "deployments":
			body = `[{"id":9,"sha":"` + liveSHA + `","creator":{"login":"someone"}},{"id":8,"sha":"` + mainSHA + `","creator":{"login":"vercel[bot]"}}]`
		case rest == "deployments/8/statuses":
			body = `[{"state":"success"}]`
		case rest == "tags":
			body = `[{"name":"v1.0.0","commit":{"sha":"aaaa"}}]`
		default:
			t.Error("unexpected request", r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, body)
	}
}

func syncer(t *testing.T, h http.HandlerFunc) *Syncer {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	gh := github.New("x", st)
	gh.Base = srv.URL
	gh.Now = func() time.Time { return now }
	return &Syncer{Store: st, GitHub: gh, Now: func() time.Time { return now },
		Targets: []Target{{"web-shop", release.Server, true}, {"site", release.Vercel, true}, {"secret-tool", release.Platform, false}}}
}

func writeStatus(t *testing.T, text string) string {
	p := filepath.Join(t.TempDir(), "status.json")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func status(generated time.Time) string {
	entry := func(env, sha string) string {
		return `{"repository":"Rizz404/web-shop","environment":"` + env + `","source_sha":"` + sha + `","sequence":2,"pending":false,"running":true,"started_at":"2026-12-23T23:00:00Z"}`
	}
	return `{"schema_version":1,"generated_at":"` + generated.Format(time.RFC3339) + `","targets":[` + entry("production", liveSHA) + `,` + entry("staging", mainSHA) + `]}`
}

func TestSyncAll(t *testing.T) {
	s := syncer(t, fake(t))
	s.StatusFile = writeStatus(t, status(now.Add(-time.Minute)))
	if err := s.All(context.Background()); err != nil {
		t.Fatal(err)
	}
	shop, _, _ := s.Store.Repo(store.Visitor, "web-shop")
	if !shop.Public || shop.Main.SHA != mainSHA || shop.Production.SHA != liveSHA || shop.Staging.SHA != mainSHA || shop.BehindBy != 4 {
		t.Fatalf("%+v", shop)
	}
	if strings.Join(shop.Pins, ",") != "aaaa,bbbb" {
		t.Fatal(shop.Pins)
	}
	if len(shop.Pulls) != 1 || shop.Pulls[0].Status != "ready" || shop.Pulls[0].Author != dependabot {
		t.Fatal(shop.Pulls)
	}
	if len(shop.Alerts) != 1 || shop.Alerts[0].ID != "CVE-2026-1" || shop.Alerts[0].Fixed != "2.0.0" {
		t.Fatal(shop.Alerts)
	}
	runs, _ := s.Store.Runs(store.Visitor, "web-shop", now.AddDate(0, 0, -90))
	if len(runs) != 1 || runs[0].Job != "Scan" || runs[0].Step != "Enforce vulnerability policy" {
		t.Fatal(runs)
	}
	got := shop.State(runs, now)
	if got != release.Held {
		t.Fatal(got)
	}
	site, _, _ := s.Store.Repo(store.Visitor, "site")
	if site.Vercel.SHA != mainSHA {
		t.Fatal("only vercel[bot] deployments count", site.Vercel)
	}

	// The private repository is invisible to visitors in every read.
	if _, ok, _ := s.Store.Repo(store.Visitor, "secret-tool"); ok {
		t.Fatal("private repository shown")
	}
	if repos, _ := s.Store.Repos(store.Visitor); len(repos) != 2 {
		t.Fatal(repos)
	}
	if runs, _ := s.Store.Runs(store.Visitor, "", now.AddDate(0, 0, -90)); len(runs) != 2 {
		t.Fatal("visitor sees private runs", len(runs))
	}
	secret, ok, _ := s.Store.Repo(store.Owner, "secret-tool")
	if !ok || !secret.AlertsOff || secret.AlertsError != "" {
		t.Fatalf("alerts turned off must not look like zero: %+v", secret)
	}
}

func TestFailureKeepsOldDataAndItsAge(t *testing.T) {
	broken := false
	answer := fake(t)
	s := syncer(t, func(w http.ResponseWriter, r *http.Request) {
		if broken {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		answer(w, r)
	})
	s.Targets = s.Targets[:1]
	s.StatusFile = writeStatus(t, status(now))
	if err := s.All(context.Background()); err != nil {
		t.Fatal(err)
	}
	broken = true
	s.Now = func() time.Time { return now.Add(20 * time.Minute) }
	if err := s.All(context.Background()); err == nil {
		t.Fatal("failure not reported")
	}
	r, _, _ := s.Store.Repo(store.Owner, "web-shop")
	if r.Main.SHA != mainSHA || !r.Main.Seen.Equal(now) || r.GitHubError == "" || !r.Public {
		t.Fatalf("%+v", r)
	}
}

func TestStatusFile(t *testing.T) {
	for name, c := range map[string]struct{ path, want string }{
		"missing": {filepath.Join(t.TempDir(), "none.json"), "missing"},
		"invalid": {writeStatus(t, "{"), "not valid"},
		"schema":  {writeStatus(t, `{"schema_version":2}`), "unknown schema_version 2"},
		"no time": {writeStatus(t, `{"schema_version":1}`), "generated_at"},
		"old":     {writeStatus(t, status(now.Add(-time.Hour))), ""},
	} {
		s := syncer(t, fake(t))
		s.StatusFile = c.path
		err := s.Status()
		r, _, _ := s.Store.Repo(store.Owner, "web-shop")
		if c.want == "" {
			// Old data is kept with its age; the release rules turn it into Unknown.
			if err != nil || !r.Production.Seen.Equal(now.Add(-time.Hour)) {
				t.Errorf("%s: %v %+v", name, err, r.Production)
			}
			continue
		}
		if err == nil || !strings.Contains(r.StatusError, c.want) || strings.Contains(r.StatusError, c.path) {
			t.Errorf("%s: %v %q", name, err, r.StatusError)
		}
	}
}

func TestPruneKeeps90Days(t *testing.T) {
	s := syncer(t, fake(t))
	_ = s.Store.Update("web-shop", func(r *store.Repo) { r.Public = true })
	old := store.Run{ID: 1, Created: now.AddDate(0, 0, -91)}
	kept := store.Run{ID: 2, Created: now.AddDate(0, 0, -89)}
	if err := s.Store.SaveRuns("web-shop", []store.Run{old, kept}); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.Prune(now); err != nil {
		t.Fatal(err)
	}
	runs, _ := s.Store.Runs(store.Owner, "web-shop", time.Time{})
	if len(runs) != 1 || runs[0].ID != 2 {
		t.Fatal(runs)
	}
}

func TestCommitWithoutRelease(t *testing.T) {
	attempt, jobs := 1, `{"jobs":[{"name":"Backend / Go CI","conclusion":"skipped"},{"name":"Delivery","status":"completed","conclusion":"skipped"}]}`
	base := fake(t)
	s := syncer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/web-shop/actions/runs"):
			fmt.Fprintf(w, `{"workflow_runs":[{"id":7,"path":".github/workflows/ci.yaml","event":"push","head_branch":"main","head_sha":"%s",
				"status":"completed","conclusion":"success","run_number":3,"run_attempt":%d,"workflow_id":1,"created_at":"2026-12-23T23:00:00Z","updated_at":"2026-12-23T23:05:00Z"}]}`, mainSHA, attempt)
		case strings.HasSuffix(r.URL.Path, "/web-shop/actions/runs/7/jobs"):
			fmt.Fprint(w, jobs)
		default:
			base(w, r)
		}
	})
	s.StatusFile = writeStatus(t, strings.ReplaceAll(status(now.Add(-time.Minute)), mainSHA, liveSHA))
	state := func() (release.State, store.Run) {
		if err := s.All(context.Background()); err != nil {
			t.Fatal(err)
		}
		shop, _, _ := s.Store.Repo(store.Owner, "web-shop")
		runs, _ := s.Store.Runs(store.Owner, "web-shop", now.AddDate(0, 0, -90))
		return shop.State(runs, now), runs[0]
	}
	if got, run := state(); got != release.UpToDate || !run.NoDelivery {
		t.Fatal(got, run)
	}
	// "Re-run all jobs" delivers the same commit, so the flag must not survive.
	attempt, jobs = 2, `{"jobs":[{"name":"Delivery / production / Deploy or recover","conclusion":"success"}]}`
	if got, run := state(); got != release.Behind || run.NoDelivery {
		t.Fatal(got, run)
	}
}
