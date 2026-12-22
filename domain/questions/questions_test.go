package questions

import (
	"fmt"
	"reflect"
	"testing"
)

// corpus has enough unrelated questions that a word seen in a few of them is rare.
func corpus() []Category {
	cats := []Category{
		{Key: "products-baby", Name: "유아 용품", Questions: []string{"유아 용품 추천해 줘"}},
		{Key: "products-baby-strollers", Name: "유모차 및 카시트", Parent: "products-baby", Questions: []string{
			"신생아부터 쓸 수 있는 회전형 카시트 추천해 줘", "쌍둥이 유모차 추천해 줘", "신생아 때 쓰는 절충형 유모차"}},
		{Key: "products-baby-cribs", Name: "유아 가구 및 아기침대", Parent: "products-baby", Questions: []string{
			"신생아 아기침대 추천해 줘", "범퍼 침대 추천해 줘"}},
		{Key: "products-baby-diapers", Name: "기저귀 및 물티슈", Parent: "products-baby", Questions: []string{
			"신생아 기저귀 사이즈 추천", "신혼부부가 미리 사 둘 기저귀"}},
		{Key: "products-home-bed", Name: "침구", Questions: []string{"신혼부부 이불 세트 추천해 줘", "여름 이불 추천해 줘"}},
		{Key: "products-home-dishes", Name: "식기", Questions: []string{"신혼집 그릇 세트 추천해 줘", "신혼부부 수저 세트"}},
		{Key: "products-home-decor", Name: "홈 데코", Questions: []string{"신혼집 인테리어 소품 추천해 줘", "거실 조명 추천해 줘"}},
	}
	for i := 0; i < 40; i++ {
		cats = append(cats, Category{
			Key:       fmt.Sprintf("products-filler-%d", i),
			Name:      fmt.Sprintf("기타 %d", i),
			Questions: []string{fmt.Sprintf("기타%d 제품 추천해 줘", i), fmt.Sprintf("가성비 좋은 기타%d는", i)},
		})
	}
	return cats
}

func keys(hits []Hit) []string {
	out := []string{}
	for _, h := range hits {
		out = append(out, h.Key)
	}
	return out
}

func TestSearchFindsEveryCategoryAskedAboutTheWord(t *testing.T) {
	got := keys(New(corpus()).Search("신생아", 6))
	want := map[string]bool{"products-baby-strollers": true, "products-baby-cribs": true, "products-baby-diapers": true}
	if len(got) != 3 {
		t.Fatalf("got %v, want the three categories asked about 신생아", got)
	}
	for _, k := range got {
		if !want[k] {
			t.Fatalf("unexpected %s in %v", k, got)
		}
	}
	// the one asked about it twice comes first
	if got[0] != "products-baby-strollers" {
		t.Fatalf("order = %v, want the stroller category (asked twice) first", got)
	}
}

func TestSearchCutsAWordDownToWhatTheQuestionsSay(t *testing.T) {
	// "신혼집" is asked about only in the pieces "신혼집 ..." and "신혼부부 ...": the longer word wins where it exists.
	got := keys(New(corpus()).Search("신혼집 꾸미기", 6))
	if len(got) == 0 || got[0] != "products-home-dishes" && got[0] != "products-home-decor" {
		t.Fatalf("got %v, want the two categories that mention 신혼집 first", got)
	}
}

func TestSearchKeepsTheNarrowerCategoryWhenTheParentMatchesToo(t *testing.T) {
	cats := corpus()
	cats[0].Questions = append(cats[0].Questions, "신생아 용품 뭐 사지")
	for _, k := range keys(New(cats).Search("신생아", 6)) {
		if k == "products-baby" {
			t.Fatal("the parent category must be dropped when its children match")
		}
	}
}

func TestSearchIgnoresWordsThatAreInAlmostEveryQuestion(t *testing.T) {
	if got := New(corpus()).Search("추천", 6); len(got) != 0 {
		t.Fatalf("a word in every question says nothing, got %v", got)
	}
}

func TestSearchDropsCategoriesFarBehindTheBestOne(t *testing.T) {
	cats := corpus()
	// a category that mentions 쌍둥이 once while another is asked about it many times
	cats[1].Questions = append(cats[1].Questions, "쌍둥이 유모차 2인용", "쌍둥이 카시트", "쌍둥이 아기띠", "쌍둥이 쌍둥이 유모차")
	cats[3].Questions = append(cats[3].Questions, "쌍둥이 기저귀")
	got := keys(New(cats).Search("쌍둥이", 6))
	if len(got) != 1 || got[0] != "products-baby-strollers" {
		t.Fatalf("got %v, want only the stroller category", got)
	}
}

func TestSearchOfNothingFindsNothing(t *testing.T) {
	ix := New(corpus())
	for _, q := range []string{"", " ", "것", "zzzz", "필요한 것"} {
		if got := ix.Search(q, 6); len(got) != 0 {
			t.Errorf("Search(%q) = %v", q, got)
		}
	}
	if (*Index)(nil).Search("신생아", 6) != nil || New(nil).Search("신생아", 6) != nil {
		t.Fatal("an empty index finds nothing and must not panic")
	}
}

func TestSearchIsSteadyAndHonoursTheLimit(t *testing.T) {
	ix := New(corpus())
	a, b := ix.Search("신생아", 2), ix.Search("신생아", 2)
	if !reflect.DeepEqual(a, b) || len(a) != 2 {
		t.Fatalf("a=%v b=%v", a, b)
	}
}

func TestIndexCountsWhatItHolds(t *testing.T) {
	ix := New(corpus())
	if ix.Len() != 47 || ix.Questions() == 0 {
		t.Fatalf("len=%d questions=%d", ix.Len(), ix.Questions())
	}
}

func TestNearestFindsWhatSearchDoesNot(t *testing.T) {
	ix := New([]Category{
		{Key: "a", Name: "고양이 사료", Questions: []string{"고양이 사료 추천", "어린 고양이가 먹는 사료"}},
		{Key: "b", Name: "노트북", Questions: []string{"대학생 노트북 추천"}},
	})
	if got := ix.Nearest("고양이", 5); len(got) == 0 || got[0].Key != "a" {
		t.Fatalf("nearest = %v", got)
	}
	// No word matches, but a letter pair does.
	if got := ix.Nearest("노트", 5); len(got) == 0 || got[0].Key != "b" {
		t.Fatalf("letter pairs = %v", got)
	}
	if got := ix.Nearest("zzzz", 5); got != nil {
		t.Fatalf("nothing shared should find nothing, got %v", got)
	}
	var none *Index
	if none.Nearest("고양이", 5) != nil {
		t.Fatal("nil index finds nothing")
	}
}

func TestSampleShowsAskedQuestionsShortOnesFirst(t *testing.T) {
	long := "이사를 앞두고 있는데 혼자 살기 시작하는 사람이 처음 살 때 가장 많이 추천받는 냉장고 브랜드와 용량 조건을 모두 알려 줘"
	ix := New([]Category{
		{Key: "fridge", Name: "냉장고", Questions: []string{long, "원룸 냉장고 추천해 줘", " ", "신혼 냉장고 추천"}},
		{Key: "none", Name: "없음"},
	})
	got := ix.Sample("fridge", 2)
	if len(got) != 2 || got[0] != "원룸 냉장고 추천해 줘" || got[1] != "신혼 냉장고 추천" {
		t.Fatalf("short questions come first, blanks are dropped: %v", got)
	}
	if got := ix.Sample("fridge", 5); len(got) != 3 || got[2] != long {
		t.Fatalf("the long one still comes last when asked for more: %v", got)
	}
	if ix.Sample("none", 2) != nil || ix.Sample("missing", 2) != nil || ix.Sample("fridge", 0) != nil {
		t.Fatal("nothing asked, unknown or zero means no questions")
	}
	var nilIx *Index
	if nilIx.Sample("fridge", 1) != nil {
		t.Fatal("a nil index has no questions")
	}
}
