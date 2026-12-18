package receipt

import (
	"fmt"
	"testing"

	"picklist/internal/index"
	"picklist/internal/match"
)

func fixtures() (*match.Matcher, *index.Index) {
	aliases := match.NewAliases(map[string][]string{"삼성전자": {"삼성", "Samsung"}})
	idx := index.Build([]index.Entry{
		{Category: "ott", CategoryName: "영상 스트리밍 앱", Rank: 1, Name: "넷플릭스"},
		{Category: "ott", CategoryName: "영상 스트리밍 앱", Rank: 3, Name: "쿠팡플레이"},
		{Category: "movie", CategoryName: "영화 앱", Rank: 2, Name: "넷플릭스"},
		{Category: "phone", CategoryName: "스마트폰", Rank: 1, Name: "삼성전자"},
	}, aliases)
	return match.New(idx.Brands(), aliases), idx
}

func TestBuildStatuses(t *testing.T) {
	m, idx := fixtures()
	got := Build([]string{"넷플릭스", "Samsung", "쿠팡", "넷플릭수", "에어팟"}, m, idx)

	want := []string{StatusMatched, StatusMatched, StatusMatched, StatusSuggest, StatusNone}
	for i, l := range got.Lines {
		if l.Status != want[i] {
			t.Fatalf("line %d (%s) = %s, want %s", i, l.Input, l.Status, want[i])
		}
	}
	if got.Summary.Matched != 3 || got.Summary.Total != 5 {
		t.Fatalf("summary = %+v", got.Summary)
	}
}

func TestMatchedLineUsesBestCategory(t *testing.T) {
	m, idx := fixtures()
	l := Build([]string{"넷플릭스"}, m, idx).Lines[0]
	if l.Best.Rank != 1 || l.Best.Category != "ott" || l.Categories != 2 {
		t.Fatalf("line = %+v best=%+v", l, l.Best)
	}
}

func TestSuggestionNeverCarriesARank(t *testing.T) {
	m, idx := fixtures()
	l := Build([]string{"넷플릭수"}, m, idx).Lines[0]
	if l.Best != nil || l.Brand != nil || len(l.Candidates) == 0 {
		t.Fatalf("an uncertain match must be a suggestion only: %+v", l)
	}
}

func TestBuildEmpty(t *testing.T) {
	m, idx := fixtures()
	if got := Build(nil, m, idx); len(got.Lines) != 0 || got.Summary.Total != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestCleanTrimsDedupesAndCaps(t *testing.T) {
	got := Clean([]string{" 넷플릭스 ", "", "  ", "NETFLIX", "넷 플릭스", "a"})
	// "넷플릭스" and "넷 플릭스" share a key, so only the first stays.
	if len(got) != 3 || got[0] != "넷플릭스" || got[1] != "NETFLIX" || got[2] != "a" {
		t.Fatalf("got %q", got)
	}
}

func TestCleanLimits(t *testing.T) {
	many := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		many = append(many, fmt.Sprintf("물건%c", rune('가'+i)))
	}
	if got := Clean(many); len(got) != MaxItems {
		t.Fatalf("count = %d, want %d", len(got), MaxItems)
	}
	long := make([]rune, MaxItemLength+25)
	for i := range long {
		long[i] = '가'
	}
	if got := Clean([]string{string(long)}); len([]rune(got[0])) != MaxItemLength {
		t.Fatalf("length = %d, want %d", len([]rune(got[0])), MaxItemLength)
	}
}
