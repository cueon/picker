package place

import "testing"

func sample() Input {
	return Input{
		Slug: "places-cafes--seoul-seocho", Question: "서초 카페 추천해 줘", Week: "2026-12-20", From: "2026-11-29", To: "2026-12-20",
		Entities: []Entity{{"a", "이로"}, {"b", "리플렉트"}, {"c", "태양커피"}, {"d", "아무도 안 꼽음"}},
		Responses: []Response{
			{"m1", []string{"a", "b"}}, {"m2", []string{"a"}}, {"m3", []string{"a", "c"}}, {"m4", nil},
		},
		Cells: []Cell{
			{"a", "m1", 4, 4, 1.5}, {"a", "m2", 4, 2, 3},
			{"b", "m1", 4, 3, 2}, {"c", "m3", 4, 1, 5}, {"d", "m1", 4, 0, 0},
			{"c", "m2", 4, 3, 4}, // named often in earlier weeks, not in the latest answers
		},
	}
}

func TestSummarizeOrdersByAIsNamingItNowThenByFourWeekMentions(t *testing.T) {
	b := Summarize(sample(), 10)
	var names []string
	for _, v := range b.Venues {
		names = append(names, v.Name)
	}
	want := []string{"이로", "태양커피", "리플렉트"} // both named by one AI now; 4 mentions beat 3
	if len(names) != 3 || names[0] != want[0] || names[1] != want[1] || names[2] != want[2] {
		t.Fatalf("venues = %v, want %v (a place nobody named is left out)", names, want)
	}
	first := b.Venues[0]
	if first.Now != 3 || first.Mentions != 6 || first.Trials != 8 || first.MeanRank != 2 {
		t.Fatalf("first = %+v, want named by 3 now, 6 of 8 mentions, mean rank (1.5*4+3*2)/6 = 2", first)
	}
	if b.Asked != 4 || b.Week != "2026-12-20" || b.From != "2026-11-29" {
		t.Fatalf("board = %+v", b)
	}
}

func TestSummarizeKeepsOnlyTheTop(t *testing.T) {
	b := Summarize(sample(), 2)
	if len(b.Venues) != 2 || b.Venues[1].Name != "태양커피" {
		t.Fatalf("venues = %+v", b.Venues)
	}
}

func TestSummarizeIsEmptyNotNilWhenNothingWasNamed(t *testing.T) {
	b := Summarize(Input{Slug: "x"}, 5)
	if b.Venues == nil || len(b.Venues) != 0 {
		t.Fatalf("venues = %#v, want an empty list so it serialises as []", b.Venues)
	}
}
