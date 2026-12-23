package abroad

import "testing"

func origins() *Origins {
	return NewOrigins(map[string][]string{
		"KR":  {"LG", "삼성", "한샘", "LG 스타일러"},
		"JP":  {"パナソニック", "西川", "コクヨ"},
		"ETC": {"Dyson", "이케아", "Anker"},
	})
}

func TestOfFindsTheCountryOfABrandInsideAProductName(t *testing.T) {
	o := origins()
	for name, want := range map[string]Country{
		"LG전자":                  Korea,
		"삼성 갤럭시 S26 울트라":        Korea,
		"パナソニック F-YEX120B":      Japan,
		"Dyson V15 Detect":      Foreign,
		"Anker Nano Power Bank": Foreign,
		"모르는 브랜드":               Unknown,
		"":                      Unknown,
	} {
		if got := o.Of(name); got != want {
			t.Errorf("Of(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestOfIgnoresCaseSpacesAndPunctuation(t *testing.T) {
	if got := origins().Of("d y s o n"); got != Foreign {
		t.Errorf("got %q", got)
	}
}

func TestShortWordsAreNotInTheTable(t *testing.T) {
	o := NewOrigins(map[string][]string{"KR": {"A"}})
	if got := o.Of("Apple"); got != Unknown {
		t.Errorf("a one-letter word matched: %q", got)
	}
}

func TestSummarizeCountsHomeBrandsAmongClassifiedFirstPlaces(t *testing.T) {
	o := origins()
	row := func(kr, jp string) Row {
		return Row{KR: Tag(o, []Pick{{1, kr, ""}}), JP: Tag(o, []Pick{{1, jp, ""}})}
	}
	rows := []Row{
		row("LG전자", "パナソニック"),               // both home
		row("한샘", "Dyson"),                  // KR home, JP abroad
		row("Dyson", "西川"),                  // KR abroad, JP home
		row("모르는", "コクヨ"),                   // KR unknown, JP home
		{KR: Tag(o, []Pick{{1, "삼성", ""}})}, // JP missing: skipped
	}
	s := Summarize(rows)
	if s.KR.Categories != 4 || s.KR.Classified != 3 || s.KR.Home != 2 {
		t.Errorf("KR = %+v", s.KR)
	}
	if s.JP.Categories != 4 || s.JP.Classified != 4 || s.JP.Home != 3 {
		t.Errorf("JP = %+v", s.JP)
	}
}
