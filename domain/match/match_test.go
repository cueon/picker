package match

import "testing"

func TestKey(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"공백과 대소문자", "  Bored  Ape Yacht Club ", "boredapeyachtclub"},
		{"전각 문자", "ＴＩＮＤＥＲ", "tinder"},
		{"괄호 설명 제거", "전지적 독자 시점 (웹소설)", "전지적독자시점"},
		{"특수문자 제거", "PEST / PESTEL 분석", "pestpestel분석"},
		{"점과 하이픈", "A.R. 라만", "ar라만"},
		{"빈 입력", "  ()  ", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Key(c.in); got != c.want {
				t.Fatalf("Key(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func testMatcher() *Matcher {
	brands := []Brand{
		{ID: Key("삼성전자"), Name: "삼성전자"},
		{ID: Key("넷플릭스"), Name: "넷플릭스"},
		{ID: Key("쿠팡플레이"), Name: "쿠팡플레이"},
		{ID: Key("쿠팡이츠"), Name: "쿠팡이츠"},
		{ID: Key("Spotify"), Name: "Spotify"},
	}
	aliases := NewAliases(map[string][]string{"삼성전자": {"삼성", "Samsung"}})
	return New(brands, aliases)
}

func TestFind(t *testing.T) {
	m := testMatcher()
	cases := []struct {
		name     string
		query    string
		kind     Kind
		brandID  string
		wantCand int
	}{
		{"정확 일치", "넷플릭스", Exact, Key("넷플릭스"), 0},
		{"대소문자 무시", "SPOTIFY", Exact, Key("Spotify"), 0},
		{"별칭", "Samsung", Alias, Key("삼성전자"), 0},
		{"별칭 한글", "삼성", Alias, Key("삼성전자"), 0},
		{"유일한 접두 일치", "넷플", Partial, Key("넷플릭스"), 0},
		{"여러 후보는 제안", "쿠팡", Suggest, "", 2},
		{"오타는 제안", "넷플릭수", Suggest, "", 1},
		{"브랜드 이름을 포함한 긴 입력은 제안", "넷플릭스 프리미엄", Suggest, "", 1},
		{"한 글자는 부분 일치 안 함", "넷", None, "", 0},
		{"없는 이름", "에어팟", None, "", 0},
		{"빈 입력", "   ", None, "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := m.Find(c.query)
			if got.Kind != c.kind {
				t.Fatalf("Find(%q).Kind = %s, want %s (%+v)", c.query, got.Kind, c.kind, got)
			}
			if c.brandID != "" && got.Brand.ID != c.brandID {
				t.Fatalf("brand = %q, want %q", got.Brand.ID, c.brandID)
			}
			if len(got.Candidates) != c.wantCand {
				t.Fatalf("candidates = %d, want %d (%+v)", len(got.Candidates), c.wantCand, got.Candidates)
			}
		})
	}
}

func TestSearchPrefixFirst(t *testing.T) {
	m := New([]Brand{
		{ID: Key("플레이쿠팡"), Name: "플레이쿠팡"},
		{ID: Key("쿠팡플레이"), Name: "쿠팡플레이"},
	}, nil)
	got := m.Search("쿠팡", 5)
	if len(got) != 2 || got[0].Name != "쿠팡플레이" {
		t.Fatalf("prefix hit must come first, got %+v", got)
	}
}

func TestNewAliasesIgnoresSelfAndEmpty(t *testing.T) {
	a := NewAliases(map[string][]string{"A": {"a", "  ", "B"}})
	if len(a) != 1 || a[Key("B")] != Key("A") {
		t.Fatalf("unexpected alias table: %+v", a)
	}
}
