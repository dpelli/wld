package export

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"unicode/utf16"
)

// Letter page in points.
const pageW, pageH = 612.0, 792.0

// font is one of the PDF standard fonts, which every viewer has.
type font int

const (
	helvetica font = iota
	helveticaBold
	helveticaOblique
	helveticaBoldOblique
	symbol // only for ≤ and ≥, which the text encoding lacks
)

var fontNames = []string{"Helvetica", "Helvetica-Bold", "Helvetica-Oblique", "Helvetica-BoldOblique", "Symbol"}

func fontFor(bold, italic bool) font {
	f := helvetica
	if bold {
		f = helveticaBold
	}
	if italic {
		f += 2
	}
	return f
}

// cp1252 holds the WinAnsi codes that differ from Latin-1.
var cp1252 = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89,
	'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95,
	'–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
}

// substitutes spells out common characters the standard fonts lack.
var substitutes = strings.NewReplacer(
	"′", "'", "″", "\"", "−", "-", "‐", "-", "‑", "-", "‒", "-", "―", "—", "⁄", "/", "∕", "/",
	"\u2002", " ", "\u2003", " ", "\u2009", " ", "\u202f", " ", "\u200b", "", "\u200d", "", "\ufeff", "", "\ufe0f", "",
	"≈", "~", "≠", "<>", "→", "->", "←", "<-", "✓", "X", "✔", "X", "☑", "X", "☐", "[ ]", "½", "½", "⅓", "1/3", "⅔", "2/3", "⅛", "1/8",
	"ā", "a", "ă", "a", "ą", "a", "ć", "c", "č", "c", "ď", "d", "đ", "d", "ē", "e", "ė", "e", "ę", "e", "ě", "e",
	"ğ", "g", "ī", "i", "ı", "i", "ł", "l", "Ł", "L", "ń", "n", "ň", "n", "ō", "o", "ő", "o", "ř", "r", "ś", "s",
	"ş", "s", "ș", "s", "ť", "t", "ț", "t", "ū", "u", "ů", "u", "ű", "u", "ź", "z", "ż", "z", "Č", "C", "Ś", "S", "Ż", "Z",
	"\t", "    ", "\r\n", "\n", "\r", "\n",
)

// glyph is one encoded character: its byte code and whether it needs Symbol.
func encodeRune(r rune) (code byte, sym, ok bool) {
	switch {
	case r >= 0x20 && r < 0x7F, r >= 0xA0 && r <= 0xFF:
		return byte(r), false, true
	case r == '≤':
		return 0xA3, true, true
	case r == '≥':
		return 0xB3, true, true
	}
	if b, found := cp1252[r]; found {
		return b, false, true
	}
	return '?', false, false
}

// printable replaces characters that cannot be printed with the closest match.
func printable(s string) string { return substitutes.Replace(s) }

// unprintable lists the characters of s that will print as "?".
func unprintable(s string) string {
	var out []rune
	for _, r := range printable(s) {
		if _, _, ok := encodeRune(r); !ok && r >= 0x20 && !strings.ContainsRune(string(out), r) {
			out = append(out, r)
		}
	}
	return string(out)
}

const symbolWidth = 549 // ≤ and ≥ in the Symbol font

// textWidth measures s in points.
func textWidth(s string, f font, size float64) float64 {
	widths := &helveticaWidths
	if f == helveticaBold || f == helveticaBoldOblique {
		widths = &helveticaBoldWidths
	}
	total := 0
	for _, r := range s {
		code, sym, _ := encodeRune(r)
		if sym {
			total += symbolWidth
		} else {
			total += widths[code-32]
		}
	}
	return float64(total) * size / 1000
}

// canvas collects one page's drawing operators. Its origin is the top left corner.
type canvas struct{ buf bytes.Buffer }

func (c *canvas) line(x1, y1, x2, y2, width float64) {
	fmt.Fprintf(&c.buf, "%.2f w %.2f %.2f m %.2f %.2f l S\n", width, x1, pageH-y1, x2, pageH-y2)
}

// text draws s with its baseline at y.
func (c *canvas) text(x, y float64, s string, f font, size float64) {
	var seg []byte
	segSym := false
	start := x
	flush := func() {
		if len(seg) == 0 {
			return
		}
		face := f
		if segSym {
			face = symbol
		}
		fmt.Fprintf(&c.buf, "BT /F%d %.2f Tf %.2f %.2f Td (", face, size, start, pageH-y)
		for _, b := range seg {
			switch {
			case b == '(' || b == ')' || b == '\\':
				c.buf.WriteByte('\\')
				c.buf.WriteByte(b)
			case b < 0x20 || b > 0x7E:
				fmt.Fprintf(&c.buf, "\\%03o", b)
			default:
				c.buf.WriteByte(b)
			}
		}
		c.buf.WriteString(") Tj ET\n")
		seg = seg[:0]
	}
	for _, r := range s {
		code, sym, _ := encodeRune(r)
		if sym != segSym {
			flush()
			start, segSym = x, sym
		}
		seg = append(seg, code)
		x += textWidth(string(r), f, size)
	}
	flush()
}

// pdfString encodes a document information string.
func pdfString(s string) string {
	var sb strings.Builder
	sb.WriteString("<FEFF")
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&sb, "%04X", u)
	}
	return sb.String() + ">"
}

// writePDF assembles the document.
func writePDF(pages []*canvas, title string) ([]byte, error) {
	var out bytes.Buffer
	var offsets []int
	object := func(body string) int {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
		return len(offsets)
	}
	out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")

	// Objects 1 and 2 are the catalog and the page tree, so pages can refer to it.
	firstPage := 3 + len(fontNames)
	kids := make([]string, len(pages))
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", firstPage+2*i)
	}
	object("<< /Type /Catalog /Pages 2 0 R /Lang (en-US) /ViewerPreferences << /DisplayDocTitle true >> >>")
	object(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pages), strings.Join(kids, " ")))
	var fonts strings.Builder
	for i, name := range fontNames {
		enc := " /Encoding /WinAnsiEncoding"
		if font(i) == symbol {
			enc = ""
		}
		n := object(fmt.Sprintf("<< /Type /Font /Subtype /Type1 /BaseFont /%s%s >>", name, enc))
		fmt.Fprintf(&fonts, "/F%d %d 0 R ", i, n)
	}
	for _, p := range pages {
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		if _, err := zw.Write(p.buf.Bytes()); err != nil {
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %g %g] /Resources << /Font << %s>> >> /Contents %d 0 R >>",
			pageW, pageH, fonts.String(), len(offsets)+2))
		object(fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", z.Len(), z.String()))
	}
	info := object(fmt.Sprintf("<< /Title %s /Subject %s >>", pdfString(title), pdfString("ENG FORM 6116-8, Northcentral and Northeast Region")))

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, info, xref)
	return out.Bytes(), nil
}
