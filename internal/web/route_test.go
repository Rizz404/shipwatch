package web

import (
	"strings"
	"testing"

	"github.com/Rizz404/shipwatch/internal/release"
)

func TestRoute(t *testing.T) {
	main := Commit{Short: "bbb"}
	draw := func(state release.State, server bool, behind string, live ...Commit) string {
		var out []string
		if len(live) == 0 {
			live = []Commit{{Short: "aaa"}}
		}
		for _, s := range route(state, server, main, live[0], behind) {
			out = append(out, s.Name+":"+s.Word+":"+s.Class+":"+s.Leg)
		}
		return strings.Join(out, " ")
	}
	for name, c := range map[string]struct{ got, want string }{
		"up to date":         {draw(release.UpToDate, true, "0 commits", main), "main:newest commit:done:done staging:passed:done:done production:runs main:done:"},
		"no release needed":  {draw(release.UpToDate, true, "1 commit"), "main:newest commit:done:done staging:not needed:done:done production:up to date:done:"},
		"held":               {draw(release.Held, true, "2 commits"), "main:newest commit:done:done staging:passed:done:broken production:2 commits behind:stopped:"},
		"releasing":          {draw(release.Releasing, true, ""), "main:newest commit:done:moving staging:releasing:moving: production:waiting:unknown:"},
		"failed":             {draw(release.Failed, true, ""), "main:newest commit:done:failed staging:release failed:failed: production:not updated:unknown:"},
		"unknown":            {draw(release.Unknown, true, ""), "main:newest commit:done: staging:unknown:unknown: production:unknown:unknown:"},
		"vercel":             {draw(release.Behind, false, "1 commit"), "main:newest commit:done:broken production:1 commit behind:stopped:"},
		"vercel failed":      {draw(release.Failed, false, "1 commit"), "main:newest commit:done:failed production:release failed, 1 commit behind:failed:"},
		"vercel rolled back": {draw(release.RolledBack, true, "2 commits"), "main:newest commit:done:broken staging:unknown:unknown: production:rolled back, 2 commits behind:stopped:"},
		"releasing behind":   {draw(release.Releasing, false, "3 commits"), "main:newest commit:done:moving production:waiting, 3 commits behind:unknown:"},
	} {
		if c.got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, c.got, c.want)
		}
	}
}
