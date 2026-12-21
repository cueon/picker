// Package api serves the JSON endpoints and the embedded web UI.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"picklist/application/lookup"
	"picklist/application/snapshot"
	"picklist/domain/receipt"
	"picklist/domain/situation"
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
}

type Handler struct {
	State      Provider
	Situations []situation.Situation
	Lookup     Lookup   // nil disables search and category pages
	Limit      *Limiter // applied to the routes that can cost a source call; nil means none
	Web        fs.FS    // static export of the web UI; may be nil in tests
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /api/status", h.status)
	mux.HandleFunc("GET /api/situations", h.situations)
	mux.HandleFunc("GET /api/situations/{id}", h.situation)
	if h.Lookup != nil {
		mux.HandleFunc("GET /api/search", h.Limit.limited(h.search))
		mux.HandleFunc("GET /api/categories/{key}", h.Limit.limited(h.category))
	}
	mux.HandleFunc("GET /api/brands/{id}", h.brand)
	mux.HandleFunc("POST /api/receipt", h.receipt)
	if h.Web != nil {
		mux.Handle("/", http.FileServerFS(h.Web))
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

func (h *Handler) status(w http.ResponseWriter, _ *http.Request) {
	s := h.State.Current()
	if s == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ready": false})
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Ready bool `json:"ready"`
		weeks
		Brands     int `json:"brands"`
		Categories int `json:"categories"`
	}{true, weeksOf(s), s.Index.Len(), s.Index.Categories()})
}

func (h *Handler) situations(w http.ResponseWriter, _ *http.Request) {
	type summary struct {
		situation.Situation
		Count int `json:"count"`
	}
	list := make([]summary, 0, len(h.Situations))
	for _, s := range h.Situations {
		list = append(list, summary{s, len(s.Items)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"situations": list})
}

func (h *Handler) situation(w http.ResponseWriter, r *http.Request) {
	s := h.ready(w)
	if s == nil {
		return
	}
	id := r.PathValue("id")
	for _, sit := range h.Situations {
		if sit.ID == id {
			writeJSON(w, http.StatusOK, struct {
				weeks
				situation.Result
			}{weeksOf(s), situation.Build(sit, s.Index)})
			return
		}
	}
	writeError(w, http.StatusNotFound, "찾을 수 없는 상황이에요.")
}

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
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) category(w http.ResponseWriter, r *http.Request) {
	page, err := h.Lookup.Category(r.Context(), r.PathValue("key"))
	if err != nil {
		writeLookupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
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
	writeJSON(w, http.StatusOK, struct {
		weeks
		Card any `json:"card"`
	}{weeksOf(s), card})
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
