package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The data changes once a week, so a browser or a CDN may keep an answer for a
// few minutes. The ETag lets it ask "has this changed?" afterwards and get a
// 304 with no body, which is the common case between two weekly runs.
const (
	dataMaxAge  = 5 * time.Minute  // rankings, situations, brand cards
	shortMaxAge = 30 * time.Second // answers that may improve in a moment
)

// writeCached sends v as JSON that may be kept for maxAge. If the caller
// already holds this exact answer (If-None-Match), it gets a 304 instead.
func writeCached(w http.ResponseWriter, r *http.Request, v any, maxAge time.Duration) {
	body, err := json.Marshal(v)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "잠시 문제가 생겼어요. 다시 시도해 주세요.")
		return
	}
	body = append(body, '\n')
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`

	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "public, max-age="+strconv.Itoa(int(maxAge.Seconds())))
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// etagMatches reports whether the If-None-Match header names this ETag. It
// accepts a list and weak validators, as proxies may rewrite them.
func etagMatches(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == "*" || candidate == etag {
			return true
		}
	}
	return false
}
