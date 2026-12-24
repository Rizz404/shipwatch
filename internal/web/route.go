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
	count := ""
	if behind != "" && behind != "0 commits" {
		count = behind + " behind"
		to.Word = count
	}
	// A state word must not hide how far production is behind.
	with := func(word string) string {
		if count == "" {
			return word
		}
		return word + ", " + count
	}
	switch state {
	case release.UpToDate:
		staging.Word, staging.Class = "passed", "done"
		to.Word, to.Class = "runs main", "done"
		if main.Short != live.Short { // the newest commit did not need a release
			staging.Word, to.Word = "not needed", "up to date"
		}
	case release.Held:
		staging.Word, staging.Class = "passed", "done"
	case release.Releasing:
		staging.Word, staging.Class = "releasing", "moving"
		from.Leg = "moving"
		to.Word, to.Class = with("waiting"), "unknown"
	case release.Failed:
		staging.Word, staging.Class = "release failed", "failed"
		to.Class = "unknown"
		if !server {
			to.Word, to.Class = with("release failed"), "failed"
		}
	case release.RolledBack:
		staging.Word = "unknown"
		to.Word = with("rolled back")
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
	// Mark the first leg the release did not complete.
	if state.NeedsAction() && state != release.Unknown {
		for i := range stops[:len(stops)-1] {
			if stops[i+1].Class != "done" {
				stops[i].Leg = "broken"
				if state == release.Failed {
					stops[i].Leg = "failed"
				}
				break
			}
		}
	}
	return stops
}
