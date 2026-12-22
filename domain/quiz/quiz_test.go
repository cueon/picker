package quiz

import (
	"fmt"
	"testing"

	"picker/domain/index"
)

type fakeRanker map[string][]index.Pick

func (f fakeRanker) Top(slug string, n int) (index.CategoryTop, bool) {
	p, ok := f[slug]
	if !ok {
		return index.CategoryTop{}, false
	}
	if len(p) > n {
		p = p[:n]
	}
	return index.CategoryTop{Slug: slug, Name: "이름 " + slug, Picks: p}, true
}

func picks(n int) []index.Pick {
	var out []index.Pick
	for i := 1; i <= n; i++ {
		out = append(out, index.Pick{Rank: i, BrandID: fmt.Sprintf("b%d", i), Name: fmt.Sprintf("브랜드%c%d", 'A'+rune(i%7), i)})
	}
	return out
}

func world() (fakeRanker, []Category) {
	r := fakeRanker{}
	var cats []Category
	for i := 0; i < 8; i++ {
		k := fmt.Sprintf("cat-%d", i)
		r[k] = picks(20)
		cats = append(cats, Category{Key: k, Name: k})
	}
	r["tiny"] = picks(4) // too few to be fair
	cats = append(cats, Category{Key: "tiny", Name: "tiny"}, Category{Key: "missing", Name: "missing"})
	return r, cats
}

func TestTodayIsTheSameForTheSameDayAndDiffersFromAnother(t *testing.T) {
	r, cats := world()
	a := Today(r, cats, 20261222, Questions)
	b := Today(r, cats, 20261222, Questions)
	if len(a) != Questions {
		t.Fatalf("got %d questions, want %d", len(a), Questions)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("the same day must give the same quiz: %+v vs %+v", a[i], b[i])
		}
	}
	other := Today(r, cats, 20261223, Questions)
	same := true
	for i := range a {
		if a[i] != other[i] {
			same = false
		}
	}
	if same {
		t.Fatal("another day should not repeat the whole quiz")
	}
}

func TestEveryQuestionHasARightAnswerAndOnlyFairCategoriesAreUsed(t *testing.T) {
	r, cats := world()
	seen := map[string]bool{}
	for _, q := range Today(r, cats, 7, Questions) {
		if q.Category == "tiny" || q.Category == "missing" {
			t.Fatalf("a category with too few brands or none is skipped: %s", q.Category)
		}
		if seen[q.Category] {
			t.Fatalf("a category is asked once a day: %s", q.Category)
		}
		seen[q.Category] = true
		ans, ok := Judge(r, q.Category, q.A.ID, q.B.ID, q.A.ID)
		if !ok || ans.ARank == ans.BRank {
			t.Fatalf("a question must be answerable: %+v %+v", q, ans)
		}
	}
}

func TestFewerCategoriesThanQuestionsGivesWhatItCan(t *testing.T) {
	r := fakeRanker{"only": picks(20)}
	if got := Today(r, []Category{{Key: "only", Name: "only"}}, 1, Questions); len(got) != 1 {
		t.Fatalf("got %d, want 1", len(got))
	}
	if got := Today(r, nil, 1, Questions); len(got) != 0 {
		t.Fatalf("no categories, no questions: %v", got)
	}
}

func TestJudgeSaysWhoWinsAndWhetherThePickWasRight(t *testing.T) {
	r := fakeRanker{"c": picks(20)}
	ans, ok := Judge(r, "c", "b9", "b2", "b2")
	if !ok || !ans.Correct || ans.Winner != "b2" || ans.ARank != 9 || ans.BRank != 2 {
		t.Fatalf("ans = %+v ok=%v", ans, ok)
	}
	if ans, _ := Judge(r, "c", "b9", "b2", "b9"); ans.Correct {
		t.Fatalf("the lower ranked brand is the wrong pick: %+v", ans)
	}
	for name, args := range map[string][4]string{
		"unknown category": {"x", "b1", "b2", "b1"},
		"pick not offered": {"c", "b1", "b2", "b3"},
		"brand not ranked": {"c", "b1", "zzz", "b1"},
	} {
		if _, ok := Judge(r, args[0], args[1], args[2], args[3]); ok {
			t.Errorf("%s should not be judged", name)
		}
	}
}

func TestSameNameBrandsAreNotPaired(t *testing.T) {
	if !same("Dyson", "Dyson V15") || !same("LG", "lg") || same("삼성", "LG") {
		t.Fatal("same() wrong")
	}
}
