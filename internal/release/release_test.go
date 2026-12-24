package release

import (
	"testing"
	"time"
)

var now = time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

func version(sha string) Version { return Version{sha, now.Add(-time.Minute)} }

func run(path, event, sha, status, conclusion string, minutesAgo int) Run {
	return Run{Path: path, Event: event, Branch: "main", SHA: sha, Status: status, Conclusion: conclusion,
		Updated: now.Add(-time.Duration(minutesAgo) * time.Minute)}
}

func release(sha, status, conclusion string, ago int) Run {
	return run(ReleaseWorkflow, "push", sha, status, conclusion, ago)
}

func skipped(sha string, ago int) Run {
	r := release(sha, "completed", "success", ago)
	r.NoDelivery = true
	return r
}

func TestDecide(t *testing.T) {
	const main, old = "bbbb", "aaaa"
	server := Facts{Kind: Server, Main: version(main), Production: version(old), Staging: version(old)}
	with := func(change func(*Facts)) Facts {
		f := server
		change(&f)
		return f
	}
	rollback := run(RollbackWorkflow, "workflow_dispatch", main, "completed", "success", 1)

	for _, c := range []struct {
		name string
		f    Facts
		want State
	}{
		{"no production version", with(func(f *Facts) { f.Production = Version{} }), Unknown},
		{"no main commit", with(func(f *Facts) { f.Main = Version{} }), Unknown},
		{"status file out of date", with(func(f *Facts) { f.Production.Seen = now.Add(-6 * time.Minute) }), Unknown},
		{"github out of date", with(func(f *Facts) { f.Main.Seen = now.Add(-11 * time.Minute) }), Unknown},
		{"out of date beats equal commits", with(func(f *Facts) { f.Production = Version{main, now.Add(-time.Hour)} }), Unknown},
		{"same commit", with(func(f *Facts) { f.Production = version(main) }), UpToDate},
		{"same commit while a run is active", with(func(f *Facts) {
			f.Production = version(main)
			f.Runs = []Run{release(main, "in_progress", "", 1)}
		}), UpToDate},
		{"release running", with(func(f *Facts) { f.Runs = []Run{release(main, "in_progress", "", 1)} }), Releasing},
		{"promotion queued after a failure", with(func(f *Facts) {
			f.Runs = []Run{release(main, "completed", "failure", 9), run(PromoteWorkflow, "workflow_dispatch", main, "queued", "", 1)}
		}), Releasing},
		{"rolled back", with(func(f *Facts) { f.Runs = []Run{release(main, "completed", "success", 9), rollback} }), RolledBack},
		{"rollback beats held", with(func(f *Facts) { f.Staging = version(main); f.Runs = []Run{rollback} }), RolledBack},
		{"release after rollback", with(func(f *Facts) {
			f.Runs = []Run{release(main, "completed", "success", 0), run(RollbackWorkflow, "workflow_dispatch", main, "completed", "success", 5)}
		}), Behind},
		{"commit without a release", with(func(f *Facts) { f.Runs = []Run{skipped(main, 1)} }), UpToDate},
		{"commit without a release does not undo a rollback", with(func(f *Facts) {
			f.Runs = []Run{release(old, "completed", "success", 9), run(RollbackWorkflow, "workflow_dispatch", old, "completed", "success", 5), skipped(main, 1)}
		}), RolledBack},
		{"skipped run of an older commit says nothing about main", with(func(f *Facts) { f.Runs = []Run{skipped(old, 1)} }), Behind},
		{"held", with(func(f *Facts) { f.Staging = version(main); f.Runs = []Run{release(main, "completed", "failure", 1)} }), Held},
		{"old staging data is not held", with(func(f *Facts) { f.Staging = Version{main, now.Add(-time.Hour)} }), Behind},
		{"failed", with(func(f *Facts) { f.Runs = []Run{release(main, "completed", "failure", 1)} }), Failed},
		{"cancelled release did not succeed", with(func(f *Facts) { f.Runs = []Run{release(main, "completed", "cancelled", 1)} }), Failed},
		{"pull request runs are ignored", with(func(f *Facts) {
			f.Runs = []Run{run(ReleaseWorkflow, "pull_request", main, "in_progress", "", 1)}
		}), Behind},
		{"behind", server, Behind},
		{"vercel is never held or rolled back", with(func(f *Facts) {
			f.Kind, f.Staging, f.Runs = Vercel, version(main), []Run{rollback}
		}), Behind},
		{"vercel uses the github limit", with(func(f *Facts) {
			f.Kind, f.Production = Vercel, Version{main, now.Add(-8 * time.Minute)}
		}), UpToDate},
		{"platform has no state", with(func(f *Facts) { f.Kind = Platform }), ""},
	} {
		if got := Decide(c.f, now); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// lrc-translate #66 on 23 December 2026: CI run 51403040570 failed at the production job
// after staging had passed, and production kept the previous commit.
func TestReplayLRCTranslate66(t *testing.T) {
	const merged = "c628bcc2fefeea3438f2ae420f4eddcd4256f0b0"
	const before = "596ddc278fa1687fcb1f311c76f84b016a2163ca"
	at := time.Date(2026, 12, 23, 18, 20, 0, 0, time.UTC)
	seen := func(sha string) Version { return Version{sha, at} }
	f := Facts{Kind: Server, Main: seen(merged), Staging: seen(merged), Production: seen(before), Runs: []Run{{
		Path: ReleaseWorkflow, Event: "push", Branch: "main", SHA: merged, Status: "completed", Conclusion: "failure",
		Number: 167, Attempt: 1, Updated: time.Date(2026, 12, 23, 18, 14, 37, 0, time.UTC),
	}}}
	if got := Decide(f, at); got != Held {
		t.Fatalf("got %q, want Held", got)
	}
}

func TestMainCI(t *testing.T) {
	job := func(id int64, number int, event, conclusion string) Run {
		return Run{WorkflowID: id, Number: number, Event: event, Branch: "main", SHA: "s", Status: "completed", Conclusion: conclusion}
	}
	for name, c := range map[string]struct {
		runs []Run
		want string
	}{
		"none":                         {nil, NoRuns},
		"passing":                      {[]Run{job(1, 1, "push", "success"), job(2, 1, "push", "skipped")}, Passing},
		"one failed":                   {[]Run{job(1, 1, "push", "success"), job(2, 1, "schedule", "failure")}, Failing},
		"newer run replaces a failure": {[]Run{job(1, 1, "push", "failure"), job(1, 2, "push", "success")}, Passing},
		"manual runs are not CI":       {[]Run{job(1, 1, "workflow_dispatch", "failure")}, NoRuns},
		"running":                      {[]Run{{Event: "push", Branch: "main", SHA: "s", Status: "in_progress"}}, Running},
	} {
		if got := MainCI(c.runs, "s"); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestPullStatus(t *testing.T) {
	for want, in := range map[string]struct {
		draft         bool
		state, checks string
	}{
		"draft":    {true, "dirty", Failing},
		"conflict": {false, "dirty", Failing},
		"failing":  {false, "behind", Failing},
		"running":  {false, "blocked", Running},
		"behind":   {false, "behind", Passing},
		"ready":    {false, "clean", Passing},
		"blocked":  {false, "blocked", Passing},
		"unknown":  {false, "unknown", NoRuns},
	} {
		if got := PullStatus(in.draft, in.state, in.checks); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
