package notify

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
)

const (
	oldSHA = "1111111111111111111111111111111111111111"
	newSHA = "2222222222222222222222222222222222222222"
)

type world struct {
	t     *testing.T
	dir   string
	st    *store.Store
	n     *Notifier
	clock time.Time
	sent  []string
	down  bool
	tg    *Telegram
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, dir: t.TempDir(), clock: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if w.down {
			rw.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.URL.Path != "/botTOKEN/sendMessage" || r.PostFormValue("chat_id") != "42" {
			t.Error("unexpected request", r.URL.Path)
		}
		w.sent = append(w.sent, r.PostFormValue("text"))
		fmt.Fprint(rw, `{"ok":true}`)
	}))
	t.Cleanup(srv.Close)
	w.tg = NewTelegram("TOKEN", "42")
	w.tg.Base = srv.URL
	w.start()
	t.Cleanup(func() { w.st.Close() })
	return w
}

// start opens the same database again, as a restart does.
func (w *world) start() {
	if w.st != nil {
		w.st.Close()
	}
	st, err := store.Open(w.dir)
	if err != nil {
		w.t.Fatal(err)
	}
	on, _ := Types("")
	w.st, w.n = st, &Notifier{Store: st, Enabled: on, Now: func() time.Time { return w.clock }, URL: "https://pages.example"}
}

// app stores fresh facts for one application.
func (w *world) app(main, live, staging, conclusion string) {
	w.t.Helper()
	err := w.st.Update("web-shop", func(r *store.Repo) {
		r.Kind = release.Server
		r.Main = release.Version{SHA: main, Seen: w.clock}
		r.Production = store.Target{Version: release.Version{SHA: live, Seen: w.clock}}
		r.Staging = store.Target{Version: release.Version{SHA: staging, Seen: w.clock}}
	})
	if err != nil {
		w.t.Fatal(err)
	}
	if conclusion != "" {
		w.run("web-shop", 1, main, conclusion)
	}
}

func (w *world) run(repo string, id int64, sha, conclusion string) {
	w.t.Helper()
	err := w.st.SaveRuns(repo, []store.Run{{ID: id, Created: w.clock, Step: "Enforce vulnerability policy",
		Run: release.Run{Path: release.ReleaseWorkflow, Event: "push", Branch: "main", SHA: sha, Status: "completed", Conclusion: conclusion, Number: int(id), Updated: w.clock}}})
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) healthy() {
	w.t.Helper()
	w.app(oldSHA, oldSHA, oldSHA, "")
	w.pass(time.Minute, func() { w.app(oldSHA, oldSHA, oldSHA, "") })
}

// pass runs the notifier every 30 seconds for a while, refreshing nothing else.
func (w *world) pass(d time.Duration, refresh func()) {
	w.t.Helper()
	for end := w.clock.Add(d); w.clock.Before(end); {
		w.clock = w.clock.Add(30 * time.Second)
		if refresh != nil {
			refresh()
		}
		if err := w.n.Check(); err != nil {
			w.t.Fatal(err)
		}
		if err := w.tg.Deliver(context.Background(), w.st, w.clock); err != nil && !w.down {
			w.t.Fatal(err)
		}
	}
}

func TestHeldReleaseSendsExactlyOneMessageAlsoAfterRestart(t *testing.T) {
	w := newWorld(t)
	w.app(oldSHA, oldSHA, oldSHA, "")
	w.pass(time.Minute, func() { w.app(oldSHA, oldSHA, oldSHA, "") })
	held := func() { w.app(newSHA, oldSHA, newSHA, "failure") }
	held()
	w.pass(4*time.Minute, held)
	if len(w.sent) != 0 {
		t.Fatal("sent before the state lasted 5 minutes", w.sent)
	}
	w.pass(3*time.Minute, held)
	w.start()
	w.pass(10*time.Minute, held)
	if len(w.sent) != 1 || !strings.HasPrefix(w.sent[0], "🟨 <b>web-shop</b> · Held\n") {
		t.Fatal(w.sent)
	}
	// The release then succeeds: one message about that, and nothing more.
	done := func() { w.app(newSHA, newSHA, newSHA, "") }
	done()
	w.pass(2*time.Minute, done)
	w.start()
	w.pass(2*time.Minute, done)
	if len(w.sent) != 2 || !strings.HasPrefix(w.sent[1], "🟩 <b>web-shop</b> · Released\n") {
		t.Fatal(w.sent)
	}
}

func TestFailedReleaseNamesTheStep(t *testing.T) {
	w := newWorld(t)
	w.healthy()
	failed := func() { w.app(newSHA, oldSHA, oldSHA, "failure") }
	failed()
	w.pass(7*time.Minute, failed)
	if len(w.sent) != 1 || !strings.Contains(w.sent[0], "Release failed\nThe release did not succeed at &#34;Enforce vulnerability policy&#34;") {
		t.Fatal(w.sent)
	}
}

func TestOutOfDateDataSendsNothing(t *testing.T) {
	w := newWorld(t)
	w.healthy()
	w.app(newSHA, oldSHA, newSHA, "failure")
	w.pass(time.Minute, nil)
	w.clock = w.clock.Add(time.Hour) // nothing refreshes the facts
	w.pass(10*time.Minute, nil)
	if len(w.sent) != 0 {
		t.Fatal(w.sent)
	}
}

func TestEmptyDatabaseSendsNothingAboutThePast(t *testing.T) {
	w := newWorld(t)
	facts := func() {
		w.app(oldSHA, oldSHA, oldSHA, "")
		_ = w.st.Update("web-shop", func(r *store.Repo) {
			r.Alerts, r.AlertsAt = []store.Alert{{Number: 1, Severity: "critical", Package: "a"}}, w.clock
		})
		_ = w.st.Update("tools", func(r *store.Repo) {
			r.Kind, r.Main = release.Platform, release.Version{SHA: oldSHA, Seen: w.clock}
		})
		w.run("tools", 50, oldSHA, "failure")
	}
	facts()
	w.pass(10*time.Minute, facts)
	if len(w.sent) != 0 {
		t.Fatal(w.sent)
	}
}

func TestReleaseAlreadyHeldAtFirstStartSendsNothing(t *testing.T) {
	w := newWorld(t)
	held := func() { w.app(newSHA, oldSHA, newSHA, "failure") }
	held()
	w.pass(20*time.Minute, held)
	if len(w.sent) != 0 {
		t.Fatal(w.sent)
	}
}

func TestRollbackIsNotAnnouncedAsARelease(t *testing.T) {
	w := newWorld(t)
	w.healthy()
	err := w.st.SaveRuns("web-shop", []store.Run{{ID: 9, Created: w.clock,
		Run: release.Run{Path: release.RollbackWorkflow, Event: "workflow_dispatch", Branch: "main", SHA: oldSHA, Status: "in_progress", Updated: w.clock}}})
	if err != nil {
		t.Fatal(err)
	}
	back := func() { w.app(oldSHA, newSHA, newSHA, "") }
	back()
	w.pass(2*time.Minute, back)
	if len(w.sent) != 0 {
		t.Fatal(w.sent)
	}
}

func TestMainCIAndNewAlertsSendOnce(t *testing.T) {
	w := newWorld(t)
	main, alerts := oldSHA, []store.Alert{{Number: 1, Severity: "high", Package: "old"}}
	facts := func() {
		_ = w.st.Update("tools", func(r *store.Repo) {
			r.Kind, r.Main = release.Platform, release.Version{SHA: main, Seen: w.clock}
			r.Alerts, r.AlertsAt = alerts, w.clock
		})
	}
	facts()
	w.pass(time.Minute, facts)
	main = newSHA
	alerts = append(alerts, store.Alert{Number: 2, Severity: "critical", Package: "newpkg", ID: "CVE-2", Fixed: "2.0"}, store.Alert{Number: 3, Severity: "low", Package: "quiet"})
	facts()
	w.run("tools", 60, newSHA, "failure")
	w.pass(3*time.Minute, facts)
	w.start()
	w.pass(3*time.Minute, facts)
	if len(w.sent) != 2 {
		t.Fatal(len(w.sent), w.sent)
	}
	all := strings.Join(w.sent, "\n")
	if !strings.Contains(all, "<b>tools</b> · CI failed on main") || !strings.Contains(all, "<b>tools</b> · New CRITICAL alert\n<code>newpkg</code> · CVE-2\nFixed in 2.0") {
		t.Fatal(w.sent)
	}
}

func TestTelegramDownKeepsTheMessageAndRetries(t *testing.T) {
	w := newWorld(t)
	w.healthy()
	held := func() { w.app(newSHA, oldSHA, newSHA, "failure") }
	w.down = true
	held()
	w.pass(8*time.Minute, held)
	w.down = false
	w.pass(10*time.Minute, held)
	if len(w.sent) != 1 {
		t.Fatal(w.sent)
	}
}

func TestTurnedOffTypesSendNothing(t *testing.T) {
	w := newWorld(t)
	w.n.Enabled, _ = Types("ci,alert")
	w.healthy()
	held := func() { w.app(newSHA, oldSHA, newSHA, "failure") }
	held()
	w.pass(8*time.Minute, held)
	if len(w.sent) != 0 {
		t.Fatal(w.sent)
	}
	if none, err := Types("none"); err != nil || len(none) != 0 {
		t.Fatal(none, err)
	}
	if _, err := Types("releases"); err == nil {
		t.Fatal("a typing mistake must stop the start")
	}
}

func TestErrorsDoNotContainTheToken(t *testing.T) {
	tg := NewTelegram("SECRET-TOKEN", "1")
	tg.Base = "http://127.0.0.1:1"
	err := tg.send(context.Background(), Message{Text: "x"})
	if err == nil || strings.Contains(err.Error(), "SECRET-TOKEN") {
		t.Fatal(err)
	}
}

func TestOnlyTheOwnersChatIsAnswered(t *testing.T) {
	var replies []string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getUpdates") {
			fmt.Fprint(rw, `{"ok":true,"result":[{"update_id":7,"message":{"text":"/status","chat":{"id":99}}},`+
				`{"update_id":8,"message":{"text":"/prs@shipwatch_bot now","chat":{"id":42}}}]}`)
			return
		}
		replies = append(replies, r.PostFormValue("chat_id")+" "+r.PostFormValue("text"))
		fmt.Fprint(rw, `{"ok":true}`)
	}))
	defer srv.Close()
	tg := NewTelegram("TOKEN", "42")
	tg.Base = srv.URL
	offset, err := tg.poll(context.Background(), 0, func(c string) (Message, error) { return Message{Text: c}, nil })
	if err != nil || offset != 9 || len(replies) != 1 || replies[0] != "42 prs" {
		t.Fatal(offset, err, replies)
	}
}

func TestOldPlainRowsAreEscaped(t *testing.T) {
	if got := stored("Released: a <b>\nhttps://x").Text; got != "Released: a &lt;b&gt;\nhttps://x" {
		t.Fatal(got)
	}
}
