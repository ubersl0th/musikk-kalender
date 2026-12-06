package web

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/starfederation/datastar-go/datastar"

	"github.com/ubersl0th/musikk-kalender/internal/calendar"
	"github.com/ubersl0th/musikk-kalender/internal/store"
	"github.com/ubersl0th/musikk-kalender/ui"
)

var weekdays = [...]string{"søndag", "mandag", "tirsdag", "onsdag", "torsdag", "fredag", "lørdag"}

// dateLabel formats a calendar day, e.g. "søndag 06.12".
func dateLabel(day int, now time.Time) string {
	d := time.Date(now.Year(), time.December, day, 0, 0, 0, 0, now.Location())
	return fmt.Sprintf("%s %02d.12", weekdays[d.Weekday()], day)
}

// daysUntil returns whole days from now until the given December day opens.
func daysUntil(day int, now time.Time) int {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	target := time.Date(now.Year(), time.December, day, 0, 0, 0, 0, now.Location())
	return int(target.Sub(today).Hours()/24 + 0.5)
}

func (s *Server) calendarPage(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	unlocked := calendar.UnlockedThrough(now)

	var doors []ui.Door
	for _, d := range calendar.DoorOrder() {
		door := ui.Door{Day: d, Big: d == calendar.Days, Span: doorSpan(d)}
		switch {
		case d > unlocked:
			door.State = ui.DoorLocked
			door.DaysUntil = daysUntil(d, now)
		case d == unlocked && now.Month() == time.December && now.Day() == d:
			door.State = ui.DoorToday
		default:
			door.State = ui.DoorUnlocked
		}
		doors = append(doors, door)
	}

	v := ui.CalendarView{
		Head:      s.head(fmt.Sprintf("Musikk-kalender %d", now.Year()), "En ny låt hver dag fra 1. til 24. desember. Åpne dagens luke!"),
		Year:      now.Year(),
		Today:     unlocked,
		DateLabel: fmt.Sprintf("%s %02d.%02d.%d", weekdays[now.Weekday()], now.Day(), now.Month(), now.Year()),
		Doors:     doors,
	}
	noCache(w)
	if err := ui.CalendarPage(v).Render(r.Context(), w); err != nil {
		s.log.Error("render calendar", "err", err)
	}
}

type doorSignals struct {
	Opened []int `json:"opened"`
}

// openDoor answers a click on a door: it opens the dialog with either the
// "drop it" stage, the already-revealed song, or a locked/coming-soon notice.
func (s *Server) openDoor(w http.ResponseWriter, r *http.Request) {
	day, ok := dayParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var sig doorSignals
	_ = datastar.ReadSignals(r, &sig) // optional; a bad payload just means "not opened before"

	now := s.now()
	label := dateLabel(day, now)
	sse := datastar.NewSSE(w, r)

	if !calendar.IsUnlocked(day, now) {
		s.patch(sse, ui.SongLocked(day, label, daysUntil(day, now)))
		sse.MarshalAndPatchSignals(map[string]any{"song": map[string]any{"open": true}})
		return
	}

	song, err := s.store.GetSong(r.Context(), day)
	hasSong := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.log.Error("get song", "day", day, "err", err)
	}

	var prefill *ui.Song
	if hasSong && slices.Contains(sig.Opened, day) {
		v := publicSong(song)
		prefill = &v
	}
	s.patch(sse, ui.SongIntro(day, label, hasSong, prefill))
	sse.MarshalAndPatchSignals(map[string]any{
		"revealing": false,
		"revealed":  prefill != nil,
		"song":      map[string]any{"open": true},
	})
}

// revealDoor sends the song itself. This is the only public endpoint that
// returns song data, and it refuses future days.
func (s *Server) revealDoor(w http.ResponseWriter, r *http.Request) {
	day, ok := dayParam(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	now := s.now()
	sse := datastar.NewSSE(w, r)

	if !calendar.IsUnlocked(day, now) {
		s.patch(sse, ui.SongLocked(day, dateLabel(day, now), daysUntil(day, now)))
		sse.MarshalAndPatchSignals(map[string]any{"revealing": false})
		return
	}
	song, err := s.store.GetSong(r.Context(), day)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Error("get song", "day", day, "err", err)
		}
		s.patch(sse, ui.SongIntro(day, dateLabel(day, now), false, nil))
		sse.MarshalAndPatchSignals(map[string]any{"revealing": false})
		return
	}
	if err := sse.PatchElementTempl(ui.SongCard(publicSong(song), true),
		datastar.WithSelectorID("song-reveal"), datastar.WithModeInner()); err != nil {
		s.log.Warn("patch song", "err", err)
	}
}

func publicSong(s store.Song) ui.Song {
	return ui.Song{Day: s.Day, Title: s.Title, Artist: s.Artist, YouTubeID: s.YouTubeID, Note: s.Note}
}

func (s *Server) patch(sse *datastar.ServerSentEventGenerator, c datastar.TemplComponent, opts ...datastar.PatchElementOption) {
	if err := sse.PatchElementTempl(c, opts...); err != nil {
		s.log.Warn("patch", "err", err)
	}
}

// doorSpan gives door 24 a 2x2 tile and widens a few doors at larger
// breakpoints so the grid always ends on a full row:
// cells = 27 + number of wide doors. 3 cols: 27; 4 cols: 1 wide = 28;
// 6 cols: 3 wide = 30. (sm: classes also apply at lg.)
func doorSpan(day int) string {
	switch day {
	case calendar.Days:
		return "col-span-2 row-span-2"
	case 12:
		return "sm:col-span-2"
	case 3, 9:
		return "lg:col-span-2"
	}
	return ""
}
