package sync

import (
	"context"
	"log"
	"time"
)

const (
	pollEvery    = 2 * time.Minute
	statusEvery  = 10 * time.Second // a local file, so reading it often is free
	refreshEvery = 5 * time.Second  // one release sends dozens of job events
)

// Refresh asks for one repository to be loaded soon. It never blocks.
func (s *Syncer) Refresh(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.urgent == nil {
		s.urgent = map[string]bool{}
	}
	s.urgent[name] = true
}

// next picks the repository to load now: a requested one first, then the longest overdue.
func (s *Syncer) next(last map[string]time.Time, now time.Time) (Target, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var pick Target
	var picked bool
	var age time.Duration
	for _, t := range s.Targets {
		since := now.Sub(last[t.Name])
		if s.urgent[t.Name] && since >= refreshEvery {
			delete(s.urgent, t.Name)
			return t, true
		}
		if since >= pollEvery && since > age {
			pick, picked, age = t, true, since
		}
	}
	if picked {
		delete(s.urgent, pick.Name)
	}
	return pick, picked
}

// Run polls until the context ends. changed is called after anything was loaded.
func (s *Syncer) Run(ctx context.Context, changed func()) {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	last := map[string]time.Time{}
	var lastStatus, lastPrune time.Time
	for {
		now := s.Now()
		dirty := false
		if now.Sub(lastStatus) >= statusEvery {
			lastStatus, dirty = now, true
			if err := s.Status(); err != nil {
				log.Print(err)
			}
		}
		if now.Sub(lastPrune) >= time.Hour {
			lastPrune = now
			if err := s.Store.Prune(now); err != nil {
				log.Print("prune: ", err)
			}
		}
		if t, ok := s.next(last, now); ok {
			last[t.Name], dirty = now, true
			if err := s.one(ctx, t); err != nil && ctx.Err() == nil {
				log.Print(err)
			}
		}
		if dirty && changed != nil {
			changed()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Syncer) one(ctx context.Context, t Target) error {
	if s.GitHub == nil {
		return s.noToken(t)
	}
	if err := s.tags(ctx); err != nil {
		log.Print(err)
	}
	return s.Repo(ctx, t)
}
