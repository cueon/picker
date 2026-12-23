package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"picker/domain/abroad"
	"picker/domain/directory"
	"picker/domain/match"
	"picker/domain/place"
	"picker/domain/ranking"
	"picker/domain/situation"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAliases(t *testing.T) {
	a, err := LoadAliases(write(t, "삼성전자: [삼성, Samsung]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Resolve("SAMSUNG"); got != match.Key("삼성전자") {
		t.Fatalf("Resolve = %q", got)
	}
}

func TestLoadSituations(t *testing.T) {
	list, err := LoadSituations(write(t, `
- id: a
  name: 자취 시작
  desc: 설명
  items:
    - {label: 냉장고, category: fridge}
    - {label: 영상 스트리밍, category: ott, service: true}
`))
	if err != nil || len(list) != 1 || len(list[0].Items) != 2 {
		t.Fatalf("situations = %+v err=%v", list, err)
	}
	if list[0].Items[0].Service || !list[0].Items[1].Service {
		t.Fatalf("service flags = %+v", list[0].Items)
	}
}

func TestLoadSituationsRejectsBadData(t *testing.T) {
	cases := map[string]string{
		"id 없음":       "- name: x\n",
		"id 중복":       "- {id: a, name: x}\n- {id: a, name: y}\n",
		"항목에 카테고리 없음": "- id: a\n  name: x\n  items:\n    - {label: 냉장고}\n",
	}
	for name, body := range cases {
		if _, err := LoadSituations(write(t, body)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestLoadSlugsSkipsCommentsAndBlanks(t *testing.T) {
	got, err := LoadSlugs(write(t, "# 주석\n\n a \nb\n  # 또 주석\n"))
	if err != nil || len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("slugs = %v err=%v", got, err)
	}
}

func TestInvalidYAMLAndMissingFile(t *testing.T) {
	if _, err := LoadAliases(write(t, "a: [")); err == nil {
		t.Fatal("broken YAML must be an error")
	}
	if _, err := LoadSituations(filepath.Join(t.TempDir(), "none.yml")); err == nil {
		t.Fatal("missing file must be an error")
	}
}

func TestShippedSituationsLoad(t *testing.T) {
	list, err := LoadSituations("../../data/situations.yml")
	if err != nil || len(list) == 0 {
		t.Fatalf("data/situations.yml must load: %v (%d situations)", err, len(list))
	}
	for _, s := range list {
		if len(s.Items) == 0 {
			t.Fatalf("situation %q has no items", s.ID)
		}
	}
}

func TestLoadTerms(t *testing.T) {
	got, err := LoadTerms(write(t, "# 주석\n냉장고: [major]\n침대: [furniture, mattresses]\n"))
	if err != nil || len(got) != 2 || got["냉장고"][0] != "major" || len(got["침대"]) != 2 {
		t.Fatalf("terms = %v err=%v", got, err)
	}
}

func TestLoadTermsRejectsATermWithoutACategory(t *testing.T) {
	if _, err := LoadTerms(write(t, "냉장고: []\n")); err == nil {
		t.Fatal("a term that points nowhere must be an error")
	}
}

// The words people type for their dog reach the pet categories even with a space in them.
func TestShippedTermsReachThePetCategories(t *testing.T) {
	terms, err := LoadTerms("../../data/terms.yml")
	if err != nil {
		t.Fatal(err)
	}
	cats := []ranking.CategoryRef{
		{Key: "products-pets-dog-food", Name: "강아지 사료 및 간식", Level: 3, Brands: 400},
		{Key: "products-pets-toys", Name: "반려동물 장난감", Level: 3, Brands: 400},
		{Key: "products-pets-beds", Name: "반려동물 하우스, 이동장 및 배변용품", Level: 3, Brands: 400},
	}
	d := directory.New(cats, terms)
	for _, skipped := range d.Skipped() {
		if strings.HasPrefix(skipped, "강아지") {
			t.Fatalf("a dog term points at a missing category: %s", skipped)
		}
	}
	for query, want := range map[string]string{
		"강아지 간식":  "products-pets-dog-food",
		"강아지 장난감": "products-pets-toys",
		"강아지 침대":  "products-pets-beds",
	} {
		hits := d.Search(query, 3)
		if len(hits) == 0 || hits[0].Category.Key != want || hits[0].Via != directory.ViaTerm {
			t.Errorf("%q = %+v, want first hit %s via a term", query, hits, want)
		}
	}
}

// The words people type for the three situations reach them.
func TestShippedSituationKeywordsFindTheSituations(t *testing.T) {
	list, err := LoadSituations("../../data/situations.yml")
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		"자취":    "living-alone",
		"원룸":    "living-alone",
		"입학 준비": "school-start",
		"새학기":   "school-start",
		"캠핑":    "camping-start",
		"캠린이":   "camping-start",
	} {
		got := situation.Find(list, query, 3)
		if len(got) == 0 || got[0].ID != want {
			t.Errorf("%q found %v, want %s first", query, got, want)
		}
	}
	for _, q := range []string{"강아지 간식", "냉장고", "삼성전자"} {
		if got := situation.Find(list, q, 3); len(got) != 0 {
			t.Errorf("%q must not find a situation, got %v", q, got)
		}
	}
}

func TestLoadSituationsReadsAnchorAndLead(t *testing.T) {
	list, err := LoadSituations(write(t, "- id: a\n  name: A\n  anchor: 입주일\n  items:\n    - label: 냉장고\n      category: fridge\n      lead: 28\n"))
	if err != nil {
		t.Fatal(err)
	}
	if list[0].Anchor != "입주일" || list[0].Items[0].Lead != 28 {
		t.Fatalf("got %+v", list[0])
	}
}

func TestLoadSituationsRejectsABadLead(t *testing.T) {
	for name, content := range map[string]string{
		"negative":  "- id: a\n  name: A\n  anchor: d\n  items:\n    - {label: x, category: c, lead: -1}\n",
		"too long":  "- id: a\n  name: A\n  anchor: d\n  items:\n    - {label: x, category: c, lead: 400}\n",
		"no anchor": "- id: a\n  name: A\n  items:\n    - {label: x, category: c, lead: 5}\n",
	} {
		if _, err := LoadSituations(write(t, content)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestShippedSituationsAllHaveALeadAndAnAnchor(t *testing.T) {
	list, err := LoadSituations("../../data/situations.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.Market != "" {
			continue // a list to shop from in another country has no day to count back from
		}
		if s.Anchor == "" {
			t.Errorf("%s has no anchor", s.ID)
		}
		for _, it := range s.Items {
			if it.Lead == 0 && !it.Service {
				t.Errorf("%s: %s has no lead", s.ID, it.Label)
			}
		}
	}
}

func TestShippedOriginsTagRealNamesFromBothMarkets(t *testing.T) {
	table, err := LoadOrigins("../../data/origins.yml")
	if err != nil {
		t.Fatal(err)
	}
	o := abroad.NewOrigins(table)
	for name, want := range map[string]abroad.Country{
		"LG전자": abroad.Korea, "LG 스타일러": abroad.Korea, "삼성전자 20,000mAh 45W PD 배터리": abroad.Korea,
		"한샘": abroad.Korea, "코웨이 아이콘 정수기 3": abroad.Korea, "미닉스 더 플렌더 PRO": abroad.Korea,
		"パナソニック F-YEX120B": abroad.Japan, "象印": abroad.Japan, "西川": abroad.Japan, "昭和西川": abroad.Japan,
		"ほぼ日手帳 オリジナル": abroad.Japan, "パイロット「カクノ」": abroad.Japan, "モンベル": abroad.Japan,
		"Logicool G Pro X Superlight 2": abroad.Foreign, // contains "lg" but its own word is longer
		"Logitech MX Keys S":            abroad.Foreign,
		"Dyson":                         abroad.Foreign, "이케아": abroad.Foreign, "템퍼": abroad.Foreign,
		"Anker Eufy Robot Vacuum Omni E25": abroad.Foreign, "로보락 S10 MaxV Ultra": abroad.Foreign,
		"コールマン": abroad.Foreign, "Coleman ファイアーディスク": abroad.Foreign,
		"グラファイト グリル＆トースター（AGT-G13B / 4枚焼き）": abroad.Unknown, // not in the table, so not counted
	} {
		if got := o.Of(name); got != want {
			t.Errorf("Of(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestLoadOriginsRejectsAnUnknownCountryCode(t *testing.T) {
	if _, err := LoadOrigins(write(t, "XX: [a]\n")); err == nil {
		t.Fatal("want an error")
	}
}

func TestShippedJapanTripAsksTheJapaneseAnswerAndNeedsNoDay(t *testing.T) {
	list, err := LoadSituations("../../data/situations.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.ID != "japan-trip" {
			continue
		}
		if s.Market != "ja" || s.Anchor != "" || len(s.Items) < 8 {
			t.Errorf("japan-trip = market %q anchor %q items %d", s.Market, s.Anchor, len(s.Items))
		}
		return
	}
	t.Fatal("no japan-trip situation")
}

func TestShippedOriginsKnowTheJapanTripBrands(t *testing.T) {
	table, err := LoadOrigins("../../data/origins.yml")
	if err != nil {
		t.Fatal(err)
	}
	o := abroad.NewOrigins(table)
	for name, want := range map[string]abroad.Country{
		"パイロット「カクノ」": abroad.Japan, "ロキソニンS": abroad.Japan, "ミノン UVマイルドミルク": abroad.Japan,
		"후시딘": abroad.Korea, "농심 신라면": abroad.Korea, "타이레놀": abroad.Foreign, "ウエラトーン 2+1 クリームタイプ": abroad.Foreign,
	} {
		if got := o.Of(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestLoadRegionsRefusesADuplicateAndAPointOutsideKorea(t *testing.T) {
	for name, content := range map[string]string{
		"duplicate": "- {slug: a, name: A, lat: 37.5, lon: 127}\n- {slug: a, name: B, lat: 37.5, lon: 127}\n",
		"outside":   "- {slug: a, name: A, lat: 51.5, lon: -0.1}\n",
		"no name":   "- {slug: a, lat: 37.5, lon: 127}\n",
	} {
		if _, err := LoadRegions(write(t, content)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestShippedRegionsAreUsableAndEachKindHasAnAnswer(t *testing.T) {
	list, err := LoadRegions("../../data/regions.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) < 60 {
		t.Fatalf("regions = %d", len(list))
	}
	names := map[string]bool{}
	for _, r := range list {
		if names[r.Name] {
			t.Errorf("two regions are called %q, a visitor could not tell them apart", r.Name)
		}
		names[r.Name] = true
	}
	for _, k := range place.Kinds {
		if k.Key == "" || k.Label == "" {
			t.Errorf("kind %+v is incomplete", k)
		}
	}
}
