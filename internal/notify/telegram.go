package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Rizz404/shipwatch/internal/store"
)

type Telegram struct {
	Token, ChatID string
	Base          string
	HTTP          *http.Client
}

func NewTelegram(token, chatID string) *Telegram {
	return &Telegram{Token: token, ChatID: chatID, Base: "https://api.telegram.org", HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// send returns errors that never contain the request URL, because it holds the token.
func (t *Telegram) send(ctx context.Context, text string) error {
	form := url.Values{"chat_id": {t.ChatID}, "text": {text}, "link_preview_options": {`{"is_disabled":true}`}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.Base+"/bot"+t.Token+"/sendMessage", strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("request could not be built")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.HTTP.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("Telegram could not be reached: %w", err)
	}
	defer resp.Body.Close()
	var out struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || !out.OK {
		return fmt.Errorf("Telegram refused the message (%d): %s", resp.StatusCode, out.Description)
	}
	return nil
}

// Deliver sends waiting rows. A failed one waits longer each time, up to an hour.
// A crash between sending and saving can repeat one message, which is better than losing it.
func (t *Telegram) Deliver(ctx context.Context, st *store.Store, now time.Time) error {
	rows, err := st.Waiting(now)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := t.send(ctx, row.Text); err != nil {
			delay := min(time.Duration(1<<min(row.Attempts, 7))*time.Minute, time.Hour)
			if dbErr := st.Delayed(row.Key, now.Add(delay)); dbErr != nil {
				return dbErr
			}
			return err
		}
		if err := st.Sent(row.Key, now); err != nil {
			return err
		}
	}
	return nil
}
