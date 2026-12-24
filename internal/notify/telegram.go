package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Rizz404/shipwatch/internal/store"
)

type Telegram struct {
	Token, ChatID string
	Base          string
	HTTP          *http.Client
}

// Message is one Telegram message: HTML text with link buttons below it.
type Message struct {
	Text    string   `json:"text"`
	Buttons []Button `json:"buttons"`
}

type Button struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// Command is one entry of the menu Telegram suggests after "/".
type Command struct {
	Name string `json:"command"`
	Help string `json:"description"`
}

var Commands = []Command{
	{"status", "What needs attention now"},
	{"prs", "Open pull requests"},
	{"alerts", "Open security alerts"},
}

// Escape makes outside text safe inside an HTML message.
func Escape(s string) string { return html.EscapeString(s) }

const (
	sendTimeout = 20 * time.Second
	pollSeconds = 50
)

func NewTelegram(token, chatID string) *Telegram {
	return &Telegram{Token: token, ChatID: chatID, Base: "https://api.telegram.org", HTTP: &http.Client{Timeout: (pollSeconds + 20) * time.Second}}
}

// call returns errors that never contain the request URL, because it holds the token.
func (t *Telegram) call(ctx context.Context, method string, form url.Values, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.Base+"/bot"+t.Token+"/"+method, strings.NewReader(form.Encode()))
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
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || !out.OK {
		return fmt.Errorf("Telegram refused %s (%d): %s", method, resp.StatusCode, out.Description)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(out.Result, result)
}

func (t *Telegram) send(ctx context.Context, m Message) error {
	form := url.Values{"chat_id": {t.ChatID}, "text": {m.Text}, "parse_mode": {"HTML"}, "link_preview_options": {`{"is_disabled":true}`}}
	if len(m.Buttons) > 0 {
		keys, err := json.Marshal(map[string]any{"inline_keyboard": [][]Button{m.Buttons}})
		if err != nil {
			return err
		}
		form.Set("reply_markup", string(keys))
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	return t.call(ctx, "sendMessage", form, nil)
}

// stored reads an outbox row. A row written before messages had formatting is plain text.
func stored(text string) Message {
	var m Message
	if json.Unmarshal([]byte(text), &m) != nil || m.Text == "" {
		return Message{Text: Escape(text)}
	}
	return m
}

// Deliver sends waiting rows. A failed one waits longer each time, up to an hour.
// A crash between sending and saving can repeat one message, which is better than losing it.
func (t *Telegram) Deliver(ctx context.Context, st *store.Store, now time.Time) error {
	rows, err := st.Waiting(now)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := t.send(ctx, stored(row.Text)); err != nil {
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

type update struct {
	ID      int64 `json:"update_id"`
	Message struct {
		Text string `json:"text"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	} `json:"message"`
}

// poll waits for new messages and answers those from the owner's chat. Others get nothing.
func (t *Telegram) poll(ctx context.Context, offset int64, answer func(command string) (Message, error)) (int64, error) {
	var updates []update
	form := url.Values{"offset": {strconv.FormatInt(offset, 10)}, "timeout": {strconv.Itoa(pollSeconds)}, "allowed_updates": {`["message"]`}}
	if err := t.call(ctx, "getUpdates", form, &updates); err != nil {
		return offset, err
	}
	for _, u := range updates {
		offset = u.ID + 1 // a failed reply is not repeated; the owner can ask again
		fields := strings.Fields(u.Message.Text)
		if strconv.FormatInt(u.Message.Chat.ID, 10) != t.ChatID || len(fields) == 0 {
			continue
		}
		command, _, _ := strings.Cut(strings.TrimPrefix(fields[0], "/"), "@")
		m, err := answer(command)
		if err != nil {
			return offset, err
		}
		if err := t.send(ctx, m); err != nil {
			return offset, err
		}
	}
	return offset, nil
}

// Listen registers the command menu for the owner's chat and answers commands until ctx ends.
func (t *Telegram) Listen(ctx context.Context, answer func(command string) (Message, error), logf func(string, ...any)) {
	commands, _ := json.Marshal(Commands)
	scope, _ := json.Marshal(map[string]string{"type": "chat", "chat_id": t.ChatID})
	registered := false
	var offset int64
	for ctx.Err() == nil {
		var err error
		if !registered {
			err = t.call(ctx, "setMyCommands", url.Values{"commands": {string(commands)}, "scope": {string(scope)}}, nil)
			registered = err == nil
		}
		if err == nil {
			offset, err = t.poll(ctx, offset, answer)
		}
		if err != nil && ctx.Err() == nil {
			logf("telegram: %v", err)
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
		}
	}
}
