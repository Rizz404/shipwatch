package web

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionTTL  = 12 * time.Hour
	maxFails    = 5
	lockoutTime = 15 * time.Minute
	cookieName  = "__Host-shipwatch"
	totpPeriod  = 30
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret returns a new base32 secret for an authenticator app.
func NewTOTPSecret() string {
	b := make([]byte, 20)
	rand.Read(b)
	return base32NoPad.EncodeToString(b)
}

func decodeSecret(secret string) ([]byte, error) {
	return base32NoPad.DecodeString(strings.TrimRight(strings.ToUpper(strings.TrimSpace(secret)), "="))
}

// totpCode is RFC 6238 with SHA-1, 30 seconds and 6 digits, as authenticator apps expect.
func totpCode(key []byte, step int64) string {
	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, uint64(step))
	sum := mac.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&0x0f:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

type session struct {
	csrf    string
	expires time.Time
}

type failures struct {
	n     int
	until time.Time
}

// Auth holds the single owner's login.
// shortcut: sessions and failure counters live in memory, so a restart signs the owner out;
// persist them if releases ever make that annoying.
type Auth struct {
	hash, key []byte
	now       func() time.Time

	mu       sync.Mutex
	sessions map[string]session
	fails    map[string]failures
	lastStep int64 // a one-time code works once
}

// NewAuth returns nil, which turns login off, unless both secrets are given.
func NewAuth(passwordHash, totpSecret string, now func() time.Time) (*Auth, error) {
	if passwordHash == "" || totpSecret == "" {
		return nil, nil
	}
	if _, err := bcrypt.Cost([]byte(passwordHash)); err != nil {
		return nil, fmt.Errorf("SHIPWATCH_ADMIN_HASH is not a bcrypt hash")
	}
	key, err := decodeSecret(totpSecret)
	if err != nil || len(key) < 10 {
		return nil, fmt.Errorf("SHIPWATCH_TOTP_SECRET is not a usable base32 secret")
	}
	return &Auth{hash: []byte(passwordHash), key: key, now: now, sessions: map[string]session{}, fails: map[string]failures{}}, nil
}

func randHex() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// login returns a new session token, or "" and whether the address is locked.
func (a *Auth) login(ip, password, code string) (token string, locked bool) {
	now := a.now()
	// The attempt is counted before it is checked, so parallel guesses cannot pass the limit.
	a.mu.Lock()
	for k, f := range a.fails {
		if now.After(f.until) {
			delete(a.fails, k)
		}
	}
	f := a.fails[ip]
	if f.n >= maxFails {
		a.mu.Unlock()
		return "", true
	}
	a.fails[ip] = failures{f.n + 1, now.Add(lockoutTime)}
	a.mu.Unlock()

	if bcrypt.CompareHashAndPassword(a.hash, []byte(password)) != nil {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	code = strings.TrimSpace(code)
	step := int64(0)
	for _, d := range []int64{0, -1, 1} {
		s := now.Unix()/totpPeriod + d
		if subtle.ConstantTimeCompare([]byte(totpCode(a.key, s)), []byte(code)) == 1 {
			step = s
		}
	}
	if step == 0 || step <= a.lastStep {
		return "", false
	}
	a.lastStep = step
	delete(a.fails, ip)
	for k, s := range a.sessions {
		if now.After(s.expires) {
			delete(a.sessions, k)
		}
	}
	token = randHex()
	a.sessions[token] = session{csrf: randHex(), expires: now.Add(sessionTTL)}
	return token, false
}

func (a *Auth) session(r *http.Request) (token string, s session, ok bool) {
	if a == nil {
		return "", session{}, false
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return "", session{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok = a.sessions[c.Value]
	if !ok || a.now().After(s.expires) {
		delete(a.sessions, c.Value)
		return "", session{}, false
	}
	return c.Value, s, true
}

func (a *Auth) end(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, token)
}

func cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
}

// clientIP honors X-Real-IP only when the direct peer is one of our own proxies.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	for _, p := range trusted {
		if p.Contains(peer) {
			if ip, err := netip.ParseAddr(r.Header.Get("X-Real-IP")); err == nil {
				return ip.String()
			}
			break
		}
	}
	return peer.String()
}
