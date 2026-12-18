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

	"picklist/application/collector"
	"picklist/domain/index"
	"picklist/domain/match"
	"picklist/domain/ranking"
)

// State is one snapshot, already indexed. It is never modified after creation.
type State struct {
	Week     string
	PrevWeek string // week the rank changes are measured against; empty if none
	Index    *index.Index
	Matcher  *match.Matcher
}

// NewState parses the raw responses of one snapshot and builds the index. A
// payload that cannot be parsed is skipped and reported in skipped.
func NewState(week string, payloads map[string][]byte, aliases match.Aliases) (state *State, skipped []string) {
	var entries []index.Entry
	for slug, raw := range payloads {
		var cr ranking.Category
		if err := json.Unmarshal(raw, &cr); err != nil {
			skipped = append(skipped, fmt.Sprintf("%s: %v", slug, err))
			continue
		}
		for _, r := range cr.Entries {
			entries = append(entries, index.Entry{Category: slug, CategoryName: cr.Name, Rank: r.Rank, Name: r.Name})
		}
	}
	idx := index.Build(entries, aliases)
	return &State{Week: week, Index: idx, Matcher: match.New(idx.Brands(), aliases)}, skipped
}

// CompareTo marks the ranks of s with how they moved since prev. Call it
// before the State is published.
func (s *State) CompareTo(prev *State) {
	s.PrevWeek = prev.Week
	s.Index.ApplyPrevious(prev.Index)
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
	// PreviousDone is the finished snapshot right before the given one.
	PreviousDone(ctx context.Context, snapshotID int64) (Info, bool, error)
	Payloads(ctx context.Context, snapshotID int64) (map[string][]byte, error)
}

// Runner collects a new snapshot; *collector.Collector implements it.
type Runner interface {
	Run(ctx context.Context, week string, slugs []string) (int64, error)
}

// Refresher keeps the Holder current. Runner and Slugs may be nil, in which
// case it only serves what is already stored.
type Refresher struct {
	Source  Source
	Aliases match.Aliases
	Holder  *Holder
	Runner  Runner
	Slugs   func(context.Context) []string
	Now     func() time.Time
	Every   time.Duration
	Log     *slog.Logger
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
	r.comparePrevious(ctx, info, state)
	r.Holder.Set(state)
	r.Log.Info("snapshot loaded", "week", info.Week, "brands", state.Index.Len(), "categories", state.Index.Categories())
	return nil
}

// comparePrevious adds the rank changes since the previous snapshot. Missing
// or unreadable history only means no changes are shown; it never blocks serving.
func (r *Refresher) comparePrevious(ctx context.Context, current Info, state *State) {
	prevInfo, ok, err := r.Source.PreviousDone(ctx, current.ID)
	if err != nil {
		r.Log.Warn("previous snapshot lookup failed", "err", err)
		return
	}
	if !ok {
		return
	}
	payloads, err := r.Source.Payloads(ctx, prevInfo.ID)
	if err != nil {
		r.Log.Warn("previous snapshot unreadable", "week", prevInfo.Week, "err", err)
		return
	}
	prev, _ := NewState(prevInfo.Week, payloads, r.Aliases)
	state.CompareTo(prev)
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
