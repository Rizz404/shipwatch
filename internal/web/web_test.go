package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
	"github.com/Rizz404/shipwatch/internal/sync"
	"golang.org/x/crypto/bcrypt"
)

const password = "correct horse battery"

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

type fixture struct {
	*Server
	handler http.Handler
	secret  []byte
	clock   *time.Time
}

// Every private name carries the marker "zzz", which must never reach a visitor.
func newFixture(t *testing.T) fixture {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	clock := now
	clockNow := func() time.Time { return clock }

	const main, live = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	add := func(name string, kind release.Kind, public bool, marker string) {
		err := st.Update(name, func(r *store.Repo) {
			r.Kind, r.Public = kind, public
			r.Main = release.Version{SHA: main, Seen: now}
			r.SyncedAt, r.AlertsAt = now, now
			r.Pulls = []store.Pull{{Number: 1, Title: marker + "pull <script>alert(1)</script>", URL: "https://github.com/x/" + name + "/pull/1", Author: dependabot, Status: "failing", Updated: now}}
			r.Alerts = []store.Alert{{Number: 1, Severity: "critical", Package: marker + "package", ID: marker + "CVE-1", URL: "https://example.invalid"}}
			r.Pins = []string{"aaaa"}
			if kind == release.Server {
				r.Production = store.Target{Version: release.Version{SHA: live, Seen: now}}
				r.Staging = store.Target{Version: release.Version{SHA: main, Seen: now}, Running: true, Started: now.Add(-2 * time.Hour)}
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		err = st.SaveRuns(name, []store.Run{{ID: int64(len(name)), Name: marker + "workflow", Title: marker + "title", Created: now,
			Run: release.Run{Path: release.ReleaseWorkflow, Event: "push", Branch: "main", SHA: main, Status: "in_progress"}, Job: marker + "job"}})
		if err != nil {
			t.Fatal(err)
		}
	}
	add("open-app", release.Server, true, "")
	add("zzz-hidden-app", release.Server, false, "zzz")
	add(sync.PlatformRepo, release.Platform, false, "zzz")
	if err := st.SetMeta("tags", sync.Tags{At: now, List: []sync.Tag{{Name: "v9.9.9-zzz", SHA: "aaaa"}}}); err != nil {
		t.Fatal(err)
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	secret := NewTOTPSecret()
	auth, err := NewAuth(string(hash), secret, clockNow)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := decodeSecret(secret)
	s := &Server{Store: st, Auth: auth, Now: clockNow, Targets: []sync.Target{{Name: "open-app"}, {Name: "zzz-hidden-app"}, {Name: sync.PlatformRepo}}}
	return fixture{s, s.Handler(), key, &clock}
}

func (f fixture) do(method, path string, form url.Values, c *http.Cookie, headers ...string) *httptest.ResponseRecorder {
	var body *strings.Reader = strings.NewReader(form.Encode())
	r := httptest.NewRequest(method, path, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if c != nil {
		r.AddCookie(c)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}

func (f fixture) code() string { return totpCode(f.secret, f.clock.Unix()/totpPeriod) }

func (f fixture) login(t *testing.T) *http.Cookie {
	w := f.do("POST", "/login", url.Values{"password": {password}, "code": {f.code()}}, nil)
	if w.Code != http.StatusSeeOther || len(w.Result().Cookies()) != 1 {
		t.Fatal("login failed", w.Code, w.Body)
	}
	return w.Result().Cookies()[0]
}

var publicRoutes = []string{"/", "/repos/open-app", "/repos/zzz-hidden-app", "/repos/" + sync.PlatformRepo, "/repos/nothing",
	"/pulls", "/pulls?author=dependabot", "/history", "/?live=off", "/alerts", "/staging", "/login", "/healthz", "/healthz/data", "/nope", "/static/app.css"}

func TestBotAnswersEscapeOutsideText(t *testing.T) {
	f := newFixture(t)
	f.URL = "https://pages.example"
	for command, want := range map[string]string{"status": "open-app", "prs": "pull &lt;script&gt;", "alerts": "CVE-1", "start": "/status"} {
		m, err := f.Answer(command)
		if err != nil || !strings.Contains(m.Text, want) || strings.Contains(m.Text, "<script>") || len(m.Buttons) != 1 {
			t.Error(command, err, m.Text)
		}
		t.Log(m.Text)
	}
}

func TestVisitorsNeverSeePrivateRepositories(t *testing.T) {
	f := newFixture(t)
	for _, path := range publicRoutes {
		for _, header := range [][]string{nil, {"HX-Request", "true"}} {
			w := f.do("GET", path, nil, nil, header...)
			body := w.Body.String()
			for k, v := range w.Header() {
				body += k + strings.Join(v, "")
			}
			// The path a visitor typed may come back in the page's own refresh address.
			body = strings.ReplaceAll(body, `hx-get="`+path+`"`, "")
			if strings.Contains(body, "zzz") || strings.Contains(body, "hidden") {
				t.Errorf("%s leaks a private trace:\n%s", path, body)
			}
		}
	}
	private, unknown := f.do("GET", "/repos/zzz-hidden-app", nil, nil), f.do("GET", "/repos/nothing", nil, nil)
	strip := func(w *httptest.ResponseRecorder) string {
		return strings.ReplaceAll(strings.ReplaceAll(w.Body.String(), "zzz-hidden-app", "X"), "nothing", "X")
	}
	if private.Code != 404 || unknown.Code != 404 || strip(private) != strip(unknown) {
		t.Error("a private repository must look exactly like an unknown name")
	}
}

func TestVisitorTotalsAndPrivacyOfDetails(t *testing.T) {
	f := newFixture(t)
	body := f.do("GET", "/", nil, nil).Body.String()
	for _, want := range []string{`status-critical">critical</span> <b>1</b>`, "Staging running: <b>1</b>", "open-app", "0 of 1 applications"} {
		if !strings.Contains(body, want) {
			t.Errorf("overview misses %q", want)
		}
	}
	// Totals only: no package, identifier or staging detail, on the repository page either.
	for _, path := range []string{"/", "/repos/open-app"} {
		body := f.do("GET", path, nil, nil).Body.String()
		for _, secret := range []string{"CVE-1", "package in", "running too long", "/alerts", "/staging"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s shows %q to a visitor", path, secret)
			}
		}
	}
	for _, path := range []string{"/alerts", "/staging"} {
		if w := f.do("GET", path, nil, nil); w.Code != 303 || w.Header().Get("Location") != "/login" {
			t.Error(path, w.Code)
		}
	}
}

func TestOwnerSeesEverythingAndTitlesAreEscaped(t *testing.T) {
	f := newFixture(t)
	c := f.login(t)
	for path, wants := range map[string][]string{
		"/":                     {"zzz-hidden-app", "Sign out", "Running now"},
		"/repos/zzz-hidden-app": {"zzzCVE-1", "running too long", "v9.9.9-zzz", "zzzjob"},
		"/pulls":                {"zzzpull", "&lt;script&gt;"},
		"/alerts":               {"zzzpackage", "There is no fix yet"},
		"/staging":              {"zzz-hidden-app", "running too long"},
	} {
		w := f.do("GET", path, nil, c)
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body)
		}
		for _, want := range wants {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s misses %q", path, want)
			}
		}
		if strings.Contains(w.Body.String(), "<script>alert") {
			t.Error(path, "title not escaped")
		}
	}
}

func TestPagesAreNeitherCachedNorRewritten(t *testing.T) {
	f := newFixture(t)
	if got := f.do("GET", "/", nil, nil).Header().Get("Cache-Control"); got != "no-store, no-transform" {
		t.Error(got)
	}
}

func TestPauseStopsTheRefresh(t *testing.T) {
	f := newFixture(t)
	live := f.do("GET", "/pulls?author=dependabot", nil, nil).Body.String()
	if !strings.Contains(live, "hx-trigger") || !strings.Contains(live, "/pulls?author=dependabot&amp;live=off") {
		t.Error(live)
	}
	paused := f.do("GET", "/pulls?author=dependabot&live=off", nil, nil).Body.String()
	if strings.Contains(paused, "hx-trigger") || !strings.Contains(paused, "Resume updates") || !strings.Contains(paused, "href=\"/pulls?author=dependabot\"") {
		t.Error(paused)
	}
}

func TestAssetsCarryTheirVersion(t *testing.T) {
	f := newFixture(t)
	body := f.do("GET", "/", nil, nil).Body.String()
	v := assetVersion()
	if len(v) != 12 || !strings.Contains(body, "app.css?v="+v) || !strings.Contains(body, "htmx.min.js?v="+v) {
		t.Error(body)
	}
	if w := f.do("GET", "/static/app.css?v="+v, nil, nil); w.Code != 200 {
		t.Error(w.Code)
	}
}

func TestHeadlineCountsUnknownApart(t *testing.T) {
	f := newFixture(t)
	*f.clock = now.Add(time.Hour)
	if body := f.do("GET", "/", nil, nil).Body.String(); !strings.Contains(body, "in production, 1 unknown</h1>") {
		t.Error(body)
	}
}

func TestSessionCookieAndLogout(t *testing.T) {
	f := newFixture(t)
	c := f.login(t)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("weak cookie %+v", c)
	}
	if w := f.do("POST", "/logout", url.Values{"csrf": {"wrong"}}, c); w.Code != 403 {
		t.Error("logout without the token", w.Code)
	}
	_, s, _ := f.Auth.session(requestWith(c))
	if w := f.do("POST", "/logout", url.Values{"csrf": {s.csrf}}, c, "Sec-Fetch-Site", "cross-site"); w.Code != 403 {
		t.Error("cross-site request accepted", w.Code)
	}
	if w := f.do("POST", "/logout", url.Values{"csrf": {s.csrf}}, c); w.Code != 303 {
		t.Error(w.Code)
	}
	if w := f.do("GET", "/alerts", nil, c); w.Code != 303 {
		t.Error("session survived logout")
	}
}

func requestWith(c *http.Cookie) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(c)
	return r
}

func TestSessionExpiresAndOwnerRefreshReloads(t *testing.T) {
	f := newFixture(t)
	c := f.login(t)
	*f.clock = now.Add(sessionTTL + time.Second)
	if w := f.do("GET", "/alerts", nil, c); w.Code != 303 {
		t.Error("expired session accepted", w.Code)
	}
	if w := f.do("GET", "/", nil, c, "HX-Request", "true", "X-Owner", "1"); w.Header().Get("HX-Refresh") != "true" || w.Body.Len() != 0 {
		t.Error("an owner page must reload, not lose rows")
	}
}

func TestOneTimeCodeWorksOnce(t *testing.T) {
	f := newFixture(t)
	form := url.Values{"password": {password}, "code": {f.code()}}
	if w := f.do("POST", "/login", form, nil); w.Code != 303 {
		t.Fatal(w.Code)
	}
	if w := f.do("POST", "/login", form, nil); w.Code != 401 {
		t.Error("replayed code accepted", w.Code)
	}
	if w := f.do("POST", "/login", url.Values{"password": {password}, "code": {"000000x"}}, nil); w.Code != 401 {
		t.Error("wrong code accepted", w.Code)
	}
}

func TestLockAfterFiveFailures(t *testing.T) {
	f := newFixture(t)
	bad := url.Values{"password": {"nope"}, "code": {f.code()}}
	for range maxFails {
		if w := f.do("POST", "/login", bad, nil); w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	good := url.Values{"password": {password}, "code": {f.code()}}
	if w := f.do("POST", "/login", good, nil); w.Code != 429 {
		t.Error("not locked", w.Code)
	}
	// An untrusted peer cannot escape the lock by inventing an address.
	if w := f.do("POST", "/login", good, nil, "X-Real-IP", "203.0.113.9"); w.Code != 429 {
		t.Error("header escaped the lock", w.Code)
	}
	*f.clock = now.Add(lockoutTime + time.Second)
	if w := f.do("POST", "/login", url.Values{"password": {password}, "code": {f.code()}}, nil); w.Code != 303 {
		t.Error("still locked after the lock time", w.Code)
	}
}

// RFC 6238 appendix B, SHA-1, last six digits.
func TestTOTPVectors(t *testing.T) {
	key := []byte("12345678901234567890")
	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		if got := totpCode(key, unix/totpPeriod); got != want {
			t.Error(unix, got, want)
		}
	}
}

func TestLoginOffWithoutSecrets(t *testing.T) {
	f := newFixture(t)
	f.Server.Auth = nil
	if w := f.do("POST", "/login", url.Values{"password": {password}}, nil); w.Code != 404 {
		t.Error(w.Code)
	}
	if body := f.do("GET", "/login", nil, nil).Body.String(); !strings.Contains(body, "turned off") {
		t.Error(body)
	}
}

func TestHealth(t *testing.T) {
	f := newFixture(t)
	if w := f.do("GET", "/healthz/data", nil, nil); w.Code != 200 || w.Body.String() != "ok\n" {
		t.Error(w.Code, w.Body)
	}
	*f.clock = now.Add(6 * time.Minute) // server status is out of date
	if w := f.do("GET", "/healthz/data", nil, nil); w.Code != 503 || w.Body.String() != "out of date\n" {
		t.Error(w.Code, w.Body)
	}
	if w := f.do("GET", "/healthz", nil, nil); w.Code != 200 {
		t.Error(w.Code)
	}
	// Old data stays visible with its age and becomes Unknown.
	body := f.do("GET", "/", nil, nil).Body.String()
	if !strings.Contains(body, "Unknown") || !strings.Contains(body, "out of date") || !strings.Contains(body, "open-app") {
		t.Error(body)
	}
}
