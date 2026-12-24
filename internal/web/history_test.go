package web

import (
	"testing"
	"time"

	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
)

func TestHistory(t *testing.T) {
	// 24 December 2026 is a Thursday, so its week starts on the 21st.
	run := func(daysAgo, seconds, attempt int, event, conclusion string) store.Run {
		at := now.AddDate(0, 0, -daysAgo)
		return store.Run{Created: at, Started: at, Run: release.Run{Event: event, Branch: "main", Status: "completed",
			Conclusion: conclusion, Attempt: attempt, Updated: at.Add(time.Duration(seconds) * time.Second)}}
	}
	h := history("app", []store.Run{
		run(0, 60, 1, "push", "success"),
		run(1, 120, 2, "push", "success"),
		run(2, 600, 1, "schedule", "failure"),
		run(3, 30, 1, "push", "timed_out"),
		run(3, 9, 1, "push", "cancelled"),
		run(3, 9, 1, "push", "skipped"),
		run(3, 9, 1, "pull_request", "failure"),
		run(8, 100, 1, "push", "success"), // the week before
		run(200, 100, 1, "push", "failure"),
	}, now)
	if len(h.Weeks) != historyWeeks {
		t.Fatal(len(h.Weeks))
	}
	week := h.Weeks[historyWeeks-1]
	if week.Label != "21 Dec" || week.Runs != 4 || week.Failed != 2 || week.Rate != 50 || week.Reruns != 1 || week.Median != 90*time.Second {
		t.Fatalf("%+v", week)
	}
	if h.Runs != 5 || h.Failed != 2 || h.Rate != 40 || h.Reruns != 1 {
		t.Fatalf("%+v", h)
	}
	if len(h.DurationBars) != 2 || len(h.RateBars) != 1 || h.DurationBars[0].Height > chartHeight {
		t.Fatal(h.DurationBars, h.RateBars)
	}
	if empty := history("none", nil, now); empty.Runs != 0 || empty.DurationBars != nil {
		t.Fatalf("%+v", empty)
	}
	for d, want := range map[time.Duration]string{45 * time.Second: "45s", 90 * time.Second: "1m 30s", 75 * time.Minute: "1h 15m"} {
		if got := duration(d); got != want {
			t.Error(got, want)
		}
	}
}
