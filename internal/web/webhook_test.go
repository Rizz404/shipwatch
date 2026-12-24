package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rizz404/shipwatch/internal/sync"
)

func sign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func deliver(h http.Handler, event, body, signature string) int {
	r := httptest.NewRequest("POST", "/webhooks/github", strings.NewReader(body))
	r.Header.Set("X-GitHub-Event", event)
	if signature != "" {
		r.Header.Set("X-Hub-Signature-256", signature)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

// GitHub's published test value for validating webhook deliveries.
func TestSignatureTestValue(t *testing.T) {
	const want = "sha256=757107ea0eb2509fc211221cce984b8a37570b6d7586c22c46f4379c8b043e17"
	if got := sign("It's a Secret to Everybody", "Hello, World!"); got != want {
		t.Fatal(got)
	}
}

func TestWebhook(t *testing.T) {
	const secret = "s3cret"
	var refreshed []string
	h := Webhook(secret, []sync.Target{{Name: "web-shop", Webhook: true}, {Name: "polled"}}, func(n string) { refreshed = append(refreshed, n) })
	body := `{"repository":{"full_name":"Rizz404/web-shop"}}`
	other := `{"repository":{"full_name":"Rizz404/polled"}}`
	huge := strings.Repeat("a", maxWebhookBody+1)

	for name, c := range map[string]struct {
		event, body, signature string
		want                   int
	}{
		"valid":              {"workflow_job", body, sign(secret, body), 202},
		"missing signature":  {"push", body, "", 401},
		"wrong signature":    {"push", body, sign("other", body), 401},
		"signature of other": {"push", body, sign(secret, other), 401},
		"unknown repository": {"push", other, sign(secret, other), 404},
		"unused event":       {"issues", body, sign(secret, body), 400},
		"ping":               {"ping", body, sign(secret, body), 204},
		"too large":          {"push", huge, sign(secret, huge), 413},
		"not JSON":           {"push", "x", sign(secret, "x"), 400},
	} {
		if got := deliver(h, c.event, c.body, c.signature); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
	if len(refreshed) != 1 || refreshed[0] != "web-shop" {
		t.Error(refreshed)
	}
}

// The webhook has its own authentication, so the cross-site protection must not block it.
func TestWebhookRouteAcceptsGitHub(t *testing.T) {
	f := newFixture(t)
	f.Webhook = Webhook("s", []sync.Target{{Name: "open-app", Webhook: true}}, func(string) {})
	body := `{"repository":{"full_name":"Rizz404/open-app"}}`
	r := httptest.NewRequest("POST", "/webhooks/github", strings.NewReader(body))
	r.Header.Set("Origin", "https://github.com")
	r.Header.Set("X-GitHub-Event", "push")
	r.Header.Set("X-Hub-Signature-256", sign("s", body))
	w := httptest.NewRecorder()
	f.Server.Handler().ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body)
	}
}
