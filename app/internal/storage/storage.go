package storage

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type HistoryRecord struct {
	SeriesID  string `json:"seriesId"`
	VideoID   string `json:"videoId"`
	Title     string `json:"title"`
	Cover     string `json:"cover"`
	Position  int    `json:"position"`
	Duration  int    `json:"duration"`
	UpdatedAt int64  `json:"updatedAt"`
}

func Open(dataDir string) (*Store, error) {
	path := filepath.Join(dataDir, "xl-duanju.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;`); err != nil {
		return nil, err
	}
	schema := `
CREATE TABLE IF NOT EXISTS history (
  series_id TEXT NOT NULL,
  video_id TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  cover TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL DEFAULT 0,
  duration INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (series_id, video_id)
);
CREATE INDEX IF NOT EXISTS idx_history_updated ON history(updated_at DESC);
CREATE TABLE IF NOT EXISTS favorites (
  series_id TEXT PRIMARY KEY,
  title TEXT NOT NULL DEFAULT '',
  cover TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS kv (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
`
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) SaveProgress(r HistoryRecord) error {
	_, err := s.db.Exec(`INSERT INTO history(series_id,video_id,title,cover,position,duration,updated_at)
VALUES(?,?,?,?,?,?,?)
ON CONFLICT(series_id,video_id) DO UPDATE SET
 title=excluded.title, cover=excluded.cover, position=excluded.position,
 duration=excluded.duration, updated_at=excluded.updated_at`,
		r.SeriesID, r.VideoID, r.Title, r.Cover, r.Position, r.Duration, r.UpdatedAt)
	return err
}

func (s *Store) History(limit int) ([]HistoryRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT series_id,video_id,title,cover,position,duration,updated_at FROM history ORDER BY updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryRecord{}
	for rows.Next() {
		var r HistoryRecord
		if err := rows.Scan(&r.SeriesID, &r.VideoID, &r.Title, &r.Cover, &r.Position, &r.Duration, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) DeleteHistory(seriesID string) error {
	if seriesID == "" {
		_, err := s.db.Exec(`DELETE FROM history`)
		return err
	}
	_, err := s.db.Exec(`DELETE FROM history WHERE series_id=?`, seriesID)
	return err
}

func (s *Store) SetFavorite(seriesID, title, cover string, on bool) error {
	if !on {
		_, err := s.db.Exec(`DELETE FROM favorites WHERE series_id=?`, seriesID)
		return err
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO favorites(series_id,title,cover,created_at) VALUES(?,?,?,?)`,
		seriesID, title, cover, nowMs())
	return err
}

func (s *Store) Favorites() ([]HistoryRecord, error) {
	rows, err := s.db.Query(`SELECT series_id,title,cover FROM favorites ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryRecord{}
	for rows.Next() {
		var r HistoryRecord
		if err := rows.Scan(&r.SeriesID, &r.Title, &r.Cover); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) SetKV(key, value string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO kv(key,value) VALUES(?,?)`, key, value)
	return err
}

func (s *Store) GetKV(key string) string {
	var v string
	if err := s.db.QueryRow(`SELECT value FROM kv WHERE key=?`, key).Scan(&v); err != nil {
		return ""
	}
	return v
}

func nowMs() int64 { return time.Now().UnixMilli() }
