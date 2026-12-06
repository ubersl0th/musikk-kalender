// Package store persists songs in SQLite.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Song struct {
	Day        int
	Title      string
	Artist     string
	YouTubeURL string
	YouTubeID  string
	Note       string
	UpdatedAt  time.Time
}

var ErrNotFound = errors.New("not found")

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // single writer keeps SQLite happy; traffic is tiny
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL)`); err != nil {
		return err
	}
	var current int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&current); err != nil {
		return err
	}
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		name := strings.TrimPrefix(f, "migrations/")
		v, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("bad migration name %s", name)
		}
		if v <= current {
			continue
		}
		body, err := migrations.ReadFile(f)
		if err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("%s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_version (version) VALUES (?)`, v); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

const cols = `day, title, artist, youtube_url, youtube_id, note, updated_at`

func scan(row interface{ Scan(...any) error }) (Song, error) {
	var s Song
	var updated string
	if err := row.Scan(&s.Day, &s.Title, &s.Artist, &s.YouTubeURL, &s.YouTubeID, &s.Note, &updated); err != nil {
		return s, err
	}
	s.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return s, nil
}

// ListSongs returns all songs keyed by day.
func (s *Store) ListSongs(ctx context.Context) (map[int]Song, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cols+` FROM songs ORDER BY day`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]Song{}
	for rows.Next() {
		song, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out[song.Day] = song
	}
	return out, rows.Err()
}

func (s *Store) GetSong(ctx context.Context, day int) (Song, error) {
	song, err := scan(s.db.QueryRowContext(ctx, `SELECT `+cols+` FROM songs WHERE day = ?`, day))
	if errors.Is(err, sql.ErrNoRows) {
		return song, ErrNotFound
	}
	return song, err
}

func (s *Store) UpsertSong(ctx context.Context, song Song) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO songs (`+cols+`) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(day) DO UPDATE SET
			title = excluded.title, artist = excluded.artist,
			youtube_url = excluded.youtube_url, youtube_id = excluded.youtube_id,
			note = excluded.note, updated_at = excluded.updated_at`,
		song.Day, song.Title, song.Artist, song.YouTubeURL, song.YouTubeID, song.Note,
		time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) ClearSong(ctx context.Context, day int) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM songs WHERE day = ?`, day)
	return err
}

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
