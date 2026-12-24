package web

import "github.com/Rizz404/shipwatch/internal/release"

// Stop is one station on the way from main to production.
type Stop struct {
	ID, Name, Word, Class, Leg string // Leg styles the line to the next stop
	Commit                     Commit
}

// route draws the path of the newest main commit. It is derived from the public release
// state alone, so a visitor learns nothing about staging that the state does not say.
func route(state release.State, server bool, main, live Commit, behind string) []Stop {
	stop := func(name, word, class string, c Commit) Stop {
		return Stop{ID: name, Name: name, Word: word, Class: class, Commit: c}
	}
	from := stop("main", "newest commit", "done", main)
	staging := stop("staging", "not reached", "unknown", Commit{})
	to := stop("production", "not updated", "stopped", live)
	if behind != "" && behind != "0 commits" {
		to.Word = behind + " behind"
	}
	switch state {
	case release.UpToDate:
		staging.Word, staging.Class = "passed", "done"
		to.Word, to.Class = "runs main", "done"
	case release.Held:
		staging.Word, staging.Class = "passed", "done"
	case release.Releasing:
		staging.Word, staging.Class = "releasing", "moving"
		from.Leg = "moving"
		to.Word, to.Class = "waiting", "unknown"
	case release.Failed:
		staging.Word, staging.Class = "release failed", "failed"
		to.Class = "unknown"
	case release.RolledBack:
		staging.Word = "unknown"
		to.Word = "rolled back"
	case release.Unknown:
		if main.Short == "" {
			from.Word, from.Class = "unknown", "unknown"
		}
		staging.Word = "unknown"
		to.Word, to.Class = "unknown", "unknown"
	}
	stops := []Stop{from, staging, to}
	if !server {
		stops = []Stop{from, to}
	}
	for i := range stops[:len(stops)-1] {
		if stops[i+1].Class == "done" {
			stops[i].Leg = "done"
		}
	}
	return stops
}
