package sync

import (
	"testing"
	"time"
)

func TestScheduleRefreshesRequestedFirstAndPollsEveryTwoMinutes(t *testing.T) {
	s := &Syncer{Targets: []Target{{Name: "a"}, {Name: "b"}}}
	at := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	last := map[string]time.Time{}
	pick := func(after time.Duration) string {
		now := at.Add(after)
		target, ok := s.next(last, now)
		if !ok {
			return ""
		}
		last[target.Name] = now
		return target.Name
	}
	got := []string{pick(0), pick(time.Second), pick(2 * time.Second)}
	s.Refresh("b")
	got = append(got, pick(3*time.Second)) // loaded 2 seconds ago: too soon
	got = append(got, pick(7*time.Second)) // dozens of events become one load
	got = append(got, pick(8*time.Second))
	got = append(got, pick(pollEvery-time.Second), pick(pollEvery))
	want := []string{"a", "b", "", "", "b", "", "", "a"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("step %d: got %q, want %q", i, got, want)
		}
	}
}
