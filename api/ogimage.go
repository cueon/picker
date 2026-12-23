package api

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"strings"
	"sync"

	"picker/domain/situation"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Pretendard Bold (SIL Open Font License 1.1, see assets/Pretendard-LICENSE.txt)
// draws the preview pictures, so Korean text needs nothing from the system.
//
//go:embed assets/Pretendard-Bold.otf
var pretendardBold []byte

const (
	ogWidth  = 1200
	ogHeight = 630
	ogMargin = 72
)

var (
	ogBg     = color.RGBA{0x15, 0x14, 0x0f, 0xff}
	ogInk    = color.RGBA{0xef, 0xec, 0xe3, 0xff}
	ogMuted  = color.RGBA{0xa8, 0xa2, 0x93, 0xff}
	ogAccent = color.RGBA{0x5c, 0xc2, 0xa0, 0xff}
)

var (
	ogFontOnce sync.Once
	ogFont     *opentype.Font
	ogFontErr  error
)

func ogFace(size float64) (font.Face, error) {
	ogFontOnce.Do(func() { ogFont, ogFontErr = opentype.Parse(pretendardBold) })
	if ogFontErr != nil {
		return nil, ogFontErr
	}
	return opentype.NewFace(ogFont, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

// wrap breaks text into lines no wider than max pixels, by characters, since
// Korean is not broken at spaces only. At most maxLines lines; the last gets an ellipsis.
func wrap(face font.Face, text string, max fixed.Int26_6, maxLines int) []string {
	var lines []string
	var cur []rune
	width := func(r []rune) fixed.Int26_6 { return font.MeasureString(face, string(r)) }
	for _, r := range text {
		if r == '\n' {
			lines = append(lines, string(cur))
			cur = nil
			continue
		}
		if width(append(cur, r)) > max && len(cur) > 0 {
			lines = append(lines, strings.TrimSpace(string(cur)))
			cur = nil
			if r == ' ' {
				continue
			}
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		lines = append(lines, strings.TrimSpace(string(cur)))
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		l := []rune(lines[maxLines-1])
		for len(l) > 0 && width(append(append([]rune{}, l...), '…')) > max {
			l = l[:len(l)-1]
		}
		lines[maxLines-1] = string(l) + "…"
	}
	return lines
}

func drawLines(img draw.Image, face font.Face, lines []string, x, y, step int, c color.Color) int {
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face}
	for _, l := range lines {
		d.Dot = fixed.P(x, y)
		d.DrawString(l)
		y += step
	}
	return y
}

// card is what a preview picture says.
type card struct {
	Title string   // the page's name
	Lines []string // what it holds, one short line each
	Foot  string   // the source line
}

// renderCard draws a 1200x630 picture: the title, a few lines and the source.
func renderCard(c card) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, ogWidth, ogHeight))
	draw.Draw(img, img.Bounds(), image.NewUniform(ogBg), image.Point{}, draw.Src)

	small, err := ogFace(30)
	if err != nil {
		return nil, err
	}
	title, err := ogFace(64)
	if err != nil {
		return nil, err
	}
	body, err := ogFace(38)
	if err != nil {
		return nil, err
	}
	max := fixed.I(ogWidth - 2*ogMargin)

	drawLines(img, small, []string{"Picker"}, ogMargin, 96, 0, ogAccent)
	y := drawLines(img, title, wrap(title, c.Title, max, 2), ogMargin, 200, 80, ogInk)
	y += 12
	for _, l := range c.Lines {
		if y > ogHeight-120 {
			break
		}
		y = drawLines(img, body, wrap(body, l, max, 1), ogMargin, y, 58, ogMuted)
	}
	drawLines(img, small, wrap(small, c.Foot, max, 1), ogMargin, ogHeight-56, 0, ogMuted)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ogCache keeps the pictures already drawn, by what they say. It is emptied when it
// grows past ogCacheMax, so a crawler walking every address cannot fill the memory.
const ogCacheMax = 400

var (
	ogMu    sync.Mutex
	ogStore = map[string][]byte{}
)

func ogCached(key string, draw func() (card, bool)) ([]byte, bool) {
	ogMu.Lock()
	b, ok := ogStore[key]
	ogMu.Unlock()
	if ok {
		return b, true
	}
	c, ok := draw()
	if !ok {
		return nil, false
	}
	b, err := renderCard(c)
	if err != nil {
		return nil, false
	}
	ogMu.Lock()
	if len(ogStore) >= ogCacheMax {
		ogStore = map[string][]byte{}
	}
	ogStore[key] = b
	ogMu.Unlock()
	return b, true
}

// ogImage answers GET /og/{kind}/{name}.png with a picture of that page: what
// it is called and its first lines. Only pages that exist get one.
func (h *Handler) ogImage(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), strings.TrimSuffix(r.PathValue("name"), ".png")
	st := h.State.Current()
	if st == nil || id == "" {
		http.NotFound(w, r)
		return
	}
	foot := "출처: GenRank.com, 기준 " + st.Week
	b, ok := ogCached(kind+"/"+id+"/"+st.Week, func() (card, bool) { return h.cardFor(kind, id, foot) })
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(b)
}

func (h *Handler) cardFor(kind, id, foot string) (card, bool) {
	st := h.State.Current()
	switch kind {
	case "situation":
		for _, sit := range h.Situations {
			if sit.ID != id {
				continue
			}
			c := card{Title: sit.Name + " 준비물", Foot: foot}
			c.Lines = append(c.Lines, "항목마다 AI가 가장 많이 추천한 브랜드")
			for _, it := range situation.Build(sit, st.Index).Items {
				if it.Found && len(it.Picks) > 0 {
					c.Lines = append(c.Lines, it.Label+": "+it.Picks[0].Name)
				}
			}
			return c, true
		}
	case "category":
		top, ok := st.Index.Top(id, 3)
		if !ok || len(top.Picks) == 0 {
			return card{}, false
		}
		c := card{Title: top.Name + " AI 추천 순위", Foot: foot}
		for _, p := range top.Picks {
			c.Lines = append(c.Lines, fmt.Sprintf("%d위 %s", p.Rank, p.Name))
		}
		return c, true
	case "brand":
		card2, ok := st.Index.Card(id)
		if !ok {
			return card{}, false
		}
		c := card{Title: card2.Name, Foot: foot}
		c.Lines = append(c.Lines, fmt.Sprintf("AI 추천 %d개 카테고리, 1위 %d곳", card2.Summary.Categories, card2.Summary.FirstPlace))
		for i, a := range card2.Appearances {
			if i >= 3 {
				break
			}
			c.Lines = append(c.Lines, fmt.Sprintf("%s %d위", a.CategoryName, a.Rank))
		}
		return c, true
	case "place":
		return h.placeCard(id, foot)
	case "abroad":
		page, _ := h.abroadPage(nil)
		c := card{Title: "AI도 자국 브랜드를 밀까요", Foot: foot}
		c.Lines = append(c.Lines, "한국어와 일본어로 물은 AI의 1위를 나란히")
		if hl := headline(page.Summary); hl != "" {
			c.Lines = append(c.Lines, fmt.Sprintf("한국어 1위가 한국 브랜드: %d개 중 %d개", page.Summary.KR.Classified, page.Summary.KR.Home))
			c.Lines = append(c.Lines, fmt.Sprintf("일본어 1위가 일본 브랜드: %d개 중 %d개", page.Summary.JP.Classified, page.Summary.JP.Home))
		}
		return c, true
	}
	return card{}, false
}
