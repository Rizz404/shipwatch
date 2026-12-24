package web

import (
	"strings"
	"testing"

	"github.com/Rizz404/shipwatch/internal/release"
)

func TestRoute(t *testing.T) {
	main, live := Commit{Short: "bbb"}, Commit{Short: "aaa"}
	draw := func(state release.State, server bool, behind string) string {
		var out []string
		for _, s := range route(state, server, main, live, behind) {
			out = append(out, s.Name+":"+s.Word+":"+s.Class+":"+s.Leg)
		}
		return strings.Join(out, " ")
	}
	for name, c := range map[string]struct{ got, want string }{
		"up to date": {draw(release.UpToDate, true, "0 commits"), "main:newest commit:done:done staging:passed:done:done production:runs main:done:"},
		"held":       {draw(release.Held, true, "2 commits"), "main:newest commit:done:done staging:passed:done: production:2 commits behind:stopped:"},
		"releasing":  {draw(release.Releasing, true, ""), "main:newest commit:done:moving staging:releasing:moving: production:waiting:unknown:"},
		"failed":     {draw(release.Failed, true, ""), "main:newest commit:done: staging:release failed:failed: production:not updated:unknown:"},
		"unknown":    {draw(release.Unknown, true, ""), "main:newest commit:done: staging:unknown:unknown: production:unknown:unknown:"},
		"vercel":     {draw(release.Behind, false, "1 commit"), "main:newest commit:done: production:1 commit behind:stopped:"},
	} {
		if c.got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, c.got, c.want)
		}
	}
}
