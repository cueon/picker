package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"picker/application/snapshot"
	"picker/domain/directory"
	"picker/domain/match"
	"picker/domain/ranking"
)

func quizState(t *testing.T) *snapshot.State {
	t.Helper()
	var rows []string
	for i := 1; i <= 14; i++ {
		rows = append(rows, fmt.Sprintf(`{"rank":%d,"name":"브랜드%c%d"}`, i, 'A'+rune(i%5), i))
	}
	payloads := map[string][]byte{}
	var cats []ranking.CategoryRef
	for _, k := range []string{"products-a", "products-b", "products-c", "products-d", "products-e", "services-x"} {
		payloads[k] = []byte(`{"category":"` + k + `","rankings":[` + strings.Join(rows, ",") + `]}`)
		cats = append(cats, ranking.CategoryRef{Key: k, Name: k, Brands: 14})
	}
	s, _ := snapshot.NewState("2026-W52", payloads, match.NewAliases(nil))
	s.Directory = directory.New(cats, nil)
	return s
}

func quizServer(t *testing.T, now time.Time) http.Handler {
	return (&Handler{State: fixedState{quizState(t)}, Now: func() time.Time { return now }}).Routes()
}

type quizBody struct {
	Date      string
	Questions []struct {
		Category string
		A, B     struct{ ID, Name string }
	}
}

func getQuiz(t *testing.T, h http.Handler) quizBody {
	t.Helper()
	rec := get(t, h, "/api/quiz")
	var out quizBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("status=%d err=%v body=%s", rec.Code, err, rec.Body)
	}
	return out
}

func TestQuizIsTheSameAllDayAndNeverAsksAboutAService(t *testing.T) {
	// 23:30 and 00:30 in Korea are the same day for the quiz only until midnight.
	late := getQuiz(t, quizServer(t, time.Date(2026, 12, 22, 23, 30, 0, 0, kst)))
	early := getQuiz(t, quizServer(t, time.Date(2026, 12, 22, 0, 30, 0, 0, kst)))
	if late.Date != "2026-12-22" || len(late.Questions) != 5 {
		t.Fatalf("quiz = %+v", late)
	}
	for i := range late.Questions {
		if late.Questions[i] != early.Questions[i] {
			t.Fatalf("one day, one quiz: %+v vs %+v", late.Questions[i], early.Questions[i])
		}
		if strings.HasPrefix(late.Questions[i].Category, "services-") {
			t.Fatalf("only things sold in shops are asked: %+v", late.Questions[i])
		}
	}
	next := getQuiz(t, quizServer(t, time.Date(2026, 12, 23, 0, 5, 0, 0, kst)))
	if next.Date != "2026-12-23" {
		t.Fatalf("a new day starts at midnight in Korea: %s", next.Date)
	}
}

func TestQuizQuestionsDoNotGiveTheAnswerAwayButTheAnswerRouteDoes(t *testing.T) {
	h := quizServer(t, time.Date(2026, 12, 22, 12, 0, 0, 0, kst))
	rec := get(t, h, "/api/quiz")
	if strings.Contains(rec.Body.String(), "rank") || strings.Contains(rec.Body.String(), "winner") {
		t.Fatalf("a question must not carry its answer: %s", rec.Body)
	}
	q := getQuiz(t, h).Questions[0]
	url := "/api/quiz/answer?category=" + q.Category + "&a=" + q.A.ID + "&b=" + q.B.ID + "&pick=" + q.A.ID
	var ans struct {
		Correct      bool
		Winner       string
		ARank, BRank int
	}
	rec = get(t, h, url)
	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ans)
	if ans.ARank == 0 || ans.BRank == 0 || ans.Correct != (ans.Winner == q.A.ID) {
		t.Fatalf("answer = %+v", ans)
	}
}

func TestQuizAnswerRejectsWhatIsNotAQuestion(t *testing.T) {
	h := quizServer(t, time.Now())
	for _, url := range []string{
		"/api/quiz/answer",
		"/api/quiz/answer?category=products-a&a=x&b=y&pick=x",
		"/api/quiz/answer?category=nope&a=b1&b=b2&pick=b1",
	} {
		if rec := get(t, h, url); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", url, rec.Code)
		}
	}
}
