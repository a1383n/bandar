package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/a1383n/bandar/internal/core"
	"github.com/a1383n/bandar/internal/telemetry"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

type Store struct{ db *sql.DB }

func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err = initialize(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func initialize(ctx context.Context, db *sql.DB) error {
	var journal string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&journal); err != nil {
		return err
	}
	if journal != "wal" {
		return fmt.Errorf("SQLite WAL unavailable")
	}
	for _, statement := range []string{"PRAGMA busy_timeout=5000", "PRAGMA foreign_keys=ON", "PRAGMA synchronous=FULL"} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err = tx.ExecContext(ctx, `CREATE TABLE cache_entries (
 repository TEXT NOT NULL, path TEXT NOT NULL, query TEXT NOT NULL,
 variant TEXT NOT NULL, entry TEXT NOT NULL,
 PRIMARY KEY(repository,path,query,variant)
 ) WITHOUT ROWID; PRAGMA user_version=1`); err != nil {
			return err
		}
	case 1, 2:
	default:
		return fmt.Errorf("unsupported database schema version %d", version)
	}
	if version < 2 {
		if _, err = tx.ExecContext(ctx, `CREATE INDEX cache_entries_digest ON cache_entries(json_extract(entry,'$.Blob.Digest.Value')); PRAGMA user_version=2`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Get(ctx context.Context, key core.CacheKey) (core.CacheEntry, error) {
	var entry core.CacheEntry
	var data []byte
	err := s.db.QueryRowContext(ctx, `SELECT entry FROM cache_entries WHERE repository=? AND path=? AND query=? AND variant=?`, key.Repository, key.Path, key.Query, key.Variant).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return entry, core.ErrNotFound
	}
	if err != nil {
		return entry, err
	}
	err = json.Unmarshal(data, &entry)
	return entry, err
}

func (s *Store) Put(ctx context.Context, entry core.CacheEntry) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	k := entry.Key
	_, err = s.db.ExecContext(ctx, `INSERT INTO cache_entries VALUES(?,?,?,?,?)
 ON CONFLICT(repository,path,query,variant) DO UPDATE SET entry=excluded.entry`, k.Repository, k.Path, k.Query, k.Variant, data)
	return err
}

// Referenced returns whether any persisted entry names digest.
func (s *Store) Referenced(ctx context.Context, digest string) (bool, error) {
	var found int
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cache_entries WHERE json_extract(entry,'$.Blob.Digest.Value')=?)`, digest).Scan(&found)
	return found != 0, err
}

func (s *Store) PruneExpired(ctx context.Context, cutoff time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM cache_entries WHERE julianday(json_extract(entry,'$.ExpireAt')) <= julianday(?)`, cutoff.UTC().Format(time.RFC3339Nano))
	return err
}

// Delete removes only the requested mapping. GC owns unreferenced blobs.
func (s *Store) Delete(ctx context.Context, k core.CacheKey) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM cache_entries WHERE repository=? AND path=? AND query=? AND variant=?", k.Repository, k.Path, k.Query, k.Variant)
	return err
}

// Inventory aggregates persisted positive mappings, including retained stale rows.
func (s *Store) Inventory(ctx context.Context) (telemetry.Snapshot, error) {
	snap := telemetry.Snapshot{Repos: map[string]telemetry.Inventory{}}
	rows, err := s.db.QueryContext(ctx, `WITH files AS (
 SELECT repository,json_extract(entry,'$.Blob.Digest.Value') digest,json_extract(entry,'$.Blob.Size') size
 FROM cache_entries WHERE json_extract(entry,'$.Status')=200)
 SELECT repository,count(*),sum(size) FROM files GROUP BY repository
 UNION ALL SELECT '',count(*),coalesce(sum(total-size),0) FROM
 (SELECT digest,max(size) size,sum(size) total FROM files GROUP BY digest)`)
	if err != nil {
		return snap, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var v telemetry.Inventory
		if err := rows.Scan(&name, &v.Count, &v.Bytes); err != nil {
			return snap, err
		}
		if name == "" {
			snap.Blobs, snap.Saved = v.Count, v.Bytes
		} else {
			snap.Repos[name] = v
		}
	}
	return snap, rows.Err()
}
