package situation

import (
	"testing"

	"picklist/domain/index"
	"picklist/domain/ranking"
)

type fakeRanker map[string]index.CategoryTop

func (f fakeRanker) Top(slug string, n int) (index.CategoryTop, bool) {
	top, ok := f[slug]
	if ok && len(top.Picks) > n {
		top.Picks = top.Picks[:n]
	}
	return top, ok
}

func TestBuildKeepsEveryItemAndMarksMissingOnes(t *testing.T) {
	r := fakeRanker{
		"fridge": {Name: "냉장고", Picks: []index.Pick{
			{Rank: 1, BrandID: "a", Name: "삼성전자"}, {Rank: 2, BrandID: "b", Name: "LG"},
			{Rank: 3, BrandID: "c", Name: "위니아"}, {Rank: 4, BrandID: "d", Name: "캐리어"},
		}},
	}
	s := Situation{ID: "s", Name: "자취", Items: []SituationItem{
		{Label: "냉장고", Category: "fridge"},
		{Label: "전자레인지", Category: "missing"},
		{Label: "영상 스트리밍", Category: "ott", Service: true},
	}}

	got := Build(s, r)

	if len(got.Items) != 3 {
		t.Fatalf("items = %d, want 3 (missing ones must stay)", len(got.Items))
	}
	if got.Found != 1 || !got.Items[0].Found || got.Items[1].Found {
		t.Fatalf("found flags wrong: %+v", got)
	}
	if n := len(got.Items[0].Picks); n != PicksPerItem {
		t.Fatalf("picks = %d, want %d", n, PicksPerItem)
	}
	if got.Items[1].Picks == nil {
		t.Fatal("picks must be an empty list, not null, for the JSON consumer")
	}
	if !got.Items[2].Service {
		t.Fatal("service flag must be carried through")
	}
}

func TestFavoritesAreBrandsInSeveralItems(t *testing.T) {
	r := fakeRanker{
		"fridge": {Name: "냉장고", Picks: []index.Pick{
			{Rank: 1, BrandID: "samsung", Name: "삼성전자"}, {Rank: 2, BrandID: "lg", Name: "LG전자"}, {Rank: 3, BrandID: "winia", Name: "위니아"},
		}},
		"washer": {Name: "세탁기", Picks: []index.Pick{
			{Rank: 1, BrandID: "lg", Name: "LG전자"}, {Rank: 2, BrandID: "samsung", Name: "삼성전자"}, {Rank: 3, BrandID: "bosch", Name: "보쉬"},
		}},
		"tv": {Name: "TV", Picks: []index.Pick{
			{Rank: 1, BrandID: "samsung", Name: "삼성전자"}, {Rank: 2, BrandID: "lg", Name: "LG전자"}, {Rank: 3, BrandID: "tcl", Name: "TCL"},
		}},
	}
	s := Situation{ID: "s", Name: "자취", Items: []SituationItem{
		{Label: "냉장고", Category: "fridge"}, {Label: "세탁기", Category: "washer"}, {Label: "TV", Category: "tv"},
	}}

	got := Build(s, r).Favorites

	if len(got) != 2 {
		t.Fatalf("favorites = %+v, want 2 (winia, bosch, tcl appear once and must not count)", got)
	}
	// Both appear in all 3 items; Samsung's ranks (1+2+1) beat LG's (2+1+2).
	if got[0].Name != "삼성전자" || got[0].Count != 3 || got[1].Name != "LG전자" || got[1].Count != 3 {
		t.Fatalf("favorites = %+v", got)
	}
}

func TestNoFavoritesWhenNothingRepeats(t *testing.T) {
	r := fakeRanker{
		"a": {Name: "A", Picks: []index.Pick{{Rank: 1, BrandID: "x", Name: "X"}}},
		"b": {Name: "B", Picks: []index.Pick{{Rank: 1, BrandID: "y", Name: "Y"}}},
	}
	s := Situation{ID: "s", Items: []SituationItem{{Label: "A", Category: "a"}, {Label: "B", Category: "b"}}}
	got := Build(s, r).Favorites
	if got == nil || len(got) != 0 {
		t.Fatalf("favorites = %#v, want an empty list (not null) for the JSON consumer", got)
	}
}

// agreement ---------------------------------------------------------------

type fakeMatrices map[string]ranking.Matrix

func (f fakeMatrices) Matrix(key string) (ranking.Matrix, bool) { m, ok := f[key]; return m, ok }

// matrixOf builds a matrix with 4 scored AIs; each row says how many of them name the brand.
func matrixOf(rows map[string]int) ranking.Matrix {
	m := ranking.Matrix{}
	ids := []string{"openai/a", "anthropic/b", "google/gemini-c", "serpapi/naver-ai-overview"}
	for _, id := range ids {
		m.Surfaces = append(m.Surfaces, ranking.Surface{ModelID: id, Name: id, Role: "scored"})
	}
	for name, n := range rows {
		row := ranking.MatrixRow{Name: name}
		for i, id := range ids {
			mentions := 0
			if i < n {
				mentions = 3
			}
			row.Cells = append(row.Cells, ranking.Cell{ModelID: id, Trials: 32, Mentions: mentions})
		}
		m.Rows = append(m.Rows, row)
	}
	return m
}

func agreementFixture() (Situation, Ranker) {
	r := fakeRanker{
		"fridge": {Name: "냉장고", Picks: []index.Pick{
			{Rank: 1, BrandID: "lg", Name: "LG전자"}, {Rank: 2, BrandID: "samsung", Name: "삼성전자"}, {Rank: 3, BrandID: "winia", Name: "위니아"},
		}},
		"vacuum": {Name: "청소기", Picks: []index.Pick{
			{Rank: 1, BrandID: "roborock", Name: "로보락"}, {Rank: 2, BrandID: "dyson", Name: "Dyson"},
		}},
	}
	s := Situation{ID: "s", Items: []SituationItem{{Label: "냉장고", Category: "fridge"}, {Label: "청소기", Category: "vacuum"}}}
	return s, r
}

func TestWithAgreementListsUnanimousAndSplitPicks(t *testing.T) {
	s, r := agreementFixture()
	got := WithAgreement(Build(s, r), s, fakeMatrices{
		"fridge": matrixOf(map[string]int{"LG전자": 4, "삼성전자": 3, "위니아": 1}),
		"vacuum": matrixOf(map[string]int{"로보락": 4, "Dyson": 2}),
	})

	if !got.AgreementReady || len(got.AIs) != 4 {
		t.Fatalf("ready=%v ais=%d", got.AgreementReady, len(got.AIs))
	}
	if len(got.Unanimous) != 2 || got.Unanimous[0].Name != "LG전자" || got.Unanimous[1].Name != "로보락" {
		t.Fatalf("unanimous = %+v", got.Unanimous)
	}
	// 위니아 (1 of 4) and Dyson (2 of 4) are named by half or fewer; the more divided one comes first.
	if len(got.Split) != 2 || got.Split[0].Name != "위니아" || got.Split[1].Name != "Dyson" {
		t.Fatalf("split = %+v", got.Split)
	}
	if len(got.Unanimous[0].Cells) == 0 {
		t.Fatalf("a highlight carries what each AI said: %+v", got.Unanimous[0])
	}
	for _, h := range got.Unanimous {
		if h.Count != h.Total {
			t.Fatalf("a unanimous pick must have every AI: %+v", h)
		}
	}
	if a := got.Items[0].Agreement["samsung"]; a.Count != 3 || a.Total != 4 {
		t.Fatalf("a brand that is neither unanimous nor split still has its numbers: %+v", a)
	}
}

func TestWithAgreementIsNotReadyUntilEveryMatrixIsKnown(t *testing.T) {
	s, r := agreementFixture()
	got := WithAgreement(Build(s, r), s, fakeMatrices{"fridge": matrixOf(map[string]int{"LG전자": 4})})
	if got.AgreementReady {
		t.Fatal("the vacuum matrix is missing, so it is not ready")
	}
	if len(got.Items[1].Agreement) != 0 || len(got.Unanimous) != 1 {
		t.Fatalf("what is known is still shown: %+v / %+v", got.Items[1].Agreement, got.Unanimous)
	}
}

func TestWithAgreementIgnoresItemsWithoutARankingAndKeepsListsAsArrays(t *testing.T) {
	s := Situation{ID: "s", Items: []SituationItem{{Label: "없음", Category: "missing"}}}
	got := WithAgreement(Build(s, fakeRanker{}), s, fakeMatrices{})
	if !got.AgreementReady {
		t.Fatal("an item without a ranking cannot wait for a matrix")
	}
	if got.Unanimous == nil || got.Split == nil {
		t.Fatal("lists must be empty arrays, not null, for the JSON consumer")
	}
}

func TestWithAgreementCapsTheLists(t *testing.T) {
	picks := make([]index.Pick, 0, 3)
	rows := map[string]int{}
	for i, n := range []string{"가", "나", "다"} {
		picks = append(picks, index.Pick{Rank: i + 1, BrandID: n, Name: n})
		rows[n] = 4
	}
	r := fakeRanker{}
	var items []SituationItem
	ms := fakeMatrices{}
	for _, k := range []string{"a", "b", "c"} {
		r[k] = index.CategoryTop{Name: k, Picks: picks}
		items = append(items, SituationItem{Label: k, Category: k})
		ms[k] = matrixOf(rows)
	}
	s := Situation{Items: items}
	if got := WithAgreement(Build(s, r), s, ms); len(got.Unanimous) != maxHighlights {
		t.Fatalf("unanimous = %d, want it capped at %d", len(got.Unanimous), maxHighlights)
	}
}
