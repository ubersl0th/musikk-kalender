package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestStoreCRUD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	if _, err := s.GetSong(ctx, 3); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	song := Song{Day: 3, Title: "Windowlicker", Artist: "Aphex Twin", YouTubeURL: "https://youtu.be/5ZT3gTu4Sjw", YouTubeID: "5ZT3gTu4Sjw"}
	if err := s.UpsertSong(ctx, song); err != nil {
		t.Fatal(err)
	}
	song.Title = "Windowlicker (edit)"
	if err := s.UpsertSong(ctx, song); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSong(ctx, 3)
	if err != nil || got.Title != "Windowlicker (edit)" || got.UpdatedAt.IsZero() {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := s.UpsertSong(ctx, Song{Day: 25, Title: "x", YouTubeURL: "x", YouTubeID: "x"}); err == nil {
		t.Fatal("day 25 should violate CHECK constraint")
	}
	all, err := s.ListSongs(ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("list: %v %v", all, err)
	}
	if err := s.ClearSong(ctx, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSong(ctx, 3); !errors.Is(err, ErrNotFound) {
		t.Fatal("song should be cleared")
	}
	s.Close()

	// Reopening must not re-run migrations.
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s2.Close()
}
