package situation

import "testing"

var findList = []Situation{
	{ID: "living-alone", Name: "자취 시작", Keywords: []string{"자취", "원룸", "독립"}},
	{ID: "school-start", Name: "입학 준비", Keywords: []string{"입학", "신학기", "새학기"}},
	{ID: "camping-start", Name: "캠핑 입문", Keywords: []string{"캠핑", "캠린이"}},
}

func ids(list []Situation) []string {
	out := []string{}
	for _, s := range list {
		out = append(out, s.ID)
	}
	return out
}

func TestFindMatchesNameKeywordAndPartsOfThem(t *testing.T) {
	for query, want := range map[string]string{
		"자취 시작":  "living-alone", // the name, with its space
		"자취시작":   "living-alone", // spaces do not matter
		"자취":     "living-alone", // a keyword
		"원룸":     "living-alone",
		"입학":     "school-start",
		"새학기":    "school-start",
		"캠핑":     "camping-start", // part of the name and a keyword
		"캠핑 입문":  "camping-start",
		"캠린이":    "camping-start",
		"자취 준비물": "living-alone", // contains the keyword "자취"
	} {
		got := Find(findList, query, 3)
		if len(got) == 0 || got[0].ID != want {
			t.Errorf("Find(%q) = %v, want %s first", query, ids(got), want)
		}
	}
}

func TestFindIgnoresWhatItDoesNotMean(t *testing.T) {
	for _, q := range []string{"", " ", "냉장고", "삼성전자", "강아지 간식", "시", "작"} {
		if got := Find(findList, q, 3); len(got) != 0 {
			t.Errorf("Find(%q) = %v, want nothing (one letter or an unrelated word)", q, ids(got))
		}
	}
}

func TestFindRanksAnExactNameFirstAndHonoursTheLimit(t *testing.T) {
	list := []Situation{
		{ID: "a", Name: "캠핑 입문 세트", Keywords: nil},
		{ID: "b", Name: "캠핑", Keywords: nil},
	}
	got := Find(list, "캠핑", 1)
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("got %v, want only the exact name b", ids(got))
	}
}
