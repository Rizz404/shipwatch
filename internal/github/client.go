// Package github is a small read-only client for the GitHub REST API.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxBody  = 20 << 20
	maxPages = 20
)

// Cache keeps the last answer of each URL so an unchanged one (304) can be reused.
type Cache interface {
	CacheGet(url string) (etag string, body []byte, next string, ok bool)
	CachePut(url, etag string, body []byte, next string) error
}

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("GitHub %d: %s", e.Status, e.Message) }

type RateLimited struct{ Until time.Time }

func (e *RateLimited) Error() string {
	return "GitHub rate limit, waiting until " + e.Until.UTC().Format(time.RFC3339)
}

type Client struct {
	Base, Token string
	HTTP        *http.Client
	Cache       Cache
	Now         func() time.Time

	mu                  sync.Mutex // requests run one at a time
	until               time.Time
	backoff             time.Duration
	requests, unchanged int
}

func New(token string, cache Cache) *Client {
	return &Client{Base: "https://api.github.com", Token: token, Cache: cache,
		HTTP: &http.Client{Timeout: 30 * time.Second}, Now: time.Now}
}

// Stats returns how many requests were sent and how many were answered with 304.
func (c *Client) Stats() (requests, unchanged int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.requests, c.unchanged
}

// Get decodes one answer into out.
func (c *Client) Get(ctx context.Context, path string, out any) error {
	body, _, err := c.fetch(ctx, c.Base+path)
	if err != nil {
		return err
	}
	return decode(body, out)
}

// Pages calls each for every page, following the Link header.
func (c *Client) Pages(ctx context.Context, path string, each func([]byte) error) error {
	url := c.Base + path
	for i := 0; url != "" && i < maxPages; i++ {
		body, next, err := c.fetch(ctx, url)
		if err != nil {
			return err
		}
		if err := each(body); err != nil {
			return err
		}
		url = next
	}
	return nil
}

// List collects every page of an endpoint that answers with an array.
func List[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	var all []T
	err := c.Pages(ctx, path, func(body []byte) error {
		var page []T
		if err := decode(body, &page); err != nil {
			return err
		}
		all = append(all, page...)
		return nil
	})
	return all, err
}

func decode(body []byte, out any) error {
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("GitHub answer not understood: %w", err)
	}
	return nil
}

var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

func (c *Client) fetch(ctx context.Context, url string) (body []byte, next string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Now().Before(c.until) {
		return nil, "", &RateLimited{c.until}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "shipwatch")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	etag, cached, cachedNext, ok := "", []byte(nil), "", false
	if c.Cache != nil {
		etag, cached, cachedNext, ok = c.Cache.CacheGet(url)
		if ok {
			req.Header.Set("If-None-Match", etag)
		}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	c.requests++
	if resp.StatusCode == http.StatusNotModified && ok {
		c.unchanged++
		c.backoff = 0
		if err := c.Cache.CachePut(url, etag, cached, cachedNext); err != nil {
			return nil, "", err
		}
		return cached, cachedNext, nil
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, "", err
	}
	if len(body) > maxBody {
		return nil, "", fmt.Errorf("GitHub answer too large")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", c.failure(resp, body)
	}
	c.backoff = 0
	// The token must never follow a link to another host.
	if m := nextLink.FindStringSubmatch(resp.Header.Get("Link")); m != nil && strings.HasPrefix(m[1], c.Base+"/") {
		next = m[1]
	}
	if tag := resp.Header.Get("ETag"); tag != "" && c.Cache != nil {
		if err := c.Cache.CachePut(url, tag, body, next); err != nil {
			return nil, "", err
		}
	}
	return body, next, nil
}

func (c *Client) failure(resp *http.Response, body []byte) error {
	var msg struct{ Message string }
	_ = json.Unmarshal(body, &msg)
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		now := c.Now()
		switch {
		case resp.Header.Get("Retry-After") != "":
			s, err := strconv.Atoi(resp.Header.Get("Retry-After"))
			if err != nil {
				s = 60
			}
			c.until = now.Add(time.Duration(s) * time.Second)
		case resp.Header.Get("X-RateLimit-Remaining") == "0":
			s, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64)
			if err != nil {
				s = now.Add(time.Minute).Unix()
			}
			c.until = time.Unix(s, 0)
		case resp.StatusCode == http.StatusTooManyRequests || strings.Contains(strings.ToLower(msg.Message), "rate limit"):
			c.backoff = min(max(c.backoff*2, time.Minute), time.Hour)
			c.until = now.Add(c.backoff)
		default:
			return &Error{resp.StatusCode, msg.Message}
		}
		return &RateLimited{c.until}
	}
	return &Error{resp.StatusCode, msg.Message}
}
