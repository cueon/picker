// Package lookup answers what a visitor types into the search box: which
// categories and brands fit the words, and the ranking of one category. Almost
// everything comes from what the weekly collection stored. Only two things may
// spend the key's quota: asking the API what a word means when nothing local
// fits, and fetching the ranking of a category that was not collected yet. Both
// go through a daily Budget, are saved for the rest of the week, and are never
// done twice at the same time.
package lookup

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"picker/application/snapshot"
	"picker/domain/index"
	"picker/domain/match"
	"picker/domain/ranking"
	"picker/domain/situation"
)

var (
	// ErrNotReady means no snapshot is loaded yet.
	ErrNotReady = errors.New("lookup: no snapshot yet")
	// ErrNotFound means the category does not exist in the current list.
	ErrNotFound = errors.New("lookup: unknown category")
)

// Source is the part of the GenRank client that lookup uses.
type Source interface {
	Rankings(ctx context.Context, key string) (ranking.Category, []byte, error)
	SearchCategories(ctx context.Context, q string) ([]ranking.CategoryRef, error)
	Matrix(ctx context.Context, key string) (ranking.Matrix, []byte, error)
}

// Store saves a fetched ranking into the snapshot being served.
type Store interface {
	SaveRaw(ctx context.Context, snapshotID int64, key string, payload []byte) error
	SaveMatrix(ctx context.Context, snapshotID int64, key string, payload []byte) error
	Matrix(ctx context.Context, snapshotID int64, key string) ([]byte, bool, error)
}

// States gives the snapshot being served; *snapshot.Holder implements it.
type States interface{ Current() *snapshot.State }

// Reloader rebuilds the served snapshot from storage; *snapshot.Refresher implements it.
type Reloader interface {
	Reload(ctx context.Context) error
}

const (
	searchCategories = 5
	searchBrands     = 5
	searchSituations = 2
	pageSize         = 20
	maxCachedQueries = 500
)

type Service struct {
	Source   Source
	Store    Store
	States   States
	Reloader Reloader
	Budget   *Budget
	Log      *slog.Logger
	// Situations are the checklists a search can also lead to ("자취 시작").
	Situations []situation.Situation

	// WarmGap is the pause between two calls of a background warm, and
	// WarmRetry the wait before trying again what the source refused.
	WarmGap, WarmRetry time.Duration

	warming atomic.Bool
	flight  singleflight.Group
	mu      sync.Mutex
	queries map[string][]ranking.CategoryRef // week|query -> what the API answered
}

// Leader is one of the top brands shown on a search result.
type Leader struct {
	Rank int    `json:"rank"`
	Name string `json:"name"`
}

// CategoryHit is a category that fits the query.
type CategoryHit struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Brands  int      `json:"brands"`
	Via     string   `json:"via"` // "name", "term" or "question"
	Leaders []Leader `json:"leaders"`
}

type SearchResult struct {
	Week  string `json:"week"`
	Query string `json:"query"`
	// Situations are the checklists the words mean, so a search finds "자취 시작"
	// as well as single things.
	Situations []SituationHit `json:"situations"`
	Categories []CategoryHit  `json:"categories"`
	Brands     []match.Brand  `json:"brands"`
	// Limited is set when nothing local fitted and the question search could
	// not be used (budget used up or the source failed).
	Limited bool `json:"limited,omitempty"`
}

// SituationHit is a checklist a search leads to.
type SituationHit struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Items int    `json:"items"`
}

func situationHits(list []situation.Situation) []SituationHit {
	out := make([]SituationHit, 0, len(list))
	for _, s := range list {
		out = append(out, SituationHit{ID: s.ID, Name: s.Name, Desc: s.Desc, Items: len(s.Items)})
	}
	return out
}

// Page is the ranking of one category.
type Page struct {
	Week     string       `json:"week"`
	PrevWeek string       `json:"prevWeek,omitempty"`
	Key      string       `json:"key"`
	Name     string       `json:"name"`
	Brands   int          `json:"brands"` // entities the source ranks in it
	Picks    []index.Pick `json:"picks"`
	// Complete is false when only the top three are known (Leaders), because
	// the full ranking could not be fetched right now.
	Complete bool     `json:"complete"`
	Leaders  []Leader `json:"leaders"`
	// AIs and Agreement say how far the AI services agree on each brand of
	// Picks (keyed by BrandID). They are left out when the matrix is not
	// available, which never stops the page from showing.
	AIs       []ranking.AI                 `json:"ais,omitempty"`
	Agreement map[string]ranking.Agreement `json:"agreement,omitempty"`
}

func leaders(l []ranking.Leader) []Leader {
	out := make([]Leader, 0, len(l))
	for i, x := range l {
		out = append(out, Leader{Rank: i + 1, Name: x.Name})
	}
	return out
}

// Search finds categories and brands for the words typed.
func (s *Service) Search(ctx context.Context, query string) (SearchResult, error) {
	st := s.States.Current()
	if st == nil {
		return SearchResult{}, ErrNotReady
	}
	res := SearchResult{Week: st.Week, Query: query, Situations: situationHits(situation.Find(s.Situations, query, searchSituations)), Categories: []CategoryHit{}, Brands: []match.Brand{}}

	for _, h := range st.Directory.Search(query, searchCategories) {
		res.Categories = append(res.Categories, hit(h.Category, h.Via))
	}
	if b := st.Matcher.Search(query, searchBrands); b != nil {
		res.Brands = b
	}

	if len(res.Situations) == 0 && len(res.Categories) == 0 && len(res.Brands) == 0 && len([]rune(match.Key(query))) >= 2 {
		cats, ok := s.askWhatItMeans(ctx, st.Week, query)
		res.Limited = !ok
		for _, c := range cats {
			// Only categories we can show a page for: the list must know them.
			if known, ok := st.Directory.Get(c.Key); ok && known.Brands > 0 {
				res.Categories = append(res.Categories, hit(known, "question"))
			}
		}
	}
	return res, nil
}

func hit(c ranking.CategoryRef, via string) CategoryHit {
	return CategoryHit{Key: c.Key, Name: c.Name, Brands: c.Brands, Via: via, Leaders: leaders(c.Leaders)}
}

// askWhatItMeans uses the API's own search when no local name or term fits.
// The answer is kept for the week, including "nothing", so repeating a query
// costs nothing. ok is false when the question could not be asked.
func (s *Service) askWhatItMeans(ctx context.Context, week, query string) (cats []ranking.CategoryRef, ok bool) {
	key := week + "|" + match.Key(query)
	s.mu.Lock()
	cached, found := s.queries[key]
	s.mu.Unlock()
	if found {
		return cached, true
	}
	if !s.Budget.Allow() {
		return nil, false
	}
	got, err := s.Source.SearchCategories(ctx, query)
	if err != nil {
		s.noteSourceError(err)
		return nil, false
	}
	s.mu.Lock()
	if s.queries == nil || len(s.queries) >= maxCachedQueries {
		s.queries = map[string][]ranking.CategoryRef{}
	}
	s.queries[key] = got
	s.mu.Unlock()
	return got, true
}

// Category returns the ranking of one category of the current list.
func (s *Service) Category(ctx context.Context, key string) (Page, error) {
	st := s.States.Current()
	if st == nil {
		return Page{}, ErrNotReady
	}
	cat, ok := st.Directory.Get(key)
	if !ok || cat.Brands == 0 {
		return Page{}, ErrNotFound
	}

	if _, stored := st.Index.Top(key, 1); !stored {
		if s.fetch(ctx, st, key) {
			if fresh := s.States.Current(); fresh != nil {
				st = fresh
			}
		}
	}

	page := Page{Week: st.Week, PrevWeek: st.PrevWeek, Key: key, Name: cat.Name, Brands: cat.Brands, Picks: []index.Pick{}, Leaders: leaders(cat.Leaders)}
	if top, stored := st.Index.Top(key, pageSize); stored {
		page.Picks, page.Complete = top.Picks, true
		if m, ok := s.matrix(ctx, st, key); ok {
			page.AIs, page.Agreement = m.AIs(), map[string]ranking.Agreement{}
			for _, p := range page.Picks {
				if a, ok := m.For(p.Name); ok {
					page.Agreement[p.BrandID] = a
				}
			}
		}
	}
	return page, nil
}

// matrix returns what each AI service said about the brands of a category. It
// comes from storage when it was fetched before this week; otherwise it is
// fetched once (within the budget, shared between simultaneous visitors) and
// saved. A page without it is still a good page, so every failure is quiet.
func (s *Service) matrix(ctx context.Context, st *snapshot.State, key string) (ranking.Matrix, bool) {
	if m, ok := s.storedMatrix(ctx, st, key); ok {
		return m, true
	}
	v, _, _ := s.flight.Do("matrix:"+key, func() (any, error) {
		if !s.Budget.Allow() {
			return nil, nil
		}
		m, raw, err := s.Source.Matrix(ctx, key)
		if err != nil {
			s.noteSourceError(err)
			return nil, nil
		}
		if m.Window.ToWeek != "" && m.Window.ToWeek != st.Week {
			s.Log.Info("matrix is from another week, not used", "key", key, "served", st.Week, "fetched", m.Window.ToWeek)
			return nil, nil
		}
		if err := s.Store.SaveMatrix(ctx, st.SnapshotID, key, raw); err != nil {
			s.Log.Warn("matrix not saved", "key", key, "err", err)
		}
		return m, nil
	})
	m, ok := v.(ranking.Matrix)
	return m, ok
}

// storedMatrix reads a matrix that was fetched earlier this week. It never
// calls the source, so it is cheap enough to use on every request.
func (s *Service) storedMatrix(ctx context.Context, st *snapshot.State, key string) (ranking.Matrix, bool) {
	raw, ok, err := s.Store.Matrix(ctx, st.SnapshotID, key)
	if err != nil || !ok {
		return ranking.Matrix{}, false
	}
	m, err := parseMatrix(raw)
	return m, err == nil
}

// StoredMatrices returns the matrices of the given categories that are already
// stored for the snapshot being served; the others are left out.
func (s *Service) StoredMatrices(ctx context.Context, keys []string) map[string]ranking.Matrix {
	out := map[string]ranking.Matrix{}
	st := s.States.Current()
	if st == nil {
		return out
	}
	for _, key := range keys {
		if m, ok := s.storedMatrix(ctx, st, key); ok {
			out[key] = m
		}
	}
	return out
}

const warmTimeout = 5 * time.Minute

// Warm fetches, in the background, the matrices of these categories that are
// not stored yet. It goes one at a time with WarmGap between calls, because the
// key allows only so many calls a minute and the weekly collection and the
// visitors need the same allowance; a category the source refused for the
// minute is tried once more after WarmRetry. It returns at once, and a second
// call while one is running does nothing, since the running one will find what
// the second wanted on its next round (the server warms every hour).
func (s *Service) Warm(keys []string) {
	if !s.warming.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.warming.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), warmTimeout)
		defer cancel()
		missing := keys
		for pass := 0; pass < 2 && len(missing) > 0; pass++ {
			if pass > 0 && !pause(ctx, s.WarmRetry) {
				return
			}
			st := s.States.Current()
			if st == nil {
				return
			}
			var failed []string
			for _, key := range missing {
				if _, stored := s.storedMatrix(ctx, st, key); stored {
					continue
				}
				if _, ok := s.matrix(ctx, st, key); !ok {
					failed = append(failed, key)
				}
				if !pause(ctx, s.WarmGap) {
					return
				}
			}
			missing = failed
		}
	}()
}

// pause waits d, or less if ctx ends first, and reports whether ctx is still alive.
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

func parseMatrix(raw []byte) (ranking.Matrix, error) {
	var m ranking.Matrix
	err := json.Unmarshal(raw, &m)
	return m, err
}

// fetch downloads a category that the weekly collection did not cover, saves it
// in the snapshot being served and reloads that snapshot, and reports whether
// it worked. Concurrent requests for the same category share one download.
func (s *Service) fetch(ctx context.Context, st *snapshot.State, key string) bool {
	v, _, _ := s.flight.Do(key, func() (any, error) {
		if !s.Budget.Allow() {
			return false, nil
		}
		cat, raw, err := s.Source.Rankings(ctx, key)
		if err != nil {
			s.noteSourceError(err)
			return false, nil
		}
		if cat.WeekStart != st.Week {
			// The source has moved on to a newer week than the one being served;
			// mixing editions in one snapshot would make the ranks disagree.
			s.Log.Info("on-demand ranking is from another week, not saved", "key", key, "served", st.Week, "fetched", cat.WeekStart)
			return false, nil
		}
		if err := s.Store.SaveRaw(ctx, st.SnapshotID, key, raw); err != nil {
			s.Log.Warn("on-demand ranking not saved", "key", key, "err", err)
			return false, nil
		}
		if err := s.Reloader.Reload(ctx); err != nil {
			s.Log.Warn("reload after on-demand ranking failed", "key", key, "err", err)
			return false, nil
		}
		return true, nil
	})
	ok, _ := v.(bool)
	return ok
}

// noteSourceError stops spending when the source says its quota is gone.
func (s *Service) noteSourceError(err error) {
	var limit *ranking.LimitError
	if errors.As(err, &limit) && limit.Quota {
		wait := limit.RetryAfter
		if wait <= 0 {
			wait = time.Hour
		}
		s.Budget.BlockFor(wait)
		s.Log.Warn("source quota used up, on-demand lookups paused", "for", wait.Round(time.Minute))
		return
	}
	s.Log.Warn("source call failed", "err", err)
}
