// Package questionsync keeps the questions GenRank asked about each product
// category, and the index built from them that finds categories for a phrase.
// It downloads what is missing slowly, under the key's per-minute limit, and
// refreshes a category's questions about once a month. A visitor's search never
// waits on it: the index is whatever has been downloaded so far.
package questionsync

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"picker/application/snapshot"
	"picker/domain/questions"
	"picker/domain/ranking"
)

// Source downloads the questions of a category; *genrank.Client implements it.
type Source interface {
	Questions(ctx context.Context, key string) ([]string, error)
}

// Stored is what is kept for one category.
type Stored struct {
	Questions []string
	FetchedAt time.Time
}

// Store keeps the questions between runs.
type Store interface {
	SaveQuestions(ctx context.Context, category string, questions []string) error
	AllQuestions(ctx context.Context) (map[string]Stored, error)
}

// States gives the snapshot being served, which knows the category list.
type States interface{ Current() *snapshot.State }

// Syncer downloads questions and publishes the index.
type Syncer struct {
	Source Source
	Store  Store
	States States
	Log    *slog.Logger

	// Gap is the pause between two downloads, so the key's per-minute limit is not
	// used up. MaxAge is when a category's questions are fetched again. MaxPerRun
	// caps one run (the rest waits for the next), so a first run cannot take hours.
	Gap       time.Duration
	MaxAge    time.Duration
	MaxPerRun int
	Now       func() time.Time

	index atomic.Pointer[questions.Index]
}

// Index is the current index, or nil before anything was loaded.
func (s *Syncer) Index() *questions.Index { return s.index.Load() }

func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// productCategories are the categories whose questions are worth keeping: things
// to buy that have a ranking. Services, people and places are not.
func productCategories(st *snapshot.State) []ranking.CategoryRef {
	if st == nil || st.Directory == nil {
		return nil
	}
	var out []ranking.CategoryRef
	for _, c := range st.Directory.Categories() {
		if strings.HasPrefix(c.Key, "products-") && c.Brands > 0 {
			out = append(out, c)
		}
	}
	return out
}

// Load builds the index from what is stored, without calling the source.
func (s *Syncer) Load(ctx context.Context) error {
	stored, err := s.Store.AllQuestions(ctx)
	if err != nil {
		return err
	}
	s.publish(stored)
	return nil
}

func (s *Syncer) publish(stored map[string]Stored) {
	var cats []questions.Category
	for _, c := range productCategories(s.States.Current()) {
		if st, ok := stored[c.Key]; ok {
			cats = append(cats, questions.Category{Key: c.Key, Name: c.Name, Parent: c.Parent, Questions: st.Questions})
		}
	}
	s.index.Store(questions.New(cats))
}

// Sync downloads the questions that are missing or old, at most MaxPerRun, and
// returns how many it fetched. It stops at once when the source says its quota is
// gone, and waits out a per-minute limit. What was downloaded is kept either way.
func (s *Syncer) Sync(ctx context.Context) (int, error) {
	stored, err := s.Store.AllQuestions(ctx)
	if err != nil {
		return 0, err
	}
	cats := productCategories(s.States.Current())

	type job struct {
		key string
		at  time.Time // zero when never fetched
	}
	var todo []job
	for _, c := range cats {
		st, ok := stored[c.Key]
		if !ok || s.now().Sub(st.FetchedAt) > s.MaxAge {
			todo = append(todo, job{c.Key, st.FetchedAt})
		}
	}
	// never fetched first, then the oldest
	sort.SliceStable(todo, func(i, j int) bool { return todo[i].at.Before(todo[j].at) })
	if s.MaxPerRun > 0 && len(todo) > s.MaxPerRun {
		todo = todo[:s.MaxPerRun]
	}

	fetched := 0
	for _, j := range todo {
		if !pause(ctx, s.Gap) {
			break
		}
		qs, err := s.Source.Questions(ctx, j.key)
		var limit *ranking.LimitError
		if errors.As(err, &limit) {
			if limit.Quota {
				s.Log.Warn("source quota used up, question download stopped", "fetched", fetched)
				break
			}
			wait := limit.RetryAfter
			if wait <= 0 || wait > 2*time.Minute {
				wait = 30 * time.Second
			}
			s.Log.Info("source rate limit, question download waits", "for", wait)
			if !pause(ctx, wait) {
				break
			}
			qs, err = s.Source.Questions(ctx, j.key) // once more; a second refusal skips it until the next run
		}
		if err != nil {
			s.Log.Warn("questions not downloaded", "category", j.key, "err", err)
			continue
		}
		if err := s.Store.SaveQuestions(ctx, j.key, qs); err != nil {
			s.Log.Warn("questions not saved", "category", j.key, "err", err)
			continue
		}
		stored[j.key] = Stored{Questions: qs, FetchedAt: s.now()}
		fetched++
		if fetched%20 == 0 {
			s.publish(stored) // searches start using them before the run ends
		}
	}
	s.publish(stored)
	return fetched, ctx.Err()
}

// Run loads what is stored at once, then syncs after startDelay (the weekly
// collection runs first and the key's limit is shared) and every `every`.
func (s *Syncer) Run(ctx context.Context, startDelay, every time.Duration) {
	if err := s.Load(ctx); err != nil {
		s.Log.Warn("stored questions not loaded", "err", err)
	}
	if !pause(ctx, startDelay) {
		return
	}
	for {
		n, err := s.Sync(ctx)
		if err != nil && ctx.Err() == nil {
			s.Log.Warn("question sync failed", "err", err)
		}
		if n > 0 {
			s.Log.Info("questions downloaded", "categories", n, "index", s.Index().Len())
		}
		if !pause(ctx, every) {
			return
		}
	}
}

func pause(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
