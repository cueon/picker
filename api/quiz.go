package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"picker/application/snapshot"
	"picker/domain/quiz"
)

// kst is the clock the quiz follows, so a new quiz starts at midnight in Korea.
var kst = time.FixedZone("KST", 9*60*60)

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// quizCategories are the categories a question may be made from: things sold in
// shops that have a ranking this week.
func quizCategories(s *snapshot.State) []quiz.Category {
	if s.Directory == nil {
		return nil
	}
	var out []quiz.Category
	for _, c := range s.Directory.Categories() {
		if c.Brands > 0 && strings.HasPrefix(c.Key, "products-") {
			out = append(out, quiz.Category{Key: c.Key, Name: c.Name})
		}
	}
	return out
}

// quizToday gives the day's questions, without their answers. Everybody gets the
// same ones on the same day.
func (h *Handler) quizToday(w http.ResponseWriter, r *http.Request) {
	s := h.ready(w)
	if s == nil {
		return
	}
	date, qs := h.todaysQuiz(s)
	writeCached(w, r, struct {
		weeks
		Date      string          `json:"date"`
		Questions []quiz.Question `json:"questions"`
	}{weeksOf(s), date, qs}, shortMaxAge)
}

// todaysQuiz makes the questions of the day in Korea; the day is the seed.
func (h *Handler) todaysQuiz(s *snapshot.State) (string, []quiz.Question) {
	day := h.now().In(kst)
	seed, _ := strconv.ParseUint(day.Format("20060102"), 10, 64)
	qs := quiz.Today(s.Index, quizCategories(s), seed, quiz.Questions)
	if qs == nil {
		qs = []quiz.Question{}
	}
	return day.Format("2006-01-02"), qs
}

// quizAnswer says whether a pick was right and what the ranks are.
func (h *Handler) quizAnswer(w http.ResponseWriter, r *http.Request) {
	s := h.ready(w)
	if s == nil {
		return
	}
	q := r.URL.Query()
	ans, ok := quiz.Judge(s.Index, q.Get("category"), q.Get("a"), q.Get("b"), q.Get("pick"))
	if !ok {
		writeError(w, http.StatusNotFound, "이 문제는 지금 순위로 확인할 수 없어요. 새로고침해 주세요.")
		return
	}
	writeCached(w, r, ans, shortMaxAge)
}
