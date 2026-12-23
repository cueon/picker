// Package store keeps snapshots in PostgreSQL. Only raw API responses are
// stored; the brand index is rebuilt from them in memory (a few thousand
// names), which keeps the schema to two tables.
package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"picker/application/abroadsync"
	"picker/application/placesync"
	"picker/application/questionsync"
	"picker/application/snapshot"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct{ pool *pgxpool.Pool }

// Open connects and applies pending migrations.
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := migrate(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func migrate(pool *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(db, "migrations")
}

func (s *Store) OpenSnapshot(ctx context.Context, week string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM snapshot WHERE week = $1 AND status = 'running'`, week).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	err = s.pool.QueryRow(ctx,
		`INSERT INTO snapshot (week) VALUES ($1) RETURNING id`, week).Scan(&id)
	return id, err
}

func (s *Store) Collected(ctx context.Context, snapshotID int64) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT slug FROM ranking_raw WHERE snapshot_id = $1`, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			return nil, err
		}
		out[slug] = true
	}
	return out, rows.Err()
}

func (s *Store) SaveRaw(ctx context.Context, snapshotID int64, slug string, payload []byte) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO ranking_raw (snapshot_id, slug, payload) VALUES ($1, $2, $3)
		ON CONFLICT (snapshot_id, slug) DO UPDATE SET payload = EXCLUDED.payload, fetched_at = now()`,
		snapshotID, slug, payload)
	return err
}

func (s *Store) FinishSnapshot(ctx context.Context, snapshotID int64, categories int) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE snapshot SET status = 'done', categories = $2, finished_at = now() WHERE id = $1`,
		snapshotID, categories)
	return err
}

// SaveCategories stores the category list of a snapshot, replacing an earlier one.
func (s *Store) SaveCategories(ctx context.Context, snapshotID int64, payload []byte) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO snapshot_categories (snapshot_id, payload) VALUES ($1, $2)
		ON CONFLICT (snapshot_id) DO UPDATE SET payload = EXCLUDED.payload, fetched_at = now()`,
		snapshotID, payload)
	return err
}

// Categories returns the stored category list of a snapshot, or false if it has none.
func (s *Store) Categories(ctx context.Context, snapshotID int64) ([]byte, bool, error) {
	var payload []byte
	err := s.pool.QueryRow(ctx, `SELECT payload FROM snapshot_categories WHERE snapshot_id = $1`, snapshotID).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	return payload, err == nil, err
}

// SaveMatrix stores the matrix of a category for a snapshot, replacing an earlier one.
func (s *Store) SaveMatrix(ctx context.Context, snapshotID int64, slug string, payload []byte) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO category_matrix (snapshot_id, slug, payload) VALUES ($1, $2, $3)
		ON CONFLICT (snapshot_id, slug) DO UPDATE SET payload = EXCLUDED.payload, fetched_at = now()`,
		snapshotID, slug, payload)
	return err
}

// Matrix returns the stored matrix of a category, or false if there is none.
func (s *Store) Matrix(ctx context.Context, snapshotID int64, slug string) ([]byte, bool, error) {
	var payload []byte
	err := s.pool.QueryRow(ctx,
		`SELECT payload FROM category_matrix WHERE snapshot_id = $1 AND slug = $2`, snapshotID, slug).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	return payload, err == nil, err
}

// SaveQuestions keeps the questions of a category, replacing an older copy.
func (s *Store) SaveQuestions(ctx context.Context, category string, questions []string) error {
	payload, err := json.Marshal(questions)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO category_questions (category, questions) VALUES ($1, $2)
		ON CONFLICT (category) DO UPDATE SET questions = EXCLUDED.questions, fetched_at = now()`,
		category, payload)
	return err
}

// AllQuestions returns the questions of every category that has some stored.
func (s *Store) AllQuestions(ctx context.Context) (map[string]questionsync.Stored, error) {
	rows, err := s.pool.Query(ctx, `SELECT category, questions, fetched_at FROM category_questions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]questionsync.Stored{}
	for rows.Next() {
		var category string
		var payload []byte
		var at time.Time
		if err := rows.Scan(&category, &payload, &at); err != nil {
			return nil, err
		}
		var qs []string
		if err := json.Unmarshal(payload, &qs); err != nil {
			return nil, fmt.Errorf("store: questions of %s: %w", category, err)
		}
		out[category] = questionsync.Stored{Questions: qs, FetchedAt: at}
	}
	return out, rows.Err()
}

// SaveAbroad keeps a category's answer in another language, replacing an older one.
func (s *Store) SaveAbroad(ctx context.Context, language, slug string, payload []byte) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO abroad_rank (language, slug, payload) VALUES ($1, $2, $3)
		ON CONFLICT (language, slug) DO UPDATE SET payload = EXCLUDED.payload, fetched_at = now()`,
		language, slug, payload)
	return err
}

// AllAbroad returns every stored answer in a language, by category.
func (s *Store) AllAbroad(ctx context.Context, language string) (map[string]abroadsync.Stored, error) {
	rows, err := s.pool.Query(ctx, `SELECT slug, payload, fetched_at FROM abroad_rank WHERE language = $1`, language)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]abroadsync.Stored{}
	for rows.Next() {
		var slug string
		var payload []byte
		var at time.Time
		if err := rows.Scan(&slug, &payload, &at); err != nil {
			return nil, err
		}
		out[slug] = abroadsync.Stored{Payload: payload, FetchedAt: at}
	}
	return out, rows.Err()
}

// LatestDone returns the newest finished snapshot, or false if none exists.
func (s *Store) LatestDone(ctx context.Context) (snapshot.Info, bool, error) {
	var info snapshot.Info
	err := s.pool.QueryRow(ctx,
		`SELECT id, week FROM snapshot WHERE status = 'done' ORDER BY finished_at DESC, id DESC LIMIT 1`).
		Scan(&info.ID, &info.Week)
	if errors.Is(err, pgx.ErrNoRows) {
		return snapshot.Info{}, false, nil
	}
	return info, err == nil, err
}

// Payloads returns every raw response of a snapshot.
func (s *Store) Payloads(ctx context.Context, snapshotID int64) (map[string][]byte, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT slug, payload FROM ranking_raw WHERE snapshot_id = $1`, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]byte{}
	for rows.Next() {
		var slug string
		var payload []byte
		if err := rows.Scan(&slug, &payload); err != nil {
			return nil, err
		}
		out[slug] = payload
	}
	return out, rows.Err()
}

// SavePlace keeps a region's board for one kind of place, replacing an older one.
func (s *Store) SavePlace(ctx context.Context, region, leaf string, payload []byte) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO place_board (region, leaf, payload) VALUES ($1, $2, $3)
		ON CONFLICT (region, leaf) DO UPDATE SET payload = EXCLUDED.payload, fetched_at = now()`,
		region, leaf, payload)
	return err
}

// AllPlaces returns every stored board, by placesync.Key.
func (s *Store) AllPlaces(ctx context.Context) (map[string]placesync.Stored, error) {
	rows, err := s.pool.Query(ctx, `SELECT region, leaf, payload, fetched_at FROM place_board`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]placesync.Stored{}
	for rows.Next() {
		var region, leaf string
		var payload []byte
		var at time.Time
		if err := rows.Scan(&region, &leaf, &payload, &at); err != nil {
			return nil, err
		}
		out[placesync.Key(region, leaf)] = placesync.Stored{Payload: payload, FetchedAt: at}
	}
	return out, rows.Err()
}
