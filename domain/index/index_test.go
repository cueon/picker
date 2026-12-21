package index

import (
	"testing"

	"picklist/domain/match"
	"picklist/domain/ranking"
)

func sample() []Entry {
	return []Entry{
		{Category: "ott", CategoryName: "영상 스트리밍 앱", Rank: 1, Name: "넷플릭스"},
		{Category: "ott", CategoryName: "영상 스트리밍 앱", Rank: 2, Name: "TVING"},
		{Category: "ott", CategoryName: "영상 스트리밍 앱", Rank: 3, Name: "쿠팡플레이"},
		{Category: "movie", CategoryName: "영화 앱", Rank: 1, Name: "넷플릭스"},
		{Category: "movie", CategoryName: "영화 앱", Rank: 2, Name: "TVING"},
		{Category: "sports", CategoryName: "스포츠 중계", Rank: 1, Name: "쿠팡플레이"},
		{Category: "sports", CategoryName: "스포츠 중계", Rank: 2, Name: "TVING"},
	}
}

func TestBuildGroupsByBrand(t *testing.T) {
	idx := Build(sample(), nil)
	if idx.Len() != 3 || idx.Categories() != 3 {
		t.Fatalf("brands=%d categories=%d, want 3 and 3", idx.Len(), idx.Categories())
	}
}

func TestCardSummary(t *testing.T) {
	idx := Build(sample(), nil)
	card, ok := idx.Card(match.Key("TVING"))
	if !ok {
		t.Fatal("TVING not found")
	}
	if card.Summary.Categories != 3 || card.Summary.FirstPlace != 0 {
		t.Fatalf("summary = %+v", card.Summary)
	}
	if got, want := card.Summary.AvgRank, 2.0; got != want {
		t.Fatalf("avg rank = %v, want %v", got, want)
	}
	if card.Appearances[0].Rank != 2 {
		t.Fatalf("appearances must be best-first: %+v", card.Appearances)
	}
}

func TestCoBrandsRankedBySharedCategories(t *testing.T) {
	idx := Build(sample(), nil)
	card, _ := idx.Card(match.Key("넷플릭스"))
	if len(card.CoBrands) != 2 {
		t.Fatalf("co-brands = %+v", card.CoBrands)
	}
	// TVING shares 2 categories with Netflix, 쿠팡플레이 shares 1.
	if card.CoBrands[0].Name != "TVING" || card.CoBrands[0].Shared != 2 {
		t.Fatalf("first co-brand = %+v", card.CoBrands[0])
	}
}

func TestAliasMergesRowsAndKeepsBestRank(t *testing.T) {
	aliases := match.NewAliases(map[string][]string{"삼성전자": {"삼성", "Samsung"}})
	idx := Build([]Entry{
		{Category: "tv", CategoryName: "TV", Rank: 3, Name: "삼성"},
		{Category: "tv", CategoryName: "TV", Rank: 1, Name: "Samsung"}, // same brand twice in one category
		{Category: "phone", CategoryName: "스마트폰", Rank: 2, Name: "삼성전자"},
	}, aliases)

	if idx.Len() != 1 {
		t.Fatalf("aliases must merge into one brand, got %d", idx.Len())
	}
	card, _ := idx.Card(match.Key("삼성전자"))
	if card.Summary.Categories != 2 || card.Appearances[0].Rank != 1 {
		t.Fatalf("card = %+v", card)
	}
}

func TestBuildIgnoresInvalidRows(t *testing.T) {
	idx := Build([]Entry{{Category: "a", CategoryName: "A", Rank: 0, Name: "무효"}, {Category: "a", CategoryName: "A", Rank: 1, Name: "  "}}, nil)
	if idx.Len() != 0 {
		t.Fatalf("invalid rows must be skipped, got %d brands", idx.Len())
	}
}

func TestUnknownBrand(t *testing.T) {
	if _, ok := Build(sample(), nil).Card("없음"); ok {
		t.Fatal("unknown brand must not produce a card")
	}
}

func TestTopReturnsBestRankedFirstAndHonoursLimit(t *testing.T) {
	idx := Build(sample(), nil)
	top, ok := idx.Top("ott", 2)
	if !ok || top.Name != "영상 스트리밍 앱" || len(top.Picks) != 2 {
		t.Fatalf("top = %+v ok=%v", top, ok)
	}
	if top.Picks[0].Name != "넷플릭스" || top.Picks[0].Rank != 1 || top.Picks[1].Name != "TVING" {
		t.Fatalf("picks = %+v", top.Picks)
	}
	if _, ok := idx.Top("nope", 3); ok {
		t.Fatal("unknown category must report ok=false")
	}
}

func TestBuildCarriesTrendToPicksAndCards(t *testing.T) {
	idx := Build([]Entry{
		{Category: "ott", CategoryName: "영상 스트리밍 앱", Rank: 1, Name: "넷플릭스", Trend: ranking.TrendUp, PrevRank: 2},
		{Category: "ott", CategoryName: "영상 스트리밍 앱", Rank: 2, Name: "TVING", Trend: ranking.TrendNew},
	}, nil)

	top, _ := idx.Top("ott", 2)
	if top.Picks[0].Trend != ranking.TrendUp || top.Picks[0].PrevRank != 2 || top.Picks[1].Trend != ranking.TrendNew {
		t.Fatalf("picks = %+v", top.Picks)
	}
	card, _ := idx.Card(match.Key("넷플릭스"))
	if a := card.Appearances[0]; a.Trend != ranking.TrendUp || a.PrevRank != 2 {
		t.Fatalf("appearance = %+v", a)
	}
}
