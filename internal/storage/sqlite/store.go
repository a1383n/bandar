package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/a1383n/bandar/internal/core"
	"github.com/a1383n/bandar/internal/telemetry"
	_ "github.com/ncruces/go-sqlite3/driver"
)

type downloadKey struct {
	key    core.CacheKey
	digest string
}
type usage struct{ count, last int64 }
type Store struct {
	db       *sql.DB
	usageMu  sync.RWMutex
	pending  map[downloadKey]usage
	buffered int
}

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
	return &Store{db: db, pending: make(map[downloadKey]usage)}, nil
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

func (s *Store) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(s.flush(ctx), s.db.Close())
}

func (s *Store) Get(ctx context.Context, key core.CacheKey) (core.CacheEntry, error) {
	// Read persisted and pending counts on the same side of each flush.
	s.usageMu.RLock()
	defer s.usageMu.RUnlock()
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
	delta := s.pending[downloadKey{key, entry.Blob.Digest.Value}]
	entry.Downloads += delta.count
	entry.LastDownload = max(entry.LastDownload, delta.last)
	return entry, err
}

func (s *Store) Put(ctx context.Context, entry core.CacheEntry) error {
	// A 304 may carry a snapshot including pending increments.
	entry.Downloads, entry.LastDownload = 0, 0
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	k := entry.Key
	_, err = s.db.ExecContext(ctx, `INSERT INTO cache_entries VALUES(?,?,?,?,?)
 ON CONFLICT(repository,path,query,variant) DO UPDATE SET entry=CASE
 WHEN json_extract(entry,'$.Downloads') IS NOT NULL AND
 json_extract(entry,'$.Blob.Digest.Value')=json_extract(excluded.entry,'$.Blob.Digest.Value')
 THEN json_set(excluded.entry,'$.Downloads',json_extract(entry,'$.Downloads'),
 '$.LastDownload',json_extract(entry,'$.LastDownload'))
 ELSE excluded.entry END`, k.Repository, k.Path, k.Query, k.Variant, data)
	return err
}

// Aggregate at most 128 complete downloads between checkpoints. An abrupt
// exit may lose these hints, never a published entry or its integrity data.
func (s *Store) RecordDownload(ctx context.Context, entry core.CacheEntry) error {
	s.usageMu.Lock()
	defer s.usageMu.Unlock()
	const batch = 128
	if s.buffered >= batch {
		if err := s.flushLocked(ctx); err != nil {
			return err
		}
	}
	k := downloadKey{entry.Key, entry.Blob.Digest.Value}
	u := s.pending[k]
	u.count++
	u.last = max(u.last, time.Now().UnixMilli())
	s.pending[k] = u
	s.buffered++
	return nil
}

func (s *Store) flush(ctx context.Context) error {
	s.usageMu.Lock()
	defer s.usageMu.Unlock()
	return s.flushLocked(ctx)
}

func (s *Store) flushLocked(ctx context.Context) error {
	if s.buffered == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `UPDATE cache_entries SET entry=json_set(entry,
 '$.Downloads',coalesce(json_extract(entry,'$.Downloads'),0)+?,
 '$.LastDownload',max(coalesce(json_extract(entry,'$.LastDownload'),0),?))
 WHERE repository=? AND path=? AND query=? AND variant=? AND json_extract(entry,'$.Blob.Digest.Value')=?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for id, u := range s.pending {
		k := id.key
		if _, err = stmt.ExecContext(ctx, u.count, u.last, k.Repository, k.Path, k.Query, k.Variant, id.digest); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	clear(s.pending)
	s.buffered = 0
	return nil
}

// Referenced returns whether any persisted entry names digest.
func (s *Store) Referenced(ctx context.Context, digest string) (bool, error) {
	var found int
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cache_entries WHERE json_extract(entry,'$.Blob.Digest.Value')=?)`, digest).Scan(&found)
	return found != 0, err
}

// PruneExpired runs under exclusive maintenance. Walk expired candidates in
// bounded primary-key batches so serving and pruning share the same hot window.
func (s *Store) PruneExpired(ctx context.Context, now time.Time, retention, grace time.Duration) error {
	if err := s.flush(ctx); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	cutoff := now.Add(-retention).UTC().Format(time.RFC3339Nano)
	var last core.CacheKey
	const batch = 256
	for {
		rows, err := tx.QueryContext(ctx, `SELECT repository,path,query,variant,entry FROM cache_entries
 WHERE (repository,path,query,variant)>(?,?,?,?)
 AND julianday(json_extract(entry,'$.ExpireAt'))<=julianday(?)
 ORDER BY repository,path,query,variant LIMIT ?`, last.Repository, last.Path, last.Query, last.Variant, cutoff, batch)
		if err != nil {
			return err
		}
		var remove []core.CacheKey
		n := 0
		for rows.Next() {
			var data []byte
			if err := rows.Scan(&last.Repository, &last.Path, &last.Query, &last.Variant, &data); err != nil {
				rows.Close()
				return err
			}
			var entry core.CacheEntry
			if err := json.Unmarshal(data, &entry); err != nil {
				rows.Close()
				return err
			}
			if last != entry.Key {
				rows.Close()
				return errors.New("inconsistent cache key")
			}
			n++
			if entry.Status == 200 && entry.AllowStale && grace > 0 &&
				(entry.SignedUntil.IsZero() || now.Before(entry.SignedUntil)) &&
				(now.Before(entry.ExpireAt.Add(grace)) || now.Before(entry.HotUntil(grace))) {
				continue
			}
			remove = append(remove, last)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, k := range remove {
			if _, err := tx.ExecContext(ctx, `DELETE FROM cache_entries WHERE repository=? AND path=? AND query=? AND variant=?`, k.Repository, k.Path, k.Query, k.Variant); err != nil {
				return err
			}
		}
		if n < batch {
			break
		}
	}
	return tx.Commit()
}

// Delete removes only the requested mapping. GC owns unreferenced blobs.
func (s *Store) Delete(ctx context.Context, k core.CacheKey) error {
	if err := s.flush(ctx); err != nil {
		return err
	}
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
