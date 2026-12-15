package export

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Layout is public/data/form_layout.json: the printed pages of the workbook,
// in points from the top left corner (see scripts/extract_form_layout.py).
type Layout struct {
	Pages map[string]*layoutPage `json:"pages"`
}

type layoutPage struct {
	X      []float64             `json:"x"` // column edges
	Y      []float64             `json:"y"` // row edges
	HLines [][4]float64          `json:"hlines"`
	VLines [][4]float64          `json:"vlines"`
	Cells  map[string]layoutCell `json:"cells"`
	Footer [2]string             `json:"footer"`
}

type layoutCell struct {
	At     [2]int      `json:"at"` // first row, column (1-based)
	To     [2]int      `json:"to"` // last row, column
	Size   float64     `json:"s"`
	Bold   int         `json:"b"`
	Italic int         `json:"i"`
	Wrap   int         `json:"w"`
	H      string      `json:"h"`
	V      string      `json:"va"`
	Indent int         `json:"in"`
	Format string      `json:"nf"`
	Runs   []layoutRun `json:"runs"`
}

type layoutRun struct {
	Text   string  `json:"t"`
	Size   float64 `json:"s"`
	Bold   int     `json:"b"`
	Italic int     `json:"i"`
	Under  int     `json:"u"`
	Script int     `json:"v"` // 1 superscript, -1 subscript
}

// ParseLayout reads form_layout.json.
func ParseLayout(b []byte) (*Layout, error) {
	var l Layout
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("form layout: %w", err)
	}
	for _, p := range []string{PageHydrology, PageVegetation, PageSoil, PageVegCont, PagePrivacy} {
		if l.Pages[p] == nil || len(l.Pages[p].X) < 2 || len(l.Pages[p].Y) < 2 {
			return nil, fmt.Errorf("form layout: page %q is missing", p)
		}
	}
	return &l, nil
}

const (
	cellPad     = 2.2  // space between a cell's edge and its text
	lineSpacing = 1.28 // line height, in font sizes
	minBoxSize  = 6.5  // smallest type for remarks before they continue on a new page
	minLineSize = 5.0  // smallest type for a one-line field
)

// box is a cell's rectangle.
type box struct{ x1, y1, x2, y2 float64 }

func (p *layoutPage) box(c layoutCell) box {
	return box{p.X[c.At[1]-1], p.Y[c.At[0]-1], p.X[c.To[1]], p.Y[c.To[0]]}
}

// fieldNames label the form's free-text boxes on the continuation page.
var fieldNames = []struct{ page, ref, name string }{
	{PageHydrology, "B17", "Summary of Findings – Remarks"},
	{PageHydrology, "B43", "Hydrology – Recorded Data"},
	{PageHydrology, "B46", "Hydrology – Remarks"},
	{PageVegetation, "B45", "Vegetation – Remarks"},
	{PageSoil, "B40", "Soil – Remarks"},
}

// PDF prints the filled-in form.
func PDF(f *Form, l *Layout) ([]byte, error) {
	order := []string{PageHydrology, PageVegetation, PageSoil}
	if f.UsesVegCont() {
		order = append(order, PageVegCont)
	}
	var pages []*canvas
	tooLong := map[string]string{} // page!ref -> full text for the continuation page
	var bad strings.Builder
	for _, name := range order {
		lp := l.Pages[name]
		c := &canvas{}
		drawForm(c, lp)
		for _, ref := range sortedKeys(f.Cells[name]) {
			v := f.Cells[name][ref]
			if v.Blank() {
				continue
			}
			cell, ok := lp.Cells[ref]
			if !ok {
				return nil, fmt.Errorf("form layout: %s has no cell %s", name, ref)
			}
			bad.WriteString(unprintable(v.Text))
			if !drawValue(c, lp.box(cell), cell, display(v, cell.Format)) {
				tooLong[name+"!"+ref] = v.Text
			}
		}
		pages = append(pages, c)
	}
	if len(tooLong) > 0 {
		pages = append(pages, continuation(f, l, tooLong)...)
	}
	privacy := &canvas{}
	drawForm(privacy, l.Pages[PagePrivacy])
	pages = append(pages, privacy)
	if s := bad.String(); s != "" {
		f.warn("The PDF font has no match for: %s. They print as \"?\".", unprintable(s))
	}
	return writePDF(pages, f.Title)
}

// display formats a value as the workbook would.
func display(v Value, format string) string {
	if v.Num == nil {
		return printable(v.Text)
	}
	switch format {
	case "0":
		return fmt.Sprintf("%.0f", *v.Num)
	case "0.00":
		return fmt.Sprintf("%.2f", *v.Num)
	case "0.0%":
		return fmt.Sprintf("%.1f%%", *v.Num*100)
	}
	return number(math.Round(*v.Num*1e6) / 1e6)
}

// drawForm draws the blank page: rules, labels and footer.
func drawForm(c *canvas, p *layoutPage) {
	for _, h := range p.HLines {
		y := p.Y[int(h[0])]
		c.line(p.X[int(h[1])], y, p.X[int(h[2])], y, h[3])
	}
	for _, v := range p.VLines {
		x := p.X[int(v[0])]
		c.line(x, p.Y[int(v[1])], x, p.Y[int(v[2])], v[3])
	}
	for _, ref := range sortedKeys(p.Cells) {
		if cell := p.Cells[ref]; len(cell.Runs) > 0 {
			drawLabel(c, p.box(cell), cell)
		}
	}
	drawFooter(c, p)
}

func drawFooter(c *canvas, p *layoutPage) {
	const y, size = 769.5, 8
	left, right := p.X[0]+1, 576.5
	c.text(left, y, p.Footer[0], helveticaBold, size)
	c.text(right-textWidth(p.Footer[1], helvetica, size), y, p.Footer[1], helvetica, size)
}

// piece is a stretch of label text in one style.
type piece struct {
	text   string
	font   font
	size   float64
	under  bool
	script int
	width  float64
}

func newPiece(r layoutRun, text string) piece {
	p := piece{text: text, font: fontFor(r.Bold == 1, r.Italic == 1), size: r.Size, under: r.Under == 1, script: r.Script}
	if p.script != 0 {
		p.size *= 0.67
	}
	p.width = textWidth(p.text, p.font, p.size)
	return p
}

// layoutRuns breaks styled text into lines no wider than max (0 = no wrapping).
func layoutRuns(runs []layoutRun, max float64) [][]piece {
	lines := [][]piece{nil}
	width := 0.0
	newline := func() { lines = append(lines, nil); width = 0 }
	for _, r := range runs {
		for i, para := range strings.Split(printable(r.Text), "\n") {
			if i > 0 {
				newline()
			}
			if max == 0 {
				if para != "" {
					lines[len(lines)-1] = append(lines[len(lines)-1], newPiece(r, para))
				}
				continue
			}
			for _, word := range strings.SplitAfter(para, " ") {
				if word == "" {
					continue
				}
				p := newPiece(r, word)
				bare := textWidth(strings.TrimRight(word, " "), p.font, p.size)
				if width > 0 && width+bare > max {
					newline()
				}
				lines[len(lines)-1] = append(lines[len(lines)-1], p)
				width += p.width
			}
		}
	}
	return lines
}

// firstBaseline places a block of lines inside a box.
func firstBaseline(b box, valign string, lines int, size float64) float64 {
	height := float64(lines) * size * lineSpacing
	top := b.y2 - height - 0.2 // Excel's default is bottom
	switch valign {
	case "top":
		top = b.y1 + 0.8
	case "center":
		top = (b.y1 + b.y2 - height) / 2
	}
	return top + size
}

func startX(b box, align string, indent int, width float64) float64 {
	switch align {
	case "center", "centerContinuous":
		return (b.x1 + b.x2 - width) / 2
	case "right":
		return b.x2 - cellPad - width
	}
	return b.x1 + cellPad + float64(indent)*6.5
}

func drawLabel(c *canvas, b box, cell layoutCell) {
	max := 0.0
	if cell.Wrap == 1 {
		max = b.x2 - b.x1 - 2*cellPad + 1
	}
	lines := layoutRuns(cell.Runs, max)
	y := firstBaseline(b, cell.V, len(lines), cell.Size)
	for _, line := range lines {
		width := 0.0
		for _, p := range line {
			width += p.width
		}
		x := startX(b, cell.H, cell.Indent, width)
		for _, p := range line {
			base := y
			if p.script > 0 {
				base -= cell.Size * 0.48
			} else if p.script < 0 {
				base += cell.Size * 0.15
			}
			c.text(x, base, p.text, p.font, p.size)
			if p.under && strings.TrimSpace(p.text) != "" {
				c.line(x, y+1.1, x+p.width, y+1.1, 0.5)
			}
			x += p.width
		}
		y += cell.Size * lineSpacing
	}
}

// wrapText breaks plain text into lines, splitting words that are too long.
func wrapText(s string, f font, size, max float64) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			for textWidth(word, f, size) > max {
				cut := 0
				for i := range word {
					if i > 0 && textWidth(word[:i], f, size) > max {
						break
					}
					cut = i
				}
				if cut == 0 {
					break
				}
				if line != "" {
					out, line = append(out, line), ""
				}
				out, word = append(out, word[:cut]), word[cut:]
			}
			switch {
			case line == "":
				line = word
			case textWidth(line+" "+word, f, size) <= max:
				line += " " + word
			default:
				out, line = append(out, line), word
			}
		}
		out = append(out, line)
	}
	return out
}

// drawValue writes a field. It reports false if the text had to be cut short.
func drawValue(c *canvas, b box, cell layoutCell, s string) bool {
	face := fontFor(cell.Bold == 1, cell.Italic == 1)
	max := b.x2 - b.x1 - 2*cellPad
	size := cell.Size
	if cell.Wrap != 1 {
		s = strings.Join(strings.Fields(s), " ")
		max = b.x2 - b.x1 - 1.5 // Excel prints a single line right up to the edges
		for size > minLineSize && textWidth(s, face, size) > max {
			size -= 0.25
		}
		fits := textWidth(s, face, size) <= max
		if !fits {
			s = clip(s, face, size, max)
		}
		// Keep the baseline of the full-size text.
		y := firstBaseline(b, cell.V, 1, cell.Size)
		c.text(startX(b, cell.H, cell.Indent, textWidth(s, face, size)), y, s, face, size)
		return fits
	}

	var lines []string
	room := 0
	for ; ; size -= 0.5 {
		lines = wrapText(s, face, size, max)
		room = int((b.y2 - b.y1 - 1) / (size * lineSpacing))
		if len(lines) <= room || size <= minBoxSize {
			break
		}
	}
	fits := len(lines) <= room
	if !fits {
		lines = append(lines[:room-1:room-1], "(Continued: full text on the Remarks page.)")
	}
	y := firstBaseline(b, cell.V, len(lines), size)
	for _, line := range lines {
		c.text(b.x1+cellPad, y, line, face, size)
		y += size * lineSpacing
	}
	return fits
}

func clip(s string, f font, size, max float64) string {
	r := []rune(s)
	for len(r) > 0 && textWidth(string(r)+"…", f, size) > max {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// continuation prints the full text of fields that did not fit.
func continuation(f *Form, l *Layout, full map[string]string) []*canvas {
	const left, right, top, bottom, size = 36.0, 574.0, 52.0, 745.0, 9.0
	lp := l.Pages[PageHydrology]
	var pages []*canvas
	var c *canvas
	y := 0.0
	newPage := func() {
		c = &canvas{}
		pages = append(pages, c)
		c.text(left, top, "REMARKS (continued)", helveticaBold, 10)
		point := "Sampling Point: " + printable(f.Cells[PageHydrology]["AQ3"].Text)
		point = clipTo(point, helvetica, 8, 300)
		c.text(right-textWidth(point, helvetica, 8), top, point, helvetica, 8)
		c.line(left, top+5, right, top+5, 1.2)
		drawFooter(c, lp)
		y = top + 22
	}
	newPage()
	section := func(name, text string) {
		if y > bottom-3*size*lineSpacing {
			newPage()
		}
		c.text(left, y, name, helveticaBold, size)
		y += size * lineSpacing
		for _, line := range wrapText(printable(text), helvetica, size, right-left) {
			if y > bottom {
				newPage()
			}
			c.text(left, y, line, helvetica, size)
			y += size * lineSpacing
		}
		y += size
	}
	for _, fn := range fieldNames {
		key := fn.page + "!" + fn.ref
		if text, ok := full[key]; ok {
			section(fn.name, text)
			delete(full, key)
		}
	}
	for _, key := range sortedKeys(full) { // one-line fields cut short even at the smallest size
		page, ref, _ := strings.Cut(key, "!")
		section(fieldLabel(l.Pages[page], ref), full[key])
	}
	return pages
}

func clipTo(s string, f font, size, max float64) string {
	if textWidth(s, f, size) <= max {
		return s
	}
	return clip(s, f, size, max)
}

// fieldLabel finds the printed label just left of a field.
func fieldLabel(p *layoutPage, ref string) string {
	at := p.Cells[ref].At
	best, label := 0, "Field "+ref
	for _, c := range p.Cells {
		if c.At[0] == at[0] && c.At[1] < at[1] && c.At[1] > best && len(c.Runs) > 0 {
			best = c.At[1]
			label = ""
			for _, r := range c.Runs {
				label += r.Text
			}
		}
	}
	return strings.TrimSpace(label)
}
