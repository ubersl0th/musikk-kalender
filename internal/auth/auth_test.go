package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionRoundTrip(t *testing.T) {
	a := New("hunter22hunter", []byte("0123456789abcdef0123456789abcdef"), true, false)
	if !a.CheckPassword("hunter22hunter") || a.CheckPassword("nope") {
		t.Fatal("password check broken")
	}

	rec := httptest.NewRecorder()
	a.SetSession(rec)
	cookie := rec.Result().Cookies()[0]

	req := httptest.NewRequest("GET", "/admin", nil)
	req.AddCookie(cookie)
	if !a.Valid(req) {
		t.Fatal("fresh session should be valid")
	}

	tampered := httptest.NewRequest("GET", "/admin", nil)
	tampered.AddCookie(&http.Cookie{Name: CookieName, Value: "admin.9999999999." + "forged"})
	if a.Valid(tampered) {
		t.Fatal("forged session accepted")
	}

	other := New("hunter22hunter", []byte("ffffffffffffffffffffffffffffffff"), true, false)
	if other.Valid(req) {
		t.Fatal("session signed with another secret accepted")
	}

	a.now = func() time.Time { return time.Now().Add(SessionTTL + time.Minute) }
	if a.Valid(req) {
		t.Fatal("expired session accepted")
	}
}

func TestRateLimit(t *testing.T) {
	a := New("x", []byte("s"), true, false)
	req := httptest.NewRequest("POST", "/admin/login", nil)
	for i := range 5 {
		if !a.Allow(req) {
			t.Fatalf("attempt %d should be allowed", i)
		}
	}
	if a.Allow(req) {
		t.Fatal("6th attempt should be blocked")
	}
	a.Reset(req)
	if !a.Allow(req) {
		t.Fatal("reset should clear")
	}
}

func TestClientIPBehindProxy(t *testing.T) {
	r := httptest.NewRequest("POST", "/admin/login", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 1.2.3.4")

	if got := New("x", []byte("s"), true, false).clientIP(r); got != "10.0.0.1" {
		t.Fatalf("untrusted proxy should use RemoteAddr, got %s", got)
	}
	a := New("x", []byte("s"), true, true)
	if got := a.clientIP(r); got != "1.2.3.4" {
		t.Fatalf("want right-most XFF hop, got %s", got)
	}
	r.Header.Set("Fly-Client-IP", "9.9.9.9")
	if got := a.clientIP(r); got != "9.9.9.9" {
		t.Fatalf("want Fly-Client-IP, got %s", got)
	}
}
