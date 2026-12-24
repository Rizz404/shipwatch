package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type memory map[string]struct {
	etag, next string
	body       []byte
}

func (m memory) CacheGet(url string) (string, []byte, string, bool) {
	v, ok := m[url]
	return v.etag, v.body, v.next, ok
}

func (m memory) CachePut(url, etag string, body []byte, next string) error {
	v := m[url]
	v.etag, v.body, v.next = etag, body, next
	m[url] = v
	return nil
}

func client(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New("test-token", memory{})
	c.Base = srv.URL
	return c
}

func TestNotModifiedReusesBodyAndPages(t *testing.T) {
	var base string
	c := client(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("token not sent")
		}
		page := r.URL.Query().Get("page")
		tag := `"p` + page + `"`
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", tag)
		if page == "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s/items?page=2>; rel="next", <%s/items?page=2>; rel="last"`, base, base))
			fmt.Fprint(w, `[1,2]`)
			return
		}
		fmt.Fprint(w, `[3]`)
	})
	base = c.Base
	for range 2 {
		got, err := List[int](context.Background(), c, "/items")
		if err != nil || fmt.Sprint(got) != "[1 2 3]" {
			t.Fatal(got, err)
		}
	}
	if requests, unchanged := c.Stats(); requests != 4 || unchanged != 2 {
		t.Fatal(requests, unchanged)
	}
}

func TestLinkToAnotherHostIsNotFollowed(t *testing.T) {
	c := client(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Link", `<https://elsewhere.invalid/next>; rel="next"`)
		fmt.Fprint(w, `[1]`)
	})
	got, err := List[int](context.Background(), c, "/items")
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}

func TestRateLimits(t *testing.T) {
	start := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		status  int
		header  map[string]string
		message string
		wait    time.Duration
	}{
		"retry-after": {429, map[string]string{"Retry-After": "90"}, "", 90 * time.Second},
		"reset":       {403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(start.Add(5 * time.Minute).Unix())}, "", 5 * time.Minute},
		"secondary":   {403, nil, "You have exceeded a secondary rate limit", time.Minute},
	} {
		calls, now := 0, start
		cl := client(t, func(w http.ResponseWriter, _ *http.Request) {
			calls++
			for k, v := range c.header {
				w.Header().Set(k, v)
			}
			w.WriteHeader(c.status)
			fmt.Fprintf(w, `{"message":%q}`, c.message)
		})
		cl.Now = func() time.Time { return now }
		var limit *RateLimited
		if err := cl.Get(context.Background(), "/x", new(any)); !errors.As(err, &limit) || !limit.Until.Equal(start.Add(c.wait)) {
			t.Fatalf("%s: %v", name, err)
		}
		if err := cl.Get(context.Background(), "/x", new(any)); !errors.As(err, &limit) || calls != 1 {
			t.Fatalf("%s: requests must stop until the wait is over, calls=%d", name, calls)
		}
		now = start.Add(c.wait + time.Second)
		_ = cl.Get(context.Background(), "/x", new(any))
		if calls != 2 {
			t.Fatalf("%s: no request after the wait", name)
		}
		if name == "secondary" {
			if _ = cl.Get(context.Background(), "/x", new(any)); !cl.until.Equal(now.Add(2 * time.Minute)) {
				t.Fatalf("wait must double, got %s", cl.until.Sub(now))
			}
		}
	}
}

func TestErrorsAndBrokenAnswers(t *testing.T) {
	c := client(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Not Found"}`)
			return
		}
		fmt.Fprint(w, `{"broken`)
	})
	var api *Error
	if err := c.Get(context.Background(), "/missing", new(any)); !errors.As(err, &api) || api.Status != 404 {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), "/broken", new(any)); err == nil {
		t.Fatal("broken answer accepted")
	}
}
