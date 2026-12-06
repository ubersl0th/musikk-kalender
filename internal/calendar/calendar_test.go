package calendar

import (
	"slices"
	"testing"
	"time"
)

func TestUnlockedThrough(t *testing.T) {
	oslo, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		t.Fatal(err)
	}
	at := func(m time.Month, d, h, min int) time.Time {
		return time.Date(2026, m, d, h, min, 0, 0, oslo)
	}
	tests := []struct {
		name string
		now  time.Time
		want int
	}{
		{"nov 30", at(time.November, 30, 23, 59), 0},
		{"dec 1 midnight", at(time.December, 1, 0, 0), 1},
		{"dec 6 late", at(time.December, 6, 23, 59), 6},
		{"dec 7 midnight", at(time.December, 7, 0, 0), 7},
		{"dec 24", at(time.December, 24, 12, 0), 24},
		{"dec 31", at(time.December, 31, 12, 0), 24},
		{"jan 1", time.Date(2027, time.January, 1, 0, 0, 0, 0, oslo), 0},
	}
	for _, tt := range tests {
		if got := UnlockedThrough(tt.now); got != tt.want {
			t.Errorf("%s: got %d want %d", tt.name, got, tt.want)
		}
	}
	now := at(time.December, 6, 12, 0)
	for day, want := range map[int]bool{0: false, 1: true, 6: true, 7: false, 25: false} {
		if IsUnlocked(day, now) != want {
			t.Errorf("IsUnlocked(%d) != %v", day, want)
		}
	}
}

func TestDoorOrder(t *testing.T) {
	a, b := DoorOrder(), DoorOrder()
	if !slices.Equal(a, b) {
		t.Fatal("door order not stable")
	}
	s := slices.Clone(a)
	slices.Sort(s)
	for i, d := range s {
		if d != i+1 {
			t.Fatalf("door order not a permutation of 1..24: %v", a)
		}
	}
}

func TestParseYouTubeID(t *testing.T) {
	const id = "dQw4w9WgXcQ"
	ok := []string{
		id,
		"https://www.youtube.com/watch?v=" + id,
		"https://youtube.com/watch?v=" + id + "&t=42s&list=abc",
		"youtube.com/watch?v=" + id,
		"https://m.youtube.com/watch?v=" + id,
		"https://youtu.be/" + id,
		"https://youtu.be/" + id + "?si=xyz",
		"https://www.youtube.com/shorts/" + id,
		"https://www.youtube.com/embed/" + id,
		"https://www.youtube-nocookie.com/embed/" + id,
		"https://music.youtube.com/watch?v=" + id,
		"  https://youtu.be/" + id + "  ",
	}
	for _, in := range ok {
		got, err := ParseYouTubeID(in)
		if err != nil || got != id {
			t.Errorf("ParseYouTubeID(%q) = %q, %v", in, got, err)
		}
	}
	bad := []string{"", "hello", "https://vimeo.com/123", "https://youtube.com/watch?v=short", "https://evil.com/watch?v=" + id, "javascript:alert(1)"}
	for _, in := range bad {
		if _, err := ParseYouTubeID(in); err == nil {
			t.Errorf("ParseYouTubeID(%q) should fail", in)
		}
	}
}
