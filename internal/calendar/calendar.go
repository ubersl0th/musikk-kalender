// Package calendar holds the advent-calendar rules: which days are unlocked
// and how YouTube links are parsed.
package calendar

import (
	"errors"
	"math/rand/v2"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const Days = 24

// UnlockedThrough returns the highest unlocked day (0 = none). now must
// already be in the calendar's timezone.
func UnlockedThrough(now time.Time) int {
	if now.Month() != time.December {
		return 0
	}
	return min(now.Day(), Days)
}

// IsUnlocked reports whether day may be shown to the public at now.
func IsUnlocked(day int, now time.Time) bool {
	return day >= 1 && day <= UnlockedThrough(now)
}

// DoorOrder returns days 1..24 in a fixed shuffled order, like a real
// advent calendar. The seed is constant so every visitor sees the same layout.
func DoorOrder() []int {
	days := make([]int, Days)
	for i := range days {
		days[i] = i + 1
	}
	r := rand.New(rand.NewPCG(2412, 1224))
	r.Shuffle(len(days), func(i, j int) { days[i], days[j] = days[j], days[i] })
	return days
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

var ErrInvalidYouTubeURL = errors.New("ugyldig YouTube-lenke")

// ParseYouTubeID extracts the 11-char video ID from common YouTube URL forms.
func ParseYouTubeID(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if idRe.MatchString(raw) {
		return raw, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", ErrInvalidYouTubeURL
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")

	var id string
	switch host {
	case "youtu.be":
		id = strings.Split(strings.Trim(u.Path, "/"), "/")[0]
	case "youtube.com", "music.youtube.com", "youtube-nocookie.com":
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		switch {
		case parts[0] == "watch":
			id = u.Query().Get("v")
		case len(parts) >= 2 && (parts[0] == "shorts" || parts[0] == "embed" || parts[0] == "live" || parts[0] == "v"):
			id = parts[1]
		}
	}
	if !idRe.MatchString(id) {
		return "", ErrInvalidYouTubeURL
	}
	return id, nil
}
