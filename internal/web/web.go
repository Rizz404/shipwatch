// Package web serves the pages. It only reads: nothing here changes GitHub or the server.
package web

import (
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
	"github.com/Rizz404/shipwatch/internal/sync"
)

//go:embed templates/*.html static/*
var files embed.FS

func pages() map[string]*template.Template {
	out := map[string]*template.Template{}
	funcs := template.FuncMap{"slug": func(s string) string { return strings.ReplaceAll(strings.ToLower(s), " ", "-") }}
	for _, name := range []string{"overview", "repo", "pulls", "history", "alerts", "staging", "login", "notfound"} {
		out[name] = template.Must(template.New(name).Funcs(funcs).ParseFS(files, "templates/layout.html", "templates/parts.html", "templates/"+name+".html"))
	}
	return out
}

type Server struct {
	Store   *store.Store
	Auth    *Auth // nil turns login off
	Trusted []netip.Prefix
	Targets []sync.Target
	Now     func() time.Time
	Webhook http.Handler // nil until a secret is configured
	URL     string       // public address, for links in bot replies

	pages   map[string]*template.Template
	version string // of the style sheet and script, so a release is never shown with old ones
}

func assetVersion() string {
	h := sha256.New()
	for _, name := range []string{"static/app.css", "static/htmx.min.js"} {
		b, err := files.ReadFile(name)
		if err != nil {
			panic(err) // the files are embedded at build time
		}
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

type page struct {
	Title, Path  string
	Version      string
	Nav          string
	Owner        bool
	CSRF         string
	LoginEnabled bool
	Refresh      bool
	Paused       bool
	PauseURL     string
	Data         any
}

func (s *Server) Handler() http.Handler {
	s.pages = pages()
	s.version = assetVersion()
	m := http.NewServeMux()
	static, _ := fs.Sub(files, "static")
	m.Handle("GET /static/", http.StripPrefix("/static/", cached(http.FileServerFS(static))))
	m.HandleFunc("GET /{$}", s.overview)
	m.HandleFunc("GET /repos/{name}", s.repo)
	m.HandleFunc("GET /pulls", s.pulls)
	m.HandleFunc("GET /history", s.history)
	m.HandleFunc("GET /alerts", s.owner(s.alerts))
	m.HandleFunc("GET /staging", s.owner(s.staging))
	m.HandleFunc("GET /login", s.loginPage)
	m.HandleFunc("POST /login", s.loginPost)
	m.HandleFunc("POST /logout", s.logout)
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	m.HandleFunc("GET /healthz/data", s.healthData)
	m.HandleFunc("/", s.notFound)

	root := http.NewServeMux()
	root.Handle("/", http.NewCrossOriginProtection().Handler(m))
	if s.Webhook != nil {
		root.Handle("POST /webhooks/github", s.Webhook) // authenticated by its signature
	}
	return headers(root)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Strict-Transport-Security", "max-age=31536000")
		// no-store: the owner's pages must never be cached on the way. no-transform: a proxy
		// must not add scripts, such as Cloudflare's analytics beacon.
		h.Set("Cache-Control", "no-store, no-transform")
		next.ServeHTTP(w, r)
	})
}

func cached(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) viewer(r *http.Request) (store.Viewer, session) {
	if _, sess, ok := s.Auth.session(r); ok {
		return store.Owner, sess
	}
	return store.Visitor, session{}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name string, p page) {
	viewer, sess := s.viewer(r)
	p.Owner, p.CSRF, p.LoginEnabled = viewer == store.Owner, sess.csrf, s.Auth != nil
	p.Path, p.Version = r.URL.RequestURI(), s.version
	// Pausing is a plain link, so it works without a script of our own.
	q := r.URL.Query()
	if p.Refresh && q.Get("live") == "off" {
		p.Refresh, p.Paused = false, true
		q.Del("live")
	} else {
		q.Set("live", "off")
	}
	p.PauseURL = (&url.URL{Path: r.URL.Path, RawQuery: q.Encode()}).String()
	// A refresh of an owner's page after the session ended reloads the whole page,
	// so private repositories never just disappear from it.
	if r.Header.Get("X-Owner") == "1" && !p.Owner {
		w.Header().Set("HX-Refresh", "true")
		return
	}
	var out strings.Builder
	if err := s.pages[name].ExecuteTemplate(&out, "layout", p); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(out.String()))
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	log.Print("web: ", err)
	http.Error(w, "something failed on the server", http.StatusInternalServerError)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusNotFound, "notfound", page{Title: "Not found"})
}

func (s *Server) tags(viewer store.Viewer) []sync.Tag {
	// Tag names belong to platform-workflows, so they follow its visibility.
	if _, ok, err := s.Store.Repo(viewer, sync.PlatformRepo); err != nil || !ok {
		return nil
	}
	var t sync.Tags
	if _, err := s.Store.Meta("tags", &t); err != nil {
		log.Print("web: ", err)
	}
	return t.List
}

// views loads every repository the viewer may see.
func (s *Server) views(viewer store.Viewer) ([]store.Repo, []RepoView, error) {
	repos, err := s.Store.Repos(viewer)
	if err != nil {
		return nil, nil, err
	}
	now := s.Now()
	tags := s.tags(viewer)
	var out []RepoView
	for _, r := range repos {
		runs, err := s.Store.Runs(viewer, r.Name, now.AddDate(0, 0, -90))
		if err != nil {
			return nil, nil, err
		}
		out = append(out, repoView(r, runs, tags, now))
	}
	return repos, out, nil
}

type overview struct {
	Attention, Quiet []RepoView
	Applications     int
	UpToDate         int
	Unknown          int
	Running          []RunView
	Totals           []Count
	AlertsUnknown    int
	Staging          int
	Sources          []Source
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	viewer, _ := s.viewer(r)
	repos, views, err := s.views(viewer)
	if err != nil {
		s.fail(w, err)
		return
	}
	d := overview{Staging: stagingRunning(repos), Sources: sources(repos, s.Now())}
	d.Totals, d.AlertsUnknown = alertTotals(repos)
	// Applications come first inside each group: they answer whether main is in production.
	slices.SortStableFunc(views, func(a, b RepoView) int {
		if a.App != b.App {
			if a.App {
				return -1
			}
			return 1
		}
		return 0
	})
	for _, v := range views {
		if v.App {
			d.Applications++
			switch release.State(v.State) {
			case release.UpToDate:
				d.UpToDate++
			case release.Unknown:
				d.Unknown++
			}
		}
		if v.Attention {
			d.Attention = append(d.Attention, v)
		} else {
			d.Quiet = append(d.Quiet, v)
		}
		d.Running = append(d.Running, v.Running...)
	}
	s.render(w, r, http.StatusOK, "overview", page{Title: "Overview", Nav: "overview", Refresh: true, Data: d})
}

type repoPage struct {
	RepoView
	Owner   bool
	Alerts  AlertsView
	Staging []StagingRow
}

func (s *Server) repo(w http.ResponseWriter, r *http.Request) {
	viewer, _ := s.viewer(r)
	repo, ok, err := s.Store.Repo(viewer, r.PathValue("name"))
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		s.notFound(w, r) // a private repository looks exactly like an unknown name
		return
	}
	now := s.Now()
	runs, err := s.Store.Runs(viewer, repo.Name, now.AddDate(0, 0, -90))
	if err != nil {
		s.fail(w, err)
		return
	}
	d := repoPage{RepoView: repoView(repo, runs, s.tags(viewer), now), Owner: viewer == store.Owner}
	if d.Owner {
		d.Alerts = alertsView([]store.Repo{repo}, now)
		d.Staging = stagingView([]store.Repo{repo}, now)
	}
	s.render(w, r, http.StatusOK, "repo", page{Title: repo.Name, Refresh: true, Data: d})
}

type pullsPage struct {
	Dependabot bool
	Pulls      []PullView
	Sources    []Source
}

func (s *Server) pulls(w http.ResponseWriter, r *http.Request) {
	viewer, _ := s.viewer(r)
	repos, views, err := s.views(viewer)
	if err != nil {
		s.fail(w, err)
		return
	}
	d := pullsPage{Dependabot: r.URL.Query().Get("author") == "dependabot", Sources: sources(repos, s.Now())[:min(1, len(repos))]}
	for _, v := range views {
		for _, p := range v.Pulls {
			if !d.Dependabot || p.Dependabot {
				d.Pulls = append(d.Pulls, p)
			}
		}
	}
	slices.SortStableFunc(d.Pulls, byPullStatus)
	s.render(w, r, http.StatusOK, "pulls", page{Title: "Pull requests", Nav: "pulls", Refresh: true, Data: d})
}

var pullOrder = []string{"failing", "conflict", "blocked", "behind", "ready", "running", "unknown", "draft"}

func byPullStatus(a, b PullView) int {
	return slices.Index(pullOrder, a.Status) - slices.Index(pullOrder, b.Status)
}

// owner sends visitors to the login page.
func (s *Server) owner(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if viewer, _ := s.viewer(r); viewer != store.Owner {
			if r.Header.Get("HX-Request") != "" {
				w.Header().Set("HX-Redirect", "/login")
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func (s *Server) alerts(w http.ResponseWriter, r *http.Request) {
	repos, err := s.Store.Repos(store.Owner)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, http.StatusOK, "alerts", page{Title: "Security alerts", Nav: "alerts", Refresh: true, Data: alertsView(repos, s.Now())})
}

func (s *Server) staging(w http.ResponseWriter, r *http.Request) {
	repos, err := s.Store.Repos(store.Owner)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, http.StatusOK, "staging", page{Title: "Staging", Nav: "staging", Refresh: true, Data: stagingView(repos, s.Now())})
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "login", page{Title: "Sign in", Nav: "login", Data: ""})
}

func (s *Server) loginPost(w http.ResponseWriter, r *http.Request) {
	if s.Auth == nil {
		s.notFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	token, locked := s.Auth.login(clientIP(r, s.Trusted), r.PostFormValue("password"), r.PostFormValue("code"))
	switch {
	case locked:
		s.render(w, r, http.StatusTooManyRequests, "login", page{Title: "Sign in", Nav: "login",
			Data: "Too many failed attempts. Try again in 15 minutes."})
	case token == "":
		s.render(w, r, http.StatusUnauthorized, "login", page{Title: "Sign in", Nav: "login",
			Data: "The password or the code is wrong. A code works only once."})
	default:
		http.SetCookie(w, cookie(token, int(sessionTTL.Seconds())))
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if token, sess, ok := s.Auth.session(r); ok {
		if subtle.ConstantTimeCompare([]byte(r.PostFormValue("csrf")), []byte(sess.csrf)) != 1 {
			http.Error(w, "the form is out of date, reload the page", http.StatusForbidden)
			return
		}
		s.Auth.end(token)
	}
	http.SetCookie(w, cookie("", -1))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// healthData is for uptime-monitor. It returns a status and nothing else.
func (s *Server) healthData(w http.ResponseWriter, _ *http.Request) {
	repos, err := s.Store.Repos(store.Owner)
	now := s.Now()
	healthy := err == nil && len(repos) >= len(s.Targets)
	for _, r := range repos {
		if now.Sub(r.SyncedAt) > release.GitHubLimit ||
			r.Kind == release.Server && now.Sub(r.Production.Seen) > release.ServerLimit {
			healthy = false
		}
	}
	if !healthy {
		http.Error(w, "out of date", http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintln(w, "ok")
}
