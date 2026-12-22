package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"picker/domain/situation"
)

// calendarWindow is how far from today the anchor day may be: a typo in the
// year should not make a calendar of the wrong decade.
const (
	calendarPastDays   = 30
	calendarFutureYear = 2
)

// calendar answers GET /api/situations/{id}/calendar.ics?date=YYYY-MM-DD with an
// iCalendar file: one all-day event per item, placed Lead days before the date,
// carrying what the AI services recommend this week. It reads the stored
// snapshot only, so asking for it never calls GenRank.com. Subscribed from a
// phone calendar it refreshes, so the notes follow the weekly ranking.
func (h *Handler) calendar(w http.ResponseWriter, r *http.Request) {
	s := h.ready(w)
	if s == nil {
		return
	}
	var sit *situation.Situation
	for i := range h.Situations {
		if h.Situations[i].ID == r.PathValue("id") {
			sit = &h.Situations[i]
		}
	}
	if sit == nil || sit.Anchor == "" {
		writeError(w, http.StatusNotFound, "날짜로 펼칠 수 없는 상황이에요.")
		return
	}
	day, err := time.Parse("2006-01-02", r.URL.Query().Get("date"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "날짜를 2027-03-02 모양으로 적어 주세요.")
		return
	}
	today := h.now().In(kst)
	from := time.Date(today.Year(), today.Month(), today.Day()-calendarPastDays, 0, 0, 0, 0, time.UTC)
	to := time.Date(today.Year()+calendarFutureYear, today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if day.Before(from) || day.After(to) {
		writeError(w, http.StatusBadRequest, "한 달 전부터 2년 안의 날짜만 만들 수 있어요.")
		return
	}
	res := situation.Build(*sit, s.Index)
	body := buildICS(icsInput{
		ID: sit.ID, Name: sit.Name, Anchor: sit.Anchor, Day: day, Week: s.Week,
		Steps: situation.Schedule(res, day), Site: siteBase(r), Stamp: h.now(),
	})
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="picker-%s.ics"`, sit.ID))
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write([]byte(body))
}

// siteBase is the address the visitor used, for a link back from the calendar.
func siteBase(r *http.Request) string {
	scheme := "https"
	if strings.HasPrefix(r.Host, "localhost") || strings.HasPrefix(r.Host, "127.") {
		scheme = "http"
	}
	return scheme + "://" + r.Host
}

type icsInput struct {
	ID, Name, Anchor, Week, Site string
	Day                          time.Time
	Steps                        []situation.Step
	Stamp                        time.Time
}

// buildICS writes the calendar (RFC 5545): CRLF line ends, lines folded at 75
// bytes, all-day events with a reminder at 9 in the morning.
func buildICS(in icsInput) string {
	var lines []string
	add := func(l string) { lines = append(lines, l) }
	stamp := in.Stamp.UTC().Format("20060102T150405Z")
	day := func(t time.Time) string { return t.Format("20060102") }
	anchorDay := time.Date(in.Day.Year(), in.Day.Month(), in.Day.Day(), 0, 0, 0, 0, time.UTC)

	add("BEGIN:VCALENDAR")
	add("VERSION:2.0")
	add("PRODID:-//Picker//KO")
	add("CALSCALE:GREGORIAN")
	add("METHOD:PUBLISH")
	add("X-WR-CALNAME:" + escapeText(fmt.Sprintf("%s 준비 (%s %s)", in.Name, in.Anchor, anchorDay.Format("2006-01-02"))))
	add("REFRESH-INTERVAL;VALUE=DURATION:P1D")
	add("X-PUBLISHED-TTL:P1D")

	event := func(uid string, date time.Time, summary, desc string) {
		add("BEGIN:VEVENT")
		add("UID:" + uid + "@picker")
		add("DTSTAMP:" + stamp)
		add("DTSTART;VALUE=DATE:" + day(date))
		add("DTEND;VALUE=DATE:" + day(date.AddDate(0, 0, 1)))
		add("SUMMARY:" + escapeText(summary))
		if desc != "" {
			add("DESCRIPTION:" + escapeText(desc))
		}
		if in.Site != "" {
			add("URL:" + in.Site + "/situation/" + in.ID + "/")
		}
		add("TRANSP:TRANSPARENT")
		add("BEGIN:VALARM")
		add("ACTION:DISPLAY")
		add("DESCRIPTION:" + escapeText(summary))
		add("TRIGGER:PT9H")
		add("END:VALARM")
		add("END:VEVENT")
	}

	for _, st := range in.Steps {
		when := fmt.Sprintf("%s %d일 전", in.Anchor, st.Item.Lead)
		if st.Item.Lead == 0 {
			when = in.Anchor + " 당일"
		}
		event(fmt.Sprintf("%s-%s-%s", in.ID, st.Item.Category, day(anchorDay)), st.Date,
			fmt.Sprintf("%s 챙기기 (%s)", st.Item.Label, when), itemNotes(st.Item, in.Week))
	}
	event(fmt.Sprintf("%s-anchor-%s", in.ID, day(anchorDay)), anchorDay,
		fmt.Sprintf("%s: %s", in.Anchor, in.Name), "")
	add("END:VCALENDAR")

	var b strings.Builder
	for _, l := range lines {
		b.WriteString(fold(l))
		b.WriteString("\r\n")
	}
	return b.String()
}

// itemNotes is what an event says about its item: this week's top picks, where
// they come from and what the ranking is not.
func itemNotes(it situation.Item, week string) string {
	var parts []string
	if it.Found && len(it.Picks) > 0 {
		var picks []string
		for _, p := range it.Picks {
			picks = append(picks, fmt.Sprintf("%d위 %s", p.Rank, p.Name))
		}
		parts = append(parts, "AI 추천 "+strings.Join(picks, ", "))
		parts = append(parts, fmt.Sprintf("출처: GenRank.com, 기준 %s. 순위는 AI가 많이 추천한 정도이며 제품 품질이나 판매 순위가 아닙니다.", week))
	} else {
		parts = append(parts, "이번 주 순위가 아직 없어요.")
	}
	if it.Category != "" {
		parts = append(parts, genRankPage(it.Category))
	}
	parts = append(parts, "챙길 시점은 Picker가 정한 권장값입니다.")
	return strings.Join(parts, "\n")
}

// escapeText escapes a TEXT value as RFC 5545 asks.
func escapeText(s string) string {
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`)
	return r.Replace(s)
}

// fold breaks a line into pieces of at most 75 bytes, each continuation
// starting with a space, never inside a multi-byte character.
func fold(line string) string {
	const max = 75
	if len(line) <= max {
		return line
	}
	var b strings.Builder
	limit := max
	for len(line) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		b.WriteString(line[:cut])
		b.WriteString("\r\n ")
		line = line[cut:]
		limit = max - 1
	}
	b.WriteString(line)
	return b.String()
}
