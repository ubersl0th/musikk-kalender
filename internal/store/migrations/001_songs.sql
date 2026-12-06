CREATE TABLE songs (
  day         INTEGER PRIMARY KEY CHECK (day BETWEEN 1 AND 24),
  title       TEXT NOT NULL,
  artist      TEXT NOT NULL DEFAULT '',
  youtube_url TEXT NOT NULL,
  youtube_id  TEXT NOT NULL,
  note        TEXT NOT NULL DEFAULT '',
  updated_at  TEXT NOT NULL
);
