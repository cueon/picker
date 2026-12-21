// Package collector copies the GenRank rankings into our own store, once per
// week. The raw response is saved unchanged so nothing has to be fetched twice
// when the parsing rules change, and an interrupted run resumes where it
// stopped.
package collector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"picklist/domain/ranking"
)

// Source fetches one category. *genrank.Client implements it.
type Source interface {
	Rankings(ctx context.Context, slug string) (ranking.Category, []byte, error)
	// CategoryList is the raw category list: the tree with each top three.
	CategoryList(ctx context.Context) ([]byte, error)
}

// Store is what the collector needs to persist a snapshot.
type Store interface {
	// OpenSnapshot returns the unfinished snapshot for the week or starts one.
	OpenSnapshot(ctx context.Context, week string) (id int64, err error)
	// Collected lists the slugs already saved for the snapshot.
	Collected(ctx context.Context, snapshotID int64) (map[string]bool, error)
	SaveRaw(ctx context.Context, snapshotID int64, slug string, payload []byte) error
	SaveCategories(ctx context.Context, snapshotID int64, payload []byte) error
	FinishSnapshot(ctx context.Context, snapshotID int64, categories int) error
}

type Collector struct {
	Source   Source
	Store    Store
	Interval time.Duration // pause between calls; 7s keeps a key under its 10 calls/min
	Backoff  time.Duration // pause after a 429 that gave no Retry-After
	// MinCoverage is the share of slugs that must be saved before a snapshot
	// counts as finished (default 0.9). Below it the snapshot stays open and
	// the next run resumes it.
	MinCoverage float64
	Log         *slog.Logger
}

const defaultMinCoverage = 0.9
const progressEvery = 50

// Week is the label used to name a snapshot, e.g. "2026-W51".
func Week(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

// Run collects every slug for the week and returns the snapshot id. Failed
// categories get one more attempt after the first pass. The snapshot is only
// finished when enough categories were saved, so otherwise the previous
// snapshot keeps serving and the next run resumes this one.
func (c *Collector) Run(ctx context.Context, week string, slugs []string) (int64, error) {
	id, err := c.Store.OpenSnapshot(ctx, week)
	if err != nil {
		return 0, fmt.Errorf("open snapshot: %w", err)
	}
	done, err := c.Store.Collected(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("list collected: %w", err)
	}

	if err := c.saveCategoryListForRun(ctx, id); err != nil {
		return id, err
	}

	pending := slugs
	for pass := 1; pass <= 2 && len(pending) > 0; pass++ {
		var failed []string
		for i, slug := range pending {
			if done[slug] {
				continue
			}
			if err := c.fetchOne(ctx, id, slug); err != nil {
				if ctx.Err() != nil {
					return id, ctx.Err()
				}
				if errors.Is(err, ranking.ErrQuotaExceeded) {
					// Stop: every further call is refused until the quota resets.
					// The snapshot stays open and the next run resumes it.
					return id, fmt.Errorf("collect %s: %w", week, err)
				}
				failed = append(failed, slug)
				c.Log.Warn("category failed", "slug", slug, "pass", pass, "err", err)
				continue
			}
			done[slug] = true
			if (i+1)%progressEvery == 0 {
				c.Log.Info("collecting", "week", week, "done", len(done), "total", len(slugs))
			}
			if err := sleep(ctx, c.Interval); err != nil {
				return id, err
			}
		}
		pending = failed
	}

	min := c.MinCoverage
	if min <= 0 {
		min = defaultMinCoverage
	}
	if len(done) == 0 || float64(len(done)) < min*float64(len(slugs)) {
		return id, fmt.Errorf("only %d of %d categories collected; snapshot left open", len(done), len(slugs))
	}
	if err := c.Store.FinishSnapshot(ctx, id, len(done)); err != nil {
		return id, fmt.Errorf("finish snapshot: %w", err)
	}
	c.Log.Info("snapshot finished", "week", week, "categories", len(done), "missing", len(pending))
	return id, nil
}

// SaveCategoryList fetches the category list that search is built on and
// stores it with the snapshot. Run does it for every new snapshot; the
// refresher calls it for a snapshot that was collected before search existed.
func (c *Collector) SaveCategoryList(ctx context.Context, snapshotID int64) error {
	raw, err := c.Source.CategoryList(ctx)
	if err != nil {
		return err
	}
	return c.Store.SaveCategories(ctx, snapshotID, raw)
}

// saveCategoryListForRun is the Run step. Search is a nicety next to the
// rankings, so a failure is logged and the run goes on; only a used-up quota
// stops it, because nothing would work anyway.
func (c *Collector) saveCategoryListForRun(ctx context.Context, snapshotID int64) error {
	err := c.SaveCategoryList(ctx, snapshotID)
	switch {
	case err == nil:
		return sleep(ctx, c.Interval)
	case errors.Is(err, ranking.ErrQuotaExceeded):
		return fmt.Errorf("category list: %w", err)
	default:
		c.Log.Warn("category list not saved; search will be limited", "err", err)
		return nil
	}
}

func (c *Collector) fetchOne(ctx context.Context, snapshotID int64, slug string) error {
	_, raw, err := c.Source.Rankings(ctx, slug)
	if errors.Is(err, ranking.ErrRateLimited) {
		// Requests refused for the minute still count toward it, so wait the
		// time the source asked for (Backoff when it gave none) and retry once.
		wait := c.Backoff
		var limit *ranking.LimitError
		if errors.As(err, &limit) && limit.RetryAfter > 0 {
			wait = limit.RetryAfter
		}
		if err := sleep(ctx, wait); err != nil {
			return err
		}
		_, raw, err = c.Source.Rankings(ctx, slug)
	}
	if err != nil {
		return err
	}
	return c.Store.SaveRaw(ctx, snapshotID, slug, raw)
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
