package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/starfederation/datastar-go/datastar"

	"github.com/ubersl0th/musikk-kalender/internal/calendar"
	"github.com/ubersl0th/musikk-kalender/internal/store"
	"github.com/ubersl0th/musikk-kalender/ui/admin"
)

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.auth.Valid(r) {
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Datastar-Request") == "true" {
			// Datastar only processes SSE on 2xx, so redirect via the stream.
			redirect(datastar.NewSSE(w, r), "/admin/login")
			return
		}
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
	})
}

// redirect navigates the browser via the _redirect signal (see ui/admin shell).
// datastar's sse.Redirect injects an inline <script>, which our CSP blocks.
func redirect(sse *datastar.ServerSentEventGenerator, url string) {
	sse.MarshalAndPatchSignals(map[string]any{"_redirect": url})
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if s.auth.Valid(r) {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}
	h := s.head("Logg inn · Musikk-kalender", "")
	h.Robots = "noindex"
	w.Header().Set("Cache-Control", "no-store")
	admin.Login(h).Render(r.Context(), w)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var sig struct {
		Password string `json:"password"`
	}
	if err := datastar.ReadSignals(r, &sig); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !s.auth.Allow(r) {
		datastar.NewSSE(w, r).MarshalAndPatchSignals(map[string]any{
			"password": "", "error": "For mange forsøk. Vent litt og prøv igjen.",
		})
		return
	}
	if !s.auth.CheckPassword(sig.Password) {
		s.log.Warn("failed admin login", "remote", r.RemoteAddr)
		datastar.NewSSE(w, r).MarshalAndPatchSignals(map[string]any{
			"password": "", "error": "Feil passord.",
		})
		return
	}
	s.auth.Reset(r)
	s.auth.SetSession(w) // must happen before the SSE stream starts
	redirect(datastar.NewSSE(w, r), "/admin")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearSession(w)
	redirect(datastar.NewSSE(w, r), "/admin/login")
}

func (s *Server) status(day int, has bool) admin.Status {
	switch {
	case !has:
		return admin.StatusEmpty
	case calendar.IsUnlocked(day, s.now()):
		return admin.StatusLive
	default:
		return admin.StatusScheduled
	}
}

func (s *Server) adminOverview(w http.ResponseWriter, r *http.Request) {
	songs, err := s.store.ListSongs(r.Context())
	if err != nil {
		s.log.Error("list songs", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	rows := make([]admin.DayRow, 0, calendar.Days)
	for d := 1; d <= calendar.Days; d++ {
		song, ok := songs[d]
		rows = append(rows, admin.DayRow{
			Day: d, Status: s.status(d, ok),
			Title: song.Title, Artist: song.Artist, YouTubeID: song.YouTubeID,
		})
	}
	h := s.head("Admin · Musikk-kalender", "")
	h.Robots = "noindex"
	admin.Overview(h, rows, calendar.UnlockedThrough(s.now())).Render(r.Context(), w)
}

type songForm struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	URL    string `json:"url"`
	Note   string `json:"note"`
	Msg    string `json:"msg"`
	OK     bool   `json:"ok"`
}

func (s *Server) adminEdit(w http.ResponseWriter, r *http.Request) {
	day, ok := dayParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	song, err := s.store.GetSong(r.Context(), day)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.log.Error("get song", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	has := err == nil
	signals, _ := json.Marshal(songForm{Title: song.Title, Artist: song.Artist, URL: song.YouTubeURL, Note: song.Note})

	h := s.head(fmt.Sprintf("Luke %d · Admin", day), "")
	h.Robots = "noindex"
	admin.Edit(h, admin.DayForm{
		Day:       day,
		Status:    s.status(day, has),
		Signals:   string(signals),
		YouTubeID: song.YouTubeID,
		PublishAt: fmt.Sprintf("%s kl. 00:00", dateLabel(day, s.now())),
	}).Render(r.Context(), w)
}

const (
	maxTitle = 200
	maxNote  = 1000
)

func (s *Server) adminSave(w http.ResponseWriter, r *http.Request) {
	day, ok := dayParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var f songForm
	if err := datastar.ReadSignals(r, &f); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	f.Title, f.Artist, f.URL, f.Note = strings.TrimSpace(f.Title), strings.TrimSpace(f.Artist), strings.TrimSpace(f.URL), strings.TrimSpace(f.Note)

	sse := datastar.NewSSE(w, r)
	fail := func(msg string) {
		sse.MarshalAndPatchSignals(map[string]any{"msg": msg, "ok": false})
	}
	id, err := calendar.ParseYouTubeID(f.URL)
	switch {
	case f.Title == "":
		fail("Tittel mangler.")
		return
	case utf8.RuneCountInString(f.Title) > maxTitle || utf8.RuneCountInString(f.Artist) > maxTitle:
		fail("Tittel/artist er for lang.")
		return
	case utf8.RuneCountInString(f.Note) > maxNote:
		fail(fmt.Sprintf("Notatet kan maks være %d tegn.", maxNote))
		return
	case err != nil:
		fail("Det ser ikke ut som en gyldig YouTube-lenke.")
		return
	}

	err = s.store.UpsertSong(r.Context(), store.Song{
		Day: day, Title: f.Title, Artist: f.Artist, YouTubeURL: f.URL, YouTubeID: id, Note: f.Note,
	})
	if err != nil {
		s.log.Error("save song", "day", day, "err", err)
		fail("Kunne ikke lagre. Prøv igjen.")
		return
	}
	s.log.Info("song saved", "day", day)
	s.patch(sse, admin.Preview(id, ""))
	sse.MarshalAndPatchSignals(map[string]any{
		"title": f.Title, "artist": f.Artist, "url": f.URL, "note": f.Note,
		"msg": "Lagret ✓", "ok": true,
	})
}

func (s *Server) adminClear(w http.ResponseWriter, r *http.Request) {
	day, ok := dayParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.store.ClearSong(r.Context(), day); err != nil {
		s.log.Error("clear song", "day", day, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.log.Info("song cleared", "day", day)
	redirect(datastar.NewSSE(w, r), fmt.Sprintf("/admin/days/%d", day))
}

func (s *Server) adminPreview(w http.ResponseWriter, r *http.Request) {
	var f songForm
	if err := datastar.ReadSignals(r, &f); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	sse := datastar.NewSSE(w, r)
	if strings.TrimSpace(f.URL) == "" {
		s.patch(sse, admin.Preview("", ""))
		return
	}
	id, err := calendar.ParseYouTubeID(f.URL)
	if err != nil {
		s.patch(sse, admin.Preview("", "Fant ingen video-ID i lenken."))
		return
	}
	s.patch(sse, admin.Preview(id, ""))
}
