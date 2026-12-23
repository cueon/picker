// Package snapshot owns the data a request is answered from: it builds the
// in-memory State from the stored raw rankings, swaps it atomically, and decides
// when a new weekly collection is due.
package snapshot

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"picker/application/collector"
	"picker/domain/directory"
	"picker/domain/index"
	"picker/domain/match"
	"picker/domain/ranking"
)

// State is one snapshot, already indexed. It is never modified after creation.
type State struct {
	SnapshotID int64
	Week       string // the edition the data belongs to: GenRank's Sunday (YYYY-MM-DD), else our label
	PrevWeek   string // the edition the rank changes compare with; empty if unknown
	Index      *index.Index
	Matcher    *match.Matcher
	Directory  *directory.Directory // category search; empty until a category list is stored
}

// NewState parses the raw responses of one snapshot and builds the index. A
// payload that cannot be parsed is skipped and reported in skipped. Rank
// changes come from the previous_rank each response carries, so they are there
// from the first week on.
func NewState(week string, payloads map[string][]byte, aliases match.Aliases) (state *State, skipped []string) {
	var entries []index.Entry
	prevWeek, edition := "", ""
	for slug, raw := range payloads {
		var cr ranking.Category
		if err := json.Unmarshal(raw, &cr); err != nil {
			skipped = append(skipped, fmt.Sprintf("%s: %v", slug, err))
			continue
		}
		if prevWeek == "" {
			prevWeek = cr.PreviousWeek
		}
		if edition == "" {
			edition = cr.WeekStart
		}
		for _, r := range cr.Entries {
			e := index.Entry{Category: slug, CategoryName: cr.Name, Rank: r.Rank, Name: r.Name, Trend: cr.TrendOf(r)}
			if r.PreviousRank != nil {
				e.PrevRank = *r.PreviousRank
			}
			entries = append(entries, e)
		}
	}
	if edition != "" {
		week = edition // what the source calls the week is what the screens show
	}
	idx := index.Build(entries, aliases)
	return &State{Week: week, PrevWeek: prevWeek, Index: idx, Matcher: match.New(idx.Brands(), aliases)}, skipped
}

// Holder keeps the State being served and replaces it as a whole.
type Holder struct{ p atomic.Pointer[State] }

// Current returns nil until the first snapshot is loaded.
func (h *Holder) Current() *State { return h.p.Load() }
func (h *Holder) Set(s *State)    { h.p.Store(s) }

// Info identifies a stored snapshot.
type Info struct {
	ID   int64
	Week string
}

// Source is the storage the loader and refresher read from.
type Source interface {
	LatestDone(ctx context.Context) (Info, bool, error)
	// Categories is the stored category list of a snapshot, if it has one.
	Categories(ctx context.Context, snapshotID int64) ([]byte, bool, error)
	Payloads(ctx context.Context, snapshotID int64) (map[string][]byte, error)
	// Collected lists the slugs a snapshot already has.
	Collected(ctx context.Context, snapshotID int64) (map[string]bool, error)
}

// Runner collects a new snapshot; *collector.Collector implements it.
type Runner interface {
	Run(ctx context.Context, week string, slugs []string) (int64, error)
	// SaveCategoryList stores the category list for an existing snapshot.
	SaveCategoryList(ctx context.Context, snapshotID int64) error
}

// Refresher keeps the Holder current. Runner and Slugs may be nil, in which
// case it only serves what is already stored.
type Refresher struct {
	Source  Source
	Aliases match.Aliases
	Terms   map[string][]string // data/terms.yml: words that point at categories
	Holder  *Holder
	Runner  Runner
	Slugs   func(context.Context) []string
	Now     func() time.Time
	Every   time.Duration
	Log     *slog.Logger

	// tried is the categories added to the list after this week's snapshot was
	// finished that this process has already tried to fill in, so a category the
	// API refuses is not asked for again at every check.
	tried map[string]bool
}

// Reload indexes the newest finished snapshot, if there is one.
func (r *Refresher) Reload(ctx context.Context) error {
	info, ok, err := r.Source.LatestDone(ctx)
	if err != nil || !ok {
		return err
	}
	payloads, err := r.Source.Payloads(ctx, info.ID)
	if err != nil {
		return err
	}
	state, skipped := NewState(info.Week, payloads, r.Aliases)
	for _, msg := range skipped {
		r.Log.Warn("payload skipped", "detail", msg)
	}
	state.SnapshotID = info.ID
	state.Directory = r.directory(ctx, info.ID)
	r.Holder.Set(state)
	r.Log.Info("snapshot loaded", "week", info.Week, "brands", state.Index.Len(), "categories", state.Index.Categories())
	return nil
}

// directory builds the category search from the stored list. A missing or
// unreadable list leaves search with the term list only; it never blocks serving.
func (r *Refresher) directory(ctx context.Context, snapshotID int64) *directory.Directory {
	var cats []ranking.CategoryRef
	raw, ok, err := r.Source.Categories(ctx, snapshotID)
	switch {
	case err != nil:
		r.Log.Warn("category list unreadable", "err", err)
	case !ok:
		r.Log.Warn("no category list stored for this snapshot; search is limited")
	default:
		var list ranking.CategoryList
		if err := json.Unmarshal(raw, &list); err != nil {
			r.Log.Warn("category list unparsable", "err", err)
		}
		cats = list.Categories
	}
	d := directory.New(cats, r.Terms)
	for _, term := range d.Skipped() {
		r.Log.Warn("term points at a category that is not searchable", "term", term)
	}
	return d
}

// Check collects a new snapshot when the newest finished one is from an
// earlier ISO week, then reloads. A failed collection keeps the old snapshot.
func (r *Refresher) Check(ctx context.Context) {
	week := collector.Week(r.Now())
	info, ok, err := r.Source.LatestDone(ctx)
	if err != nil {
		r.Log.Error("latest snapshot", "err", err)
		return
	}
	if ok && info.Week == week {
		r.backfillCategoryList(ctx, info)
		r.collectAdded(ctx, week, info)
		return
	}
	slugs := r.Slugs(ctx)
	if len(slugs) == 0 {
		r.Log.Warn("no categories to collect: the API list failed and data/categories.txt is empty")
		return
	}
	r.Log.Info("collecting", "week", week, "categories", len(slugs))
	if _, err := r.Runner.Run(ctx, week, slugs); err != nil {
		r.Log.Error("collect failed; keeping previous snapshot", "err", err)
		return
	}
	if err := r.Reload(ctx); err != nil {
		r.Log.Error("reload failed", "err", err)
	}
}

// collectAdded fills in a finished week with the categories that were added to
// the list since it was collected (a new situation), so they do not stay empty
// until next week. Each one is tried once per process.
func (r *Refresher) collectAdded(ctx context.Context, week string, info Info) {
	if r.Runner == nil || r.Slugs == nil {
		return
	}
	have, err := r.Source.Collected(ctx, info.ID)
	if err != nil {
		r.Log.Warn("collected list not read", "err", err)
		return
	}
	if r.tried == nil {
		r.tried = map[string]bool{}
	}
	var added []string
	for _, slug := range r.Slugs(ctx) {
		if !have[slug] && !r.tried[slug] {
			added = append(added, slug)
		}
	}
	if len(added) == 0 {
		return
	}
	for _, slug := range added {
		r.tried[slug] = true
	}
	r.Log.Info("collecting the categories added since this week was collected", "week", week, "added", len(added))
	if _, err := r.Runner.Run(ctx, week, added); err != nil {
		r.Log.Warn("added categories not fully collected", "err", err)
	}
	if err := r.Reload(ctx); err != nil {
		r.Log.Error("reload failed", "err", err)
	}
}

// backfillCategoryList gives a snapshot that was collected before search
// existed, or whose list failed to download, the category list it lacks. It
// costs one call and only when the list is missing, so it is retried by the
// next check until it works.
func (r *Refresher) backfillCategoryList(ctx context.Context, info Info) {
	if r.Runner == nil {
		return
	}
	if _, has, err := r.Source.Categories(ctx, info.ID); err != nil || has {
		return
	}
	r.Log.Info("this week has no category list yet; fetching it so search works", "week", info.Week)
	if err := r.Runner.SaveCategoryList(ctx, info.ID); err != nil {
		r.Log.Warn("category list not saved", "err", err)
		return
	}
	if err := r.Reload(ctx); err != nil {
		r.Log.Error("reload failed", "err", err)
	}
}

// Run checks once, then every Every, until ctx ends.
func (r *Refresher) Run(ctx context.Context) {
	t := time.NewTicker(r.Every)
	defer t.Stop()
	for {
		r.Check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
