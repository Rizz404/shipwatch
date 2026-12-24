package web

import (
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/Rizz404/shipwatch/internal/store"
)

const (
	historyWeeks = 13 // the 90 days that are kept
	barStep      = 20
	chartHeight  = 56
)

type Week struct {
	Label                string
	Runs, Failed, Reruns int
	Median               time.Duration
	Rate                 int // percent
}

func (w Week) Duration() string { return duration(w.Median) }

type Bar struct{ X, Y, Height int }

type RepoHistory struct {
	Name                         string
	Weeks                        []Week
	Runs, Failed, Reruns, Rate   int
	MaxMedian                    string
	MaxRate                      int
	DurationBars, RateBars       []Bar
	DurationSummary, RateSummary string
	From, To                     string // first and last week
}

func duration(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm %02ds", int(d/time.Minute), int(d%time.Minute/time.Second))
	}
	return fmt.Sprintf("%dh %02dm", int(d/time.Hour), int(d%time.Hour/time.Minute))
}

func weekStart(t time.Time) time.Time {
	t = t.UTC().Truncate(24 * time.Hour)
	return t.AddDate(0, 0, -(int(t.Weekday())+6)%7) // Monday
}

func median(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	slices.Sort(d)
	mid := len(d) / 2
	if len(d)%2 == 0 {
		return (d[mid-1] + d[mid]) / 2
	}
	return d[mid]
}

func percent(part, all int) int {
	if all == 0 {
		return 0
	}
	return (part*100 + all/2) / all
}

func bars(values []int64) []Bar {
	top := slices.Max(values)
	var out []Bar
	for i, v := range values {
		if v <= 0 {
			continue
		}
		h := max(2, int(v*chartHeight/top))
		out = append(out, Bar{X: i * barStep, Y: chartHeight - h, Height: h})
	}
	return out
}

// history counts completed main runs per week. Cancelled and skipped runs, and runs that
// delivered nothing on purpose, are left out.
func history(name string, runs []store.Run, now time.Time) RepoHistory {
	h := RepoHistory{Name: name}
	first := weekStart(now).AddDate(0, 0, -7*(historyWeeks-1))
	durations := make([][]time.Duration, historyWeeks)
	h.Weeks = make([]Week, historyWeeks)
	for i := range h.Weeks {
		h.Weeks[i].Label = first.AddDate(0, 0, 7*i).Format("2 Jan")
	}
	for _, r := range runs {
		if !r.OnMain() || !r.Done() || r.Conclusion == "cancelled" || r.Conclusion == "skipped" || r.NoDelivery || r.Created.Before(first) {
			continue
		}
		i := int(weekStart(r.Created).Sub(first) / (7 * 24 * time.Hour))
		if i >= historyWeeks {
			continue
		}
		w := &h.Weeks[i]
		w.Runs++
		h.Runs++
		if r.Failed() {
			w.Failed++
			h.Failed++
		}
		if r.Conclusion == "success" && r.Attempt > 1 {
			w.Reruns++
			h.Reruns++
		}
		if d := r.Updated.Sub(r.Started); d > 0 && !r.Started.IsZero() {
			durations[i] = append(durations[i], d)
		}
	}
	medians, rates := make([]int64, historyWeeks), make([]int64, historyWeeks)
	var maxMedian time.Duration
	for i := range h.Weeks {
		w := &h.Weeks[i]
		w.Median, w.Rate = median(durations[i]), percent(w.Failed, w.Runs)
		medians[i], rates[i] = int64(w.Median/time.Second), int64(w.Rate)
		maxMedian = max(maxMedian, w.Median)
		h.MaxRate = max(h.MaxRate, w.Rate)
	}
	h.Rate, h.MaxMedian = percent(h.Failed, h.Runs), duration(maxMedian)
	h.From, h.To = h.Weeks[0].Label, h.Weeks[historyWeeks-1].Label
	h.DurationBars, h.RateBars = bars(medians), bars(rates)
	h.DurationSummary = fmt.Sprintf("Weekly median duration of %s over %d weeks, highest %s", name, historyWeeks, h.MaxMedian)
	h.RateSummary = fmt.Sprintf("Weekly failure rate of %s over %d weeks, highest %d percent", name, historyWeeks, h.MaxRate)
	return h
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	viewer, _ := s.viewer(r)
	repos, err := s.Store.Repos(viewer)
	if err != nil {
		s.fail(w, err)
		return
	}
	now := s.Now()
	var out []RepoHistory
	for _, repo := range repos {
		runs, err := s.Store.Runs(viewer, repo.Name, now.AddDate(0, 0, -90))
		if err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, history(repo.Name, runs, now))
	}
	// Repositories with data first; empty ones say so at the end.
	slices.SortStableFunc(out, func(a, b RepoHistory) int { return min(b.Runs, 1) - min(a.Runs, 1) })
	// No automatic refresh: it would close an opened table, and weeks change slowly.
	s.render(w, r, http.StatusOK, "history", page{Title: "History", Nav: "history", Data: out})
}
