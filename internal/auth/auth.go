// Package auth implements the single-password admin login: a constant-time
// password check, an HMAC-signed session cookie and a tiny login rate limiter.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	CookieName = "mk_admin"
	CookiePath = "/admin"
	SessionTTL = 7 * 24 * time.Hour
)

type Auth struct {
	password []byte
	secret   []byte
	secure   bool
	// trustProxy makes the rate limiter key on X-Forwarded-For (only safe
	// behind a reverse proxy that overwrites that header).
	trustProxy bool
	now        func() time.Time
	limiter    *limiter
}

func New(password string, secret []byte, secure, trustProxy bool) *Auth {
	return &Auth{
		trustProxy: trustProxy,
		password:   []byte(password),
		secret:     secret,
		secure:     secure,
		now:        time.Now,
		limiter:    &limiter{hits: map[string][]time.Time{}, max: 5, window: 10 * time.Minute},
	}
}

// CheckPassword compares in constant time (hashing first so length is not leaked).
func (a *Auth) CheckPassword(pw string) bool {
	got := sha256.Sum256([]byte(pw))
	want := sha256.Sum256(a.password)
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

// Allow reports whether this client may attempt another login.
func (a *Auth) Allow(r *http.Request) bool { return a.limiter.allow(a.clientIP(r), a.now()) }

// Reset clears failed attempts after a successful login.
func (a *Auth) Reset(r *http.Request) { a.limiter.reset(a.clientIP(r)) }

// SetSession writes a signed session cookie.
func (a *Auth) SetSession(w http.ResponseWriter) {
	exp := a.now().Add(SessionTTL).Unix()
	payload := "admin." + strconv.FormatInt(exp, 10)
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    payload + "." + a.sign(payload),
		Path:     CookiePath,
		MaxAge:   int(SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (a *Auth) ClearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: CookiePath, MaxAge: -1,
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode,
	})
}

// Valid reports whether the request carries an unexpired, correctly signed session.
func (a *Auth) Valid(r *http.Request) bool {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return false
	}
	i := strings.LastIndexByte(c.Value, '.')
	if i < 0 {
		return false
	}
	payload, sig := c.Value[:i], c.Value[i+1:]
	if !hmac.Equal([]byte(sig), []byte(a.sign(payload))) {
		return false
	}
	parts := strings.Split(payload, ".")
	if len(parts) != 2 || parts[0] != "admin" {
		return false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	return err == nil && a.now().Unix() < exp
}

func (a *Auth) sign(payload string) string {
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *Auth) clientIP(r *http.Request) string {
	if a.trustProxy {
		// Fly.io's proxy sets Fly-Client-IP itself, so clients can't spoof it.
		if ip := r.Header.Get("Fly-Client-IP"); ip != "" {
			return ip
		}
		// Otherwise use the right-most X-Forwarded-For hop: the one appended by
		// our own proxy. Left-most entries are client-controlled.
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

type limiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	max    int
	window time.Duration
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	recent := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.max {
		l.hits[key] = recent
		return false
	}
	l.hits[key] = append(recent, now)
	return true
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}
