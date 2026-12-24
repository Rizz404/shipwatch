// Package store keeps the SQLite cache. Every read takes a Viewer, and private
// repositories are filtered here so that no page or total can leak them.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/Rizz404/shipwatch/internal/release"
	_ "modernc.org/sqlite"
)

// The schema version is part of the file name: a new schema starts with a new file (ADR-006).
const fileName = "shipwatch-v1.db"

const schema = `
CREATE TABLE IF NOT EXISTS repositories (
	name   TEXT PRIMARY KEY,
	public INTEGER NOT NULL DEFAULT 0,
	data   TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS runs (
	id      INTEGER PRIMARY KEY,
	repo    TEXT NOT NULL,
	created INTEGER NOT NULL,
	data    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS runs_repo ON runs (repo, created);
CREATE TABLE IF NOT EXISTS http_cache (
	url  TEXT PRIMARY KEY,
	etag TEXT NOT NULL,
	body BLOB NOT NULL,
	next TEXT NOT NULL,
	used INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS outbox (
	key      TEXT PRIMARY KEY,
	text     TEXT NOT NULL,
	created  INTEGER NOT NULL,
	sent     INTEGER,
	attempts INTEGER NOT NULL DEFAULT 0,
	next     INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`

// Viewer says who is asking.
type Viewer int

const (
	Visitor Viewer = iota // public repositories only
	Owner
)

type Pull struct {
	Number     int       `json:"number"`
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	Author     string    `json:"author"`
	Head       string    `json:"head"`
	Draft      bool      `json:"draft"`
	MergeState string    `json:"merge_state"`
	Status     string    `json:"status"`
	Updated    time.Time `json:"updated"`
	Key        string    `json:"key"` // what the merge state was loaded for
}

type Alert struct {
	Number   int    `json:"number"`
	Severity string `json:"severity"`
	Package  string `json:"package"`
	ID       string `json:"id"` // CVE, or GHSA when there is no CVE
	Fixed    string `json:"fixed"`
	URL      string `json:"url"`
}

type Target struct {
	release.Version
	Sequence int       `json:"sequence"`
	Pending  bool      `json:"pending"`
	Running  bool      `json:"running"`
	Started  time.Time `json:"started"`
}

// Repo is everything known about one repository.
type Repo struct {
	Name   string       `json:"name"`
	Kind   release.Kind `json:"kind"`
	Public bool         `json:"public"` // false until GitHub says otherwise

	Main        release.Version `json:"main"`
	SyncedAt    time.Time       `json:"synced_at"` // last complete load of commit, runs and pull requests
	GitHubError string          `json:"github_error"`
	Pulls       []Pull          `json:"pulls"`
	BehindBy    int             `json:"behind_by"`
	BehindFor   string          `json:"behind_for"`

	Alerts      []Alert   `json:"alerts"`
	AlertsOff   bool      `json:"alerts_off"`
	AlertsAt    time.Time `json:"alerts_at"`
	AlertsTried time.Time `json:"alerts_tried"`
	AlertsError string    `json:"alerts_error"`

	Pins    []string `json:"pins"` // platform-workflows refs used on main
	PinsFor string   `json:"pins_for"`

	Vercel      release.Version `json:"vercel"`
	Production  Target          `json:"production"`
	Staging     Target          `json:"staging"`
	StatusError string          `json:"status_error"`

	HistoryLoaded bool `json:"history_loaded"`
}

// Live is the production version from whichever source the repository has.
func (r Repo) Live() release.Version {
	if r.Kind == release.Vercel {
		return r.Vercel
	}
	return r.Production.Version
}

// State applies the release rules to the stored facts. Pages and notifications both use it.
func (r Repo) State(runs []Run, now time.Time) release.State {
	return release.Decide(release.Facts{Kind: r.Kind, Main: r.Main, Production: r.Live(), Staging: r.Staging.Version, Runs: Rules(runs)}, now)
}

type Run struct {
	release.Run
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Title         string    `json:"title"`
	URL           string    `json:"url"`
	Created       time.Time `json:"created"`
	Started       time.Time `json:"started"`
	Job           string    `json:"job"`  // running or failed job
	Step          string    `json:"step"` // failed step
	DetailAttempt int       `json:"detail_attempt"`
}

// Rules returns the part of each run the release rules need.
func Rules(runs []Run) []release.Run {
	out := make([]release.Run, len(runs))
	for i := range runs {
		out[i] = runs[i].Run
	}
	return out
}

type Store struct {
	db *sql.DB
	mu sync.Mutex // makes read-change-write of a repository atomic
}

func Open(dir string) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(filepath.Join(dir, fileName)) + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Update changes one repository, creating it when it is new.
func (s *Store) Update(name string, change func(*Repo)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var r Repo
	var data string
	switch err := s.db.QueryRow(`SELECT data FROM repositories WHERE name = ?`, name).Scan(&data); {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal([]byte(data), &r); err != nil {
			return err
		}
	}
	r.Name = name
	change(&r)
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO repositories (name, public, data) VALUES (?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET public = excluded.public, data = excluded.data`, name, r.Public, string(b))
	return err
}

func scanJSON[T any](rows *sql.Rows, err error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var data string
		var v T
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Repos lists the repositories the viewer may see, by name.
func (s *Store) Repos(v Viewer) ([]Repo, error) {
	return scanJSON[Repo](s.db.Query(`SELECT data FROM repositories WHERE public = 1 OR ? ORDER BY name`, v == Owner))
}

// Repo returns false both for an unknown name and for one the viewer may not see.
func (s *Store) Repo(v Viewer, name string) (Repo, bool, error) {
	r, err := scanJSON[Repo](s.db.Query(`SELECT data FROM repositories WHERE name = ? AND (public = 1 OR ?)`, name, v == Owner))
	if err != nil || len(r) == 0 {
		return Repo{}, false, err
	}
	return r[0], true, nil
}

// Runs returns runs created since a time, newest first. An empty repo means all visible ones.
func (s *Store) Runs(v Viewer, repo string, since time.Time) ([]Run, error) {
	return scanJSON[Run](s.db.Query(`SELECT runs.data FROM runs JOIN repositories r ON r.name = runs.repo
		WHERE (r.public = 1 OR ?) AND (? = '' OR runs.repo = ?) AND runs.created >= ?
		ORDER BY runs.created DESC, runs.id DESC`, v == Owner, repo, repo, since.Unix()))
}

// SaveRuns inserts or replaces runs.
func (s *Store) SaveRuns(repo string, runs []Run) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range runs {
		b, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO runs (id, repo, created, data) VALUES (?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET data = excluded.data`, r.ID, repo, r.Created.Unix(), string(b)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteRun removes a run that GitHub no longer has.
func (s *Store) DeleteRun(id int64) error {
	_, err := s.db.Exec(`DELETE FROM runs WHERE id = ?`, id)
	return err
}

// Meta holds small values that belong to no single repository.
func (s *Store) Meta(key string, out any) (bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(v), out)
}

func (s *Store) SetMeta(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, string(b))
	return err
}

// Message is one notification in the outbox.
type Message struct {
	Key, Text string
	Attempts  int
}

// Enqueue records an event once: a key that exists is left alone.
func (s *Store) Enqueue(key, text string, now time.Time) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO outbox (key, text, created) VALUES (?, ?, ?)`, key, text, now.Unix())
	return err
}

// Waiting lists unsent messages whose retry time has come, oldest first.
func (s *Store) Waiting(now time.Time) ([]Message, error) {
	rows, err := s.db.Query(`SELECT key, text, attempts FROM outbox WHERE sent IS NULL AND next <= ? ORDER BY created, key LIMIT 20`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.Key, &m.Text, &m.Attempts); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) Sent(key string, now time.Time) error {
	_, err := s.db.Exec(`UPDATE outbox SET sent = ? WHERE key = ?`, now.Unix(), key)
	return err
}

func (s *Store) Delayed(key string, next time.Time) error {
	_, err := s.db.Exec(`UPDATE outbox SET attempts = attempts + 1, next = ? WHERE key = ?`, next.Unix(), key)
	return err
}

// Prune keeps 90 days of runs and drops cached answers that are no longer requested.
func (s *Store) Prune(now time.Time) error {
	_, err := s.db.Exec(`DELETE FROM runs WHERE created < ?; DELETE FROM http_cache WHERE used < ?; DELETE FROM outbox WHERE created < ?`,
		now.AddDate(0, 0, -90).Unix(), now.AddDate(0, 0, -7).Unix(), now.AddDate(0, 0, -90).Unix())
	return err
}

func (s *Store) CacheGet(url string) (etag string, body []byte, next string, ok bool) {
	err := s.db.QueryRow(`SELECT etag, body, next FROM http_cache WHERE url = ?`, url).Scan(&etag, &body, &next)
	return etag, body, next, err == nil
}

func (s *Store) CachePut(url, etag string, body []byte, next string) error {
	_, err := s.db.Exec(`INSERT INTO http_cache (url, etag, body, next, used) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (url) DO UPDATE SET etag = excluded.etag, body = excluded.body, next = excluded.next, used = excluded.used`,
		url, etag, body, next, time.Now().Unix())
	return err
}
