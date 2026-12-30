// Package analysis stores deterministic track analysis and exposes cancellable services.
package analysis

import (
	"bytes"
	"compress/flate"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
)

// PROFILE_VERSION is kept in sync with the web analyzer's v5 payload contract.
const PROFILE_VERSION = 5

// State describes analysis availability.
type State string

const (
	StateReady       State = "ready"
	StatePending     State = "pending"
	StateUnsupported State = "unsupported"
	StateError       State = "error"
)

// Profile is JSON-compatible analysis output.
type Profile map[string]any

// ProfileRecord is a persisted profile and validity metadata.
type ProfileRecord struct {
	TrackID    string
	Version    int
	SourceHash string
	AnalyzedAt time.Time
	Cost       time.Duration
	Bytes      int
	Profile    Profile
	Stale      bool
}

// ProfileBackend is the minimal persistence contract; UI/library types need not leak here.
type ProfileBackend interface {
	Get(context.Context, string) (ProfileRecord, bool, error)
	Put(context.Context, ProfileRecord) error
	Delete(context.Context, string) error
	Stats(context.Context) (ProfileStats, error)
	PruneOtherVersions(context.Context, int) (int, error)
}

// ProfileStats reports stored payload totals.
type ProfileStats struct {
	Entries int64
	Bytes   int64
}

// MemoryBackend is deterministic and useful for tests and unavailable DBs.
type MemoryBackend struct {
	mu   sync.Mutex
	rows map[string]ProfileRecord
}

func NewMemoryBackend() *MemoryBackend { return &MemoryBackend{rows: make(map[string]ProfileRecord)} }
func (m *MemoryBackend) Get(ctx context.Context, id string) (ProfileRecord, bool, error) {
	if e := ctx.Err(); e != nil {
		return ProfileRecord{}, false, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	return r, ok, nil
}
func (m *MemoryBackend) Put(ctx context.Context, r ProfileRecord) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	m.mu.Lock()
	m.rows[r.TrackID] = r
	m.mu.Unlock()
	return nil
}
func (m *MemoryBackend) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	delete(m.rows, id)
	m.mu.Unlock()
	return ctx.Err()
}
func (m *MemoryBackend) Stats(context.Context) (ProfileStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var s ProfileStats
	for _, r := range m.rows {
		s.Entries++
		s.Bytes += int64(r.Bytes)
	}
	return s, nil
}
func (m *MemoryBackend) PruneOtherVersions(ctx context.Context, v int) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, r := range m.rows {
		if r.Version != v {
			delete(m.rows, id)
			n++
		}
	}
	return n, ctx.Err()
}

// Encode compresses a profile as raw DEFLATE JSON (not zlib-wrapped).
func Encode(p Profile) ([]byte, error) {
	b, e := json.Marshal(p)
	if e != nil {
		return nil, e
	}
	var out bytes.Buffer
	w, _ := flate.NewWriter(&out, flate.DefaultCompression)
	if _, e = w.Write(b); e != nil {
		return nil, e
	}
	if e = w.Close(); e != nil {
		return nil, e
	}
	return out.Bytes(), nil
}

// Decode decompresses a raw-DEFLATE profile payload.
func Decode(payload []byte) (Profile, error) {
	r := flate.NewReader(bytes.NewReader(payload))
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, 32<<20))
	if e != nil {
		return nil, e
	}
	var p Profile
	if e = json.Unmarshal(b, &p); e != nil {
		return nil, e
	}
	return p, nil
}

// Valid reports whether profile version and source hash match.
func Valid(r ProfileRecord, version int, hash string) bool {
	return r.Profile != nil && !r.Stale && r.Version == version && (hash == "" || r.SourceHash == hash)
}

// DB is the SQL subset needed by SQLBackend. It intentionally mirrors database/sql.
type DB interface {
	ExecContext(context.Context, string, ...any) (Result, error)
	QueryRowContext(context.Context, string, ...any) Row
}
type Result interface{ RowsAffected() (int64, error) }
type Row interface{ Scan(...any) error }

// SQLBackend persists profiles in library.db without importing library/UI packages.
type SQLBackend struct{ db DB }

func NewSQLBackend(db DB) (*SQLBackend, error) {
	s := &SQLBackend{db}
	_, e := db.ExecContext(context.Background(), `CREATE TABLE IF NOT EXISTS track_profiles (track_id TEXT PRIMARY KEY, version INTEGER NOT NULL, source_hash TEXT NOT NULL, analyzed_at REAL NOT NULL, cost_ms INTEGER, bytes INTEGER, payload BLOB NOT NULL); CREATE INDEX IF NOT EXISTS idx_track_profiles_version ON track_profiles(version)`)
	return s, e
}
func (s *SQLBackend) Get(ctx context.Context, id string) (ProfileRecord, bool, error) {
	var v int
	var h string
	var at float64
	var cost, sz int
	var payload []byte
	e := s.db.QueryRowContext(ctx, `SELECT version,source_hash,analyzed_at,cost_ms,bytes,payload FROM track_profiles WHERE track_id=?`, id).Scan(&v, &h, &at, &cost, &sz, &payload)
	if errors.Is(e, sql.ErrNoRows) {
		return ProfileRecord{}, false, nil
	}
	if e != nil {
		return ProfileRecord{}, false, e
	}
	p, e := Decode(payload)
	if e != nil {
		_ = s.Delete(ctx, id)
		return ProfileRecord{}, false, nil
	}
	return ProfileRecord{TrackID: id, Version: v, SourceHash: h, AnalyzedAt: time.UnixMilli(int64(at)), Cost: time.Duration(cost) * time.Millisecond, Bytes: sz, Profile: p}, true, nil
}
func (s *SQLBackend) Put(ctx context.Context, r ProfileRecord) error {
	payload, e := Encode(r.Profile)
	if e != nil {
		return e
	}
	_, e = s.db.ExecContext(ctx, `INSERT INTO track_profiles(track_id,version,source_hash,analyzed_at,cost_ms,bytes,payload) VALUES(?,?,?,?,?,?,?) ON CONFLICT(track_id) DO UPDATE SET version=excluded.version,source_hash=excluded.source_hash,analyzed_at=excluded.analyzed_at,cost_ms=excluded.cost_ms,bytes=excluded.bytes,payload=excluded.payload`, r.TrackID, r.Version, r.SourceHash, float64(r.AnalyzedAt.UnixMilli()), r.Cost.Milliseconds(), len(payload), payload)
	return e
}
func (s *SQLBackend) Delete(ctx context.Context, id string) error {
	_, e := s.db.ExecContext(ctx, `DELETE FROM track_profiles WHERE track_id=?`, id)
	return e
}
func (s *SQLBackend) Stats(ctx context.Context) (ProfileStats, error) {
	var n, b int64
	e := s.db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(bytes),0) FROM track_profiles`).Scan(&n, &b)
	return ProfileStats{Entries: n, Bytes: b}, e
}
func (s *SQLBackend) PruneOtherVersions(ctx context.Context, v int) (int, error) {
	r, e := s.db.ExecContext(ctx, `DELETE FROM track_profiles WHERE version<>?`, v)
	if e != nil {
		return 0, e
	}
	n, e := r.RowsAffected()
	return int(n), e
}

// Store wraps a backend and enforces version/hash validity and raw payload behavior.
type Store struct {
	Backend ProfileBackend
	Version int
}

func NewStore(b ProfileBackend) *Store {
	if b == nil {
		b = NewMemoryBackend()
	}
	return &Store{Backend: b, Version: PROFILE_VERSION}
}
func (s *Store) Get(ctx context.Context, id, hash string) (ProfileRecord, bool, error) {
	r, ok, e := s.Backend.Get(ctx, id)
	if e != nil || !ok {
		return r, false, e
	}
	if !Valid(r, s.Version, hash) {
		r.Stale = true
		return r, false, nil
	}
	return r, true, nil
}
func (s *Store) Set(ctx context.Context, id, hash string, p Profile, cost time.Duration) error {
	if id == "" || p == nil {
		return errors.New("analysis profile requires track id and profile")
	}
	return s.Backend.Put(ctx, ProfileRecord{TrackID: id, Version: s.Version, SourceHash: hash, AnalyzedAt: time.Now(), Cost: cost, Profile: p})
}
