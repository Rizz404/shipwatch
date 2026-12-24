package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/Rizz404/shipwatch/internal/sync"
)

// Real deliveries are far smaller. The body is read before the signature is known, so
// this also bounds what a stranger can make the server hold; polling covers a larger one.
const maxWebhookBody = 5 << 20

// Webhook only marks a repository for refresh. The payload is never stored: sync reads
// the current state from the API, so a lost or repeated delivery cannot make it wrong.
func Webhook(secret string, targets []sync.Target, refresh func(string)) http.Handler {
	known := map[string]string{}
	for _, t := range targets {
		if t.Webhook {
			known[strings.ToLower(sync.Account+"/"+t.Name)] = t.Name
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
		if err != nil {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(want), []byte(r.Header.Get("X-Hub-Signature-256"))) {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}
		event := r.Header.Get("X-GitHub-Event")
		if event == "ping" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if event != "push" && event != "pull_request" && event != "workflow_run" && event != "workflow_job" {
			http.Error(w, "event not used", http.StatusBadRequest)
			return
		}
		var payload struct {
			Repository struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			http.Error(w, "not JSON", http.StatusBadRequest)
			return
		}
		name, ok := known[strings.ToLower(payload.Repository.FullName)]
		if !ok {
			http.Error(w, "repository not configured", http.StatusNotFound)
			return
		}
		refresh(name)
		w.WriteHeader(http.StatusAccepted)
	})
}
