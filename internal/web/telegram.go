package web

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Rizz404/shipwatch/internal/notify"
	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
)

// Telegram refuses messages over 4096 characters, so long lists are cut and linked.
const replyRows = 10

// Answer replies to a bot command. The caller has already checked that the owner asked,
// and it uses the same views as the pages, so the two cannot disagree.
func (s *Server) Answer(command string) (notify.Message, error) {
	repos, views, err := s.views(store.Owner)
	if err != nil {
		return notify.Message{}, err
	}
	switch command {
	case "status":
		return s.statusReply(repos, views), nil
	case "prs":
		return s.pullsReply(views), nil
	case "alerts":
		return s.alertsReply(repos), nil
	}
	text := "<b>Shipwatch</b>\nReleases are announced here. You can also ask:\n"
	for _, c := range notify.Commands {
		text += "\n/" + c.Name + " · " + c.Help
	}
	return notify.Message{Text: text, Buttons: []notify.Button{{Text: "Open Shipwatch", URL: s.URL + "/"}}}, nil
}

func link(url, text string) string {
	return `<a href="` + notify.Escape(url) + `">` + notify.Escape(text) + "</a>"
}

// square repeats the colour of the state plates. Green only ever means healthy.
func square(state string) string {
	switch state {
	case string(release.UpToDate), "CI passing", "ready":
		return "🟩"
	case string(release.Held), string(release.Behind), string(release.RolledBack), "conflict", "blocked", "behind", "medium":
		return "🟨"
	case string(release.Failed), "CI failing", "failing", "critical", "high":
		return "🟥"
	case string(release.Releasing), "CI running", "running":
		return "🟦"
	}
	return "⬜"
}

func repoLine(base string, v RepoView) string {
	state := v.State
	if !v.App {
		state = "No CI run"
		if v.CI != "" {
			state = "CI " + v.CI
		}
	}
	color := square(state)
	if v.App && v.CI == release.Failing {
		state, color = state+" · CI failing", "🟥"
	}
	if color == "🟩" && (v.Stale || len(v.Errors) > 0) {
		state, color = state+" · out of date", "⬜"
	}
	return color + " <b>" + link(base+"/repos/"+v.Name, v.Name) + "</b> · " + state
}

func (s *Server) statusReply(repos []store.Repo, views []RepoView) notify.Message {
	var apps, current int
	var attention, quiet []string
	for _, v := range views {
		if v.App {
			apps++
			if release.State(v.State) == release.UpToDate {
				current++
			}
		}
		line := repoLine(s.URL, v)
		if !v.Attention {
			quiet = append(quiet, line)
			continue
		}
		for _, detail := range append([]string{v.Reason}, v.Errors...) {
			if detail != "" {
				line += "\n" + notify.Escape(detail)
			}
		}
		attention = append(attention, line)
	}

	text := fmt.Sprintf("<b>%d of %d applications run main in production</b>", current, apps)
	switch {
	case len(views) == 0:
		text = "<b>No data has been loaded yet</b>"
	case len(attention) == 0:
		text += "\n\nNothing needs attention."
	default:
		text += "\n\n<b>Needs attention</b>\n" + strings.Join(attention, "\n\n")
	}
	if len(quiet) > 0 {
		text += "\n\n<b>No action needed</b>\n<blockquote expandable>" + strings.Join(quiet, "\n") + "</blockquote>"
	}
	var ages []string
	for _, src := range sources(repos, s.Now()) {
		age := src.Name + " " + src.Age
		if src.Stale {
			age += " (out of date)"
		}
		ages = append(ages, age)
	}
	if len(ages) > 0 {
		text += "\n\n<i>" + strings.Join(ages, " · ") + "</i>"
	}
	return notify.Message{Text: text, Buttons: []notify.Button{{Text: "Open Shipwatch", URL: s.URL + "/"}}}
}

func (s *Server) pullsReply(views []RepoView) notify.Message {
	var pulls []PullView
	var stale []string
	for _, v := range views {
		pulls = append(pulls, v.Pulls...)
		if v.Stale {
			stale = append(stale, v.Name)
		}
	}
	slices.SortStableFunc(pulls, byPullStatus)

	text := "<b>" + plural(len(pulls), "open pull request") + "</b>"
	for _, p := range pulls[:min(replyRows, len(pulls))] {
		text += fmt.Sprintf("\n\n%s <b>%s</b> · %s\n%s", square(p.Status), link(p.URL, fmt.Sprintf("%s #%d", p.Repo, p.Number)), p.Status, notify.Escape(p.Title))
	}
	if more := len(pulls) - replyRows; more > 0 {
		text += fmt.Sprintf("\n\n<i>%d more in Shipwatch</i>", more)
	}
	if len(stale) > 0 {
		text += "\n\n⬜ Out of date: " + notify.Escape(strings.Join(stale, ", "))
	}
	return notify.Message{Text: text, Buttons: []notify.Button{{Text: "All pull requests", URL: s.URL + "/pulls"}}}
}

func (s *Server) alertsReply(repos []store.Repo) notify.Message {
	v := alertsView(repos, s.Now())
	text := "<b>" + plural(len(v.Rows), "open security alert") + "</b>"
	if len(v.Rows) == 0 && len(v.Errors) == 0 && len(repos) > 0 {
		text = "🟩 " + text
	}
	var totals []string
	for _, c := range v.Totals {
		if c.N > 0 {
			totals = append(totals, fmt.Sprintf("%s %s %d", square(c.Severity), c.Severity, c.N))
		}
	}
	if len(totals) > 0 {
		text += "\n" + strings.Join(totals, "  ")
	}
	for _, a := range v.Rows[:min(replyRows, len(v.Rows))] {
		fixed := "no fix yet"
		if a.Fixed != "" {
			fixed = "fixed in " + a.Fixed
		}
		text += fmt.Sprintf("\n\n%s <b>%s</b> in %s\n%s · %s", square(a.Severity), link(a.URL, a.Package), notify.Escape(a.Repo), notify.Escape(a.ID), notify.Escape(fixed))
	}
	if more := len(v.Rows) - replyRows; more > 0 {
		text += fmt.Sprintf("\n\n<i>%d more in Shipwatch</i>", more)
	}
	if len(v.Errors) > 0 {
		text += "\n\n⬜ <b>Incomplete</b>\n" + notify.Escape(strings.Join(v.Errors, "\n"))
	}
	if len(v.Off) > 0 {
		text += "\n\n<i>Alerts are off: " + notify.Escape(strings.Join(v.Off, ", ")) + "</i>"
	}
	return notify.Message{Text: text, Buttons: []notify.Button{{Text: "Alert details", URL: s.URL + "/alerts"}}}
}
