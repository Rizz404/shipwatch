// Package release holds the rules that turn stored facts into states. No input or output.
package release

import (
	"slices"
	"time"
)

type Kind string

const (
	Server   Kind = "server"   // application on the server
	Vercel   Kind = "vercel"   // application on Vercel
	Platform Kind = "platform" // no production version
)

type State string

const (
	Unknown    State = "Unknown"
	UpToDate   State = "Up to date"
	Releasing  State = "Releasing"
	RolledBack State = "Rolled back"
	Held       State = "Held"
	Failed     State = "Failed"
	Behind     State = "Behind"
)

func (s State) NeedsAction() bool { return s != "" && s != UpToDate && s != Releasing }

// How old data may be before it is out of date.
const (
	GitHubLimit = 10 * time.Minute
	ServerLimit = 5 * time.Minute
	AlertLimit  = time.Hour
)

const (
	ReleaseWorkflow  = ".github/workflows/ci.yaml"
	PromoteWorkflow  = ".github/workflows/deploy-production.yaml"
	RollbackWorkflow = ".github/workflows/rollback-production.yaml"
)

type Run struct {
	WorkflowID                                   int64
	Path, Event, Branch, SHA, Status, Conclusion string
	Number, Attempt                              int
	Updated                                      time.Time
	NoDelivery                                   bool // succeeded without delivering: the commit does not affect the application
}

func (r Run) Done() bool { return r.Status == "completed" }

func (r Run) Failed() bool {
	return r.Done() && (r.Conclusion == "failure" || r.Conclusion == "timed_out" || r.Conclusion == "startup_failure")
}

// OnMain reports whether the run tests or ships main itself, not a pull request.
func (r Run) OnMain() bool {
	return r.Branch == "main" && (r.Event == "push" || r.Event == "schedule" || r.Event == "workflow_dispatch")
}

type Version struct {
	SHA  string
	Seen time.Time // last time the source confirmed it
}

type Facts struct {
	Kind                      Kind
	Main, Production, Staging Version
	Runs                      []Run
}

// Decide returns the release state. Rules are checked from top to bottom (see docs/prd.md).
func Decide(f Facts, now time.Time) State {
	if f.Kind == Platform {
		return ""
	}
	limit := ServerLimit
	if f.Kind == Vercel {
		limit = GitHubLimit
	}
	fresh := func(v Version, limit time.Duration) bool { return v.SHA != "" && now.Sub(v.Seen) <= limit }
	if !fresh(f.Main, GitHubLimit) || !fresh(f.Production, limit) {
		return Unknown
	}
	if f.Production.SHA == f.Main.SHA {
		return UpToDate
	}

	var latest, change *Run // newest release run for main, newest successful production change
	for i := range f.Runs {
		r := &f.Runs[i]
		if !r.OnMain() {
			continue
		}
		releases := r.Path == ReleaseWorkflow && r.Event == "push" || r.Path == PromoteWorkflow
		if releases && r.SHA == f.Main.SHA {
			if !r.Done() {
				return Releasing
			}
			if latest == nil || r.Updated.After(latest.Updated) {
				latest = r
			}
		}
		if (releases && !r.NoDelivery || r.Path == RollbackWorkflow) && r.Done() && r.Conclusion == "success" &&
			(change == nil || r.Updated.After(change.Updated)) {
			change = r
		}
	}
	if f.Kind == Server {
		if change != nil && change.Path == RollbackWorkflow {
			return RolledBack
		}
		if fresh(f.Staging, ServerLimit) && f.Staging.SHA == f.Main.SHA {
			return Held
		}
	}
	// Production still runs the newest commit that affects the application.
	if latest != nil && latest.NoDelivery {
		return UpToDate
	}
	if latest != nil && latest.Conclusion != "success" {
		return Failed
	}
	return Behind
}

// newest keeps the newest run of each workflow.
func newest(runs []Run, keep func(Run) bool) []Run {
	byID := map[int64]Run{}
	for _, r := range runs {
		if !keep(r) {
			continue
		}
		old, ok := byID[r.WorkflowID]
		if !ok || r.Number > old.Number || r.Number == old.Number && r.Attempt > old.Attempt {
			byID[r.WorkflowID] = r
		}
	}
	out := make([]Run, 0, len(byID))
	for _, r := range byID {
		out = append(out, r)
	}
	return out
}

// Results of a set of runs.
const (
	Failing = "failing"
	Running = "running"
	Passing = "passing"
	NoRuns  = ""
)

func result(runs []Run) string {
	switch {
	case slices.ContainsFunc(runs, func(r Run) bool {
		return r.Failed() || r.Conclusion == "cancelled" || r.Conclusion == "action_required"
	}):
		return Failing
	case slices.ContainsFunc(runs, func(r Run) bool { return !r.Done() }):
		return Running
	case len(runs) > 0:
		return Passing
	}
	return NoRuns
}

// MainCI is the result of the runs for the current main commit.
func MainCI(runs []Run, main string) string {
	return result(newest(runs, func(r Run) bool { return r.OnMain() && r.SHA == main && r.Event != "workflow_dispatch" }))
}

// Checks is the result of the runs for a pull request head commit.
func Checks(runs []Run, head string) string {
	return result(newest(runs, func(r Run) bool { return r.SHA == head && r.Event != "dynamic" }))
}

// PullStatus picks the single status of an open pull request.
func PullStatus(draft bool, mergeState, checks string) string {
	switch {
	case draft:
		return "draft"
	case mergeState == "dirty":
		return "conflict"
	case checks == Failing:
		return "failing"
	case checks == Running:
		return "running"
	case mergeState == "behind":
		return "behind"
	case mergeState == "clean" || mergeState == "unstable" || mergeState == "has_hooks":
		return "ready"
	case mergeState == "blocked":
		return "blocked"
	}
	return "unknown"
}
