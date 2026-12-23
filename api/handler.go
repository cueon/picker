// Package api serves the JSON endpoints and the embedded web UI.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"time"

	"picker/application/lookup"
	"picker/application/snapshot"
	"picker/domain/abroad"
	"picker/domain/place"
	"picker/domain/ranking"
	"picker/domain/receipt"
	"picker/domain/situation"
)

const (
	maxBodyBytes = 8 << 10
	maxQueryLen  = 60 // characters of a search; longer is cut, so a query cannot be used to fill the cache
)

// Provider returns the snapshot to answer with, or nil before the first one is ready.
type Provider interface{ Current() *snapshot.State }

// Lookup answers search and category pages; *lookup.Service implements it.
type Lookup interface {
	Search(ctx context.Context, query string) (lookup.SearchResult, error)
	Category(ctx context.Context, key string) (lookup.Page, error)
	// Topic makes a checklist on the spot for a searched word, and says which situation it made.
	Topic(ctx context.Context, query string) (situation.Situation, situation.Result, error)
	// StoredMatrices reads what is already stored, without calling the source.
	StoredMatrices(ctx context.Context, keys []string) map[string]ranking.Matrix
	// Warm fetches the missing matrices in the background and returns at once.
	Warm(keys []string)
	// Asked returns questions the AI services were asked about each category, from storage.
	Asked(keys []string, n int) map[string][]string
}

type Handler struct {
	State      Provider
	Situations []situation.Situation
	Lookup     Lookup           // nil disables search and category pages
	Limit      *Limiter         // applied to the routes that can cost a source call; nil means none
	Web        fs.FS            // static export of the web UI; may be nil in tests
	Now        func() time.Time // the clock the daily quiz follows; time.Now when nil
	Abroad     Abroad           // the answers in Japanese; nil leaves the comparison out
	Origins    *abroad.Origins  // which country a brand is from
	Places     Places           // the places the AI services name in each region; nil leaves them out
	Regions    []place.Region   // the regions we know the coordinates of
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /api/status", h.status)
	mux.HandleFunc("GET /api/situations", h.situations)
	mux.HandleFunc("GET /api/situations/{id}", h.situation)
	mux.HandleFunc("GET /api/situations/{id}/calendar.ics", h.calendar)
	if h.Lookup != nil {
		mux.HandleFunc("GET /api/search", h.Limit.limited(h.search))
		mux.HandleFunc("GET /api/categories/{key}", h.Limit.limited(h.category))
		mux.HandleFunc("GET /api/topics", h.Limit.limited(h.topic))
	}
	mux.HandleFunc("GET /api/abroad", h.abroad)
	mux.HandleFunc("GET /api/places", h.places)
	mux.HandleFunc("GET /api/places/{region}", h.placesOf)
	mux.HandleFunc("GET /og/{kind}/{name}", h.ogImage)
	mux.HandleFunc("GET /api/quiz", h.quizToday)
	mux.HandleFunc("GET /api/quiz/answer", h.quizAnswer)
	mux.HandleFunc("GET /api/brands/{id}", h.brand)
	mux.HandleFunc("POST /api/receipt", h.receipt)
	if h.Web != nil {
		mux.HandleFunc("GET /sitemap.xml", h.sitemap)
		mux.HandleFunc("GET /robots.txt", h.robots)
		mux.Handle("/", staticHandlerWith(h.Web, h.pageFor))
	}
	return mux
}

func (h *Handler) ready(w http.ResponseWriter) *snapshot.State {
	s := h.State.Current()
	if s == nil {
		writeError(w, http.StatusServiceUnavailable, "순위 데이터를 준비하는 중입니다. 잠시 후 다시 시도해 주세요.")
	}
	return s
}

// weeks says which snapshot an answer comes from and which earlier one its
// rank changes are measured against (omitted when there is none).
type weeks struct {
	Week     string `json:"week"`
	PrevWeek string `json:"prevWeek,omitempty"`
}

func weeksOf(s *snapshot.State) weeks { return weeks{s.Week, s.PrevWeek} }

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	s := h.State.Current()
	if s == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ready": false})
		return
	}
	writeCached(w, r, struct {
		Ready bool `json:"ready"`
		weeks
		Brands     int `json:"brands"`
		Categories int `json:"categories"`
	}{true, weeksOf(s), s.Index.Len(), s.Index.Categories()}, shortMaxAge)
}

func (h *Handler) situations(w http.ResponseWriter, r *http.Request) {
	type summary struct {
		situation.Situation
		Count int `json:"count"`
	}
	list := make([]summary, 0, len(h.Situations))
	for _, s := range h.Situations {
		list = append(list, summary{s, len(s.Items)})
	}
	writeCached(w, r, map[string]any{"situations": list}, dataMaxAge)
}

func (h *Handler) situation(w http.ResponseWriter, r *http.Request) {
	s := h.ready(w)
	if s == nil {
		return
	}
	id := r.PathValue("id")
	for _, sit := range h.Situations {
		if sit.ID != id {
			continue
		}
		res, maxAge := h.withAgreement(r.Context(), sit, situation.Build(sit, s.Index), dataMaxAge)
		writeCached(w, r, struct {
			weeks
			situation.Result
		}{weeksOf(s), res}, maxAge)
		return
	}
	writeError(w, http.StatusNotFound, "찾을 수 없는 상황이에요.")
}

// withAgreement adds what the AI services agree on, from the matrices already
// stored. When some are missing it starts fetching them in the background and
// asks for a quicker look-again, since the answer is not complete yet.
func (h *Handler) withAgreement(ctx context.Context, sit situation.Situation, res situation.Result, maxAge time.Duration) (situation.Result, time.Duration) {
	res = h.withJapanese(sit, res)
	if h.Lookup == nil {
		return res, maxAge
	}
	keys := categoryKeys(sit)
	res = situation.WithAgreement(res, sit, matrixSet(h.Lookup.StoredMatrices(ctx, keys)))
	asked := h.Lookup.Asked(keys, 1)
	for i := range res.Items {
		if i < len(sit.Items) {
			res.Items[i].Asked = asked[sit.Items[i].Category]
		}
	}
	if !res.AgreementReady {
		h.Lookup.Warm(keys)
		maxAge = shortMaxAge
	}
	return res, maxAge
}

// categoryKeys lists the categories a situation shows, each once.
func categoryKeys(s situation.Situation) []string {
	seen := map[string]bool{}
	var keys []string
	for _, it := range s.Items {
		if !seen[it.Category] {
			seen[it.Category] = true
			keys = append(keys, it.Category)
		}
	}
	return keys
}

// matrixSet lets a map of stored matrices answer situation.Matrices.
type matrixSet map[string]ranking.Matrix

func (m matrixSet) Matrix(key string) (ranking.Matrix, bool) { v, ok := m[key]; return v, ok }

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	q := []rune(r.URL.Query().Get("q"))
	if len(q) > maxQueryLen {
		q = q[:maxQueryLen]
	}
	res, err := h.Lookup.Search(r.Context(), string(q))
	if err != nil {
		writeLookupError(w, err)
		return
	}
	// A search that could not use the source may find more in a moment.
	maxAge := dataMaxAge
	if res.Limited {
		maxAge = shortMaxAge
	}
	writeCached(w, r, res, maxAge)
}

// topic answers a checklist made on the spot for the word in ?q=.
func (h *Handler) topic(w http.ResponseWriter, r *http.Request) {
	s := h.ready(w)
	if s == nil {
		return
	}
	q := []rune(r.URL.Query().Get("q"))
	if len(q) > maxQueryLen {
		q = q[:maxQueryLen]
	}
	sit, res, err := h.Lookup.Topic(r.Context(), string(q))
	if errors.Is(err, lookup.ErrNotFound) {
		writeError(w, http.StatusNotFound, "이 말로는 체크리스트를 만들지 못했어요. 다른 말로 검색해 보세요.")
		return
	}
	if err != nil {
		writeLookupError(w, err)
		return
	}
	// Some categories may be missing when the source could not be asked: look again soon.
	maxAge := dataMaxAge
	if res.Found < len(res.Items) {
		maxAge = shortMaxAge
	}
	// Like a written situation, the AI agreement is added once the matrices are stored.
	res, maxAge = h.withAgreement(r.Context(), sit, res, maxAge)
	if fresh := h.State.Current(); fresh != nil {
		s = fresh
	}
	writeCached(w, r, struct {
		weeks
		situation.Result
	}{weeksOf(s), res}, maxAge)
}

func (h *Handler) category(w http.ResponseWriter, r *http.Request) {
	page, err := h.Lookup.Category(r.Context(), r.PathValue("key"))
	if err != nil {
		writeLookupError(w, err)
		return
	}
	// A page with only the top three may become complete in a moment.
	maxAge := dataMaxAge
	if !page.Complete {
		maxAge = shortMaxAge
	}
	writeCached(w, r, page, maxAge)
}

func writeLookupError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, lookup.ErrNotReady):
		writeError(w, http.StatusServiceUnavailable, "순위 데이터를 준비하는 중입니다. 잠시 후 다시 시도해 주세요.")
	case errors.Is(err, lookup.ErrNotFound):
		writeError(w, http.StatusNotFound, "찾을 수 없는 카테고리예요.")
	default:
		writeError(w, http.StatusInternalServerError, "잠시 문제가 생겼어요. 다시 시도해 주세요.")
	}
}

func (h *Handler) brand(w http.ResponseWriter, r *http.Request) {
	s := h.ready(w)
	if s == nil {
		return
	}
	card, ok := s.Index.Card(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "이 브랜드는 AI 순위에서 찾지 못했어요.")
		return
	}
	writeCached(w, r, struct {
		weeks
		Card any `json:"card"`
	}{weeksOf(s), card}, dataMaxAge)
}

type receiptRequest struct {
	Items []string `json:"items"`
}

func (h *Handler) receipt(w http.ResponseWriter, r *http.Request) {
	s := h.ready(w)
	if s == nil {
		return
	}
	var req receiptRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "요청 형식이 올바르지 않아요.")
		return
	}
	items := receipt.Clean(req.Items)
	if len(items) == 0 {
		writeError(w, http.StatusBadRequest, "물건을 하나 이상 입력해 주세요.")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		weeks
		receipt.Receipt
	}{weeksOf(s), receipt.Build(items, s.Matcher, s.Index)})
}

// writeJSON sends an answer that must not be kept: an error, a receipt built
// from what one person typed, or a "not ready yet". Answers that may be kept go
// through writeCached.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
