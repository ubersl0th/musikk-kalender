package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ubersl0th/musikk-kalender/assets"
	"github.com/ubersl0th/musikk-kalender/internal/auth"
	"github.com/ubersl0th/musikk-kalender/internal/store"
)

const testID = "dQw4w9WgXcQ"

func newTestServer(t *testing.T, now time.Time) (*httptest.Server, *auth.Auth) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, d := range []int{3, 6, 7, 20} {
		if err := st.UpsertSong(t.Context(), store.Song{Day: d, Title: "Song", YouTubeURL: "https://youtu.be/" + testID, YouTubeID: testID}); err != nil {
			t.Fatal(err)
		}
	}
	a := auth.New("correct-horse", []byte("0123456789abcdef0123456789abcdef"), false, false)
	srv := New(st, a, assets.New(false, ""), func() time.Time { return now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, a
}

func get(t *testing.T, ts *httptest.Server, path string, ds bool) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", ts.URL+path, nil)
	if ds {
		req.Header.Set("Datastar-Request", "true")
	}
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func dec(day int) time.Time {
	oslo, _ := time.LoadLocation("Europe/Oslo")
	return time.Date(2026, time.December, day, 12, 0, 0, 0, oslo)
}

func TestFutureSongsNeverLeak(t *testing.T) {
	ts, _ := newTestServer(t, dec(6))

	_, page := get(t, ts, "/", false)
	if strings.Contains(page, testID) {
		t.Fatal("calendar page must not contain any song data")
	}
	if strings.Count(page, `data-state="locked"`) != 18 {
		t.Fatalf("want 18 locked doors on Dec 6")
	}
	if !strings.Contains(page, `data-state="today"`) {
		t.Fatal("today's door missing")
	}

	for _, p := range []string{"/days/7", "/days/7/reveal", "/days/20/reveal"} {
		_, body := get(t, ts, p, true)
		if strings.Contains(body, testID) {
			t.Fatalf("%s leaked a future song", p)
		}
		if !strings.Contains(body, "Ikke ennå") {
			t.Fatalf("%s should say not yet: %s", p, body)
		}
	}

	_, body := get(t, ts, "/days/6/reveal", true)
	if !strings.Contains(body, testID) {
		t.Fatal("unlocked day should reveal its song")
	}
	_, body = get(t, ts, "/days/6", true)
	if strings.Contains(body, testID) {
		t.Fatal("opening a door (before reveal) should not include the song")
	}
	if !strings.Contains(body, "Drop it") {
		t.Fatal("intro stage missing")
	}
	q := url.Values{"datastar": {`{"opened":[6]}`}}
	_, body = get(t, ts, "/days/6?"+q.Encode(), true)
	if !strings.Contains(body, testID) {
		t.Fatal("previously opened door should render the song directly")
	}

	if code, _ := get(t, ts, "/days/25", true); code != http.StatusNotFound {
		t.Fatalf("day 25: got %d", code)
	}
}

func TestAdminRequiresSession(t *testing.T) {
	ts, _ := newTestServer(t, dec(6))
	client := ts.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	res, err := client.Get(ts.URL + "/admin")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/admin/login" {
		t.Fatalf("got %d %s", res.StatusCode, res.Header.Get("Location"))
	}

	post := func(path, body string, headers map[string]string) (*http.Response, string) {
		req, _ := http.NewRequest("POST", ts.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		return res, string(b)
	}
	ds := map[string]string{"Datastar-Request": "true", "Origin": ts.URL}

	// Missing Datastar header / cross-origin are rejected outright.
	if res, _ := post("/admin/login", `{"password":"correct-horse"}`, map[string]string{"Origin": ts.URL}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("no datastar header: %d", res.StatusCode)
	}
	if res, _ := post("/admin/login", `{"password":"correct-horse"}`, map[string]string{"Datastar-Request": "true", "Origin": "https://evil.example"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross origin: %d", res.StatusCode)
	}

	// Saving without a session redirects to login, and nothing is stored.
	_, body := post("/admin/days/8", `{"title":"x","url":"https://youtu.be/`+testID+`"}`, ds)
	if !strings.Contains(body, "/admin/login") {
		t.Fatalf("unauthenticated save should redirect: %s", body)
	}

	_, body = post("/admin/login", `{"password":"wrong"}`, ds)
	if !strings.Contains(body, "Feil passord") {
		t.Fatalf("wrong password: %s", body)
	}
	res, _ = post("/admin/login", `{"password":"correct-horse"}`, ds)
	var session *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == auth.CookieName {
			session = c
		}
	}
	if session == nil || !session.HttpOnly || session.SameSite != http.SameSiteStrictMode {
		t.Fatalf("bad session cookie: %+v", session)
	}

	req, _ := http.NewRequest("POST", ts.URL+"/admin/days/8", strings.NewReader(`{"title":"Ny","url":"https://youtu.be/`+testID+`"}`))
	req.Header.Set("Datastar-Request", "true")
	req.Header.Set("Origin", ts.URL)
	req.AddCookie(session)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(b), "Lagret") {
		t.Fatalf("authenticated save failed: %s", b)
	}
}

func TestHSTSOnlyOverHTTPS(t *testing.T) {
	ts, _ := newTestServer(t, dec(6))
	req, _ := http.NewRequest("GET", ts.URL+"/healthz", nil)
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("Strict-Transport-Security") != "" {
		t.Fatal("HSTS must not be sent over plain http")
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	res, err = ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("Strict-Transport-Security") == "" {
		t.Fatal("HSTS missing behind HTTPS proxy")
	}
}
