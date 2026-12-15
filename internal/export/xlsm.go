package export

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// sheetParts maps form pages to their worksheet part in the workbook.
var sheetParts = map[string]string{
	PageHydrology:  "xl/worksheets/sheet1.xml",
	PageVegetation: "xl/worksheets/sheet2.xml",
	PageSoil:       "xl/worksheets/sheet3.xml",
	PageVegCont:    "xl/worksheets/sheet4.xml",
}

// lastFormRow is the last row of any printed page. Rows below hold only lookup
// tables and helper formulas, so they are copied without being read.
const lastFormRow = 54

const calcChainPart = "xl/calcChain.xml"

// Xlsm fills in the official workbook. It edits only the form's cells inside the
// template package; macros, form controls, protection, comments, styles and the
// plant list are copied byte for byte.
func Xlsm(f *Form, template []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(template), int64(len(template)))
	if err != nil {
		return nil, fmt.Errorf("the blank USACE workbook could not be read: %w", err)
	}
	edits := map[string]func([]byte) ([]byte, error){
		"xl/workbook.xml":            func(b []byte) ([]byte, error) { return patchWorkbook(b, !f.UsesVegCont()) },
		"xl/_rels/workbook.xml.rels": dropElement(`<Relationship [^>]*Target="calcChain\.xml"[^>]*/>`),
		"[Content_Types].xml":        dropElement(`<Override [^>]*PartName="/xl/calcChain\.xml"[^>]*/>`),
	}
	for page, part := range sheetParts {
		cells := f.Cells[page]
		values := make(map[string]sheetCell, len(cells)+2)
		for ref, v := range cells {
			values[ref] = sheetCell{Value: v}
		}
		if page == PageVegetation {
			// Linked cells of the two "do not calculate" check boxes.
			for ref, on := range map[string]bool{"BN3": f.SkipDominanceTest, "BN11": f.SkipPrevalenceIndex} {
				if on {
					values[ref] = sheetCell{isTrue: true}
				}
			}
		}
		if len(values) > 0 {
			edits[part] = func(b []byte) ([]byte, error) { return patchSheet(b, values) }
		}
	}
	if f.SkipDominanceTest {
		edits["xl/ctrlProps/ctrlProp1.xml"] = checkControl
	}
	if f.SkipPrevalenceIndex {
		edits["xl/ctrlProps/ctrlProp2.xml"] = checkControl
	}

	var out bytes.Buffer
	out.Grow(len(template) + 64<<10)
	zw := zip.NewWriter(&out)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, 4) // fast enough for a phone, close to the original size
	})
	for _, zf := range zr.File {
		if zf.Name == calcChainPart {
			continue // lists formula cells; Excel rebuilds it
		}
		edit, ok := edits[zf.Name]
		if !ok {
			if err := zw.Copy(zf); err != nil {
				return nil, err
			}
			continue
		}
		delete(edits, zf.Name)
		data, err := readPart(zf)
		if err != nil {
			return nil, err
		}
		if data, err = edit(data); err != nil {
			return nil, fmt.Errorf("%s: %w", zf.Name, err)
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: zf.Name, Method: zip.Deflate, Modified: zf.Modified})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	for name := range edits {
		return nil, fmt.Errorf("the blank USACE workbook has no part %s", name)
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func readPart(zf *zip.File) ([]byte, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	var buf bytes.Buffer
	buf.Grow(int(zf.UncompressedSize64) + bytes.MinRead)
	if _, err := buf.ReadFrom(rc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// replaceOnce replaces the only match of re and fails if there isn't exactly one.
func replaceOnce(b []byte, re *regexp.Regexp, repl string) ([]byte, error) {
	if n := len(re.FindAllIndex(b, 2)); n != 1 {
		return nil, fmt.Errorf("expected one match of %s, found %d", re, n)
	}
	return re.ReplaceAll(b, []byte(repl)), nil
}

func dropElement(pattern string) func([]byte) ([]byte, error) {
	re := regexp.MustCompile(pattern)
	return func(b []byte) ([]byte, error) { return replaceOnce(b, re, "") }
}

var (
	calcPrRe   = regexp.MustCompile(`<calcPr ([^>]*?)/>`)
	contRe     = regexp.MustCompile(`(<sheet name="Vegetation Continued" sheetId="\d+")( state="\w+")?`)
	controlRe  = regexp.MustCompile(`(objectType="CheckBox")`)
	cellRefRe  = regexp.MustCompile(`^[A-Z]{1,3}[0-9]+$`)
	sharedIdRe = regexp.MustCompile(` si="(\d+)"`)
)

// patchWorkbook makes Excel recalculate on opening and shows or hides the
// Vegetation Continued sheet.
func patchWorkbook(b []byte, hideCont bool) ([]byte, error) {
	b, err := replaceOnce(b, calcPrRe, `<calcPr $1 fullCalcOnLoad="1"/>`)
	if err != nil {
		return nil, err
	}
	state := `$1`
	if hideCont {
		state = `$1 state="hidden"`
	}
	return replaceOnce(b, contRe, state)
}

func checkControl(b []byte) ([]byte, error) {
	return replaceOnce(b, controlRe, `$1 checked="Checked"`)
}

// sheetCell is the new content of one worksheet cell.
type sheetCell struct {
	Value
	isTrue bool // boolean TRUE
}

// rawCell is one <c> element of the source XML.
type rawCell struct {
	ref        string
	open       string // attributes of the start tag
	body       []byte // between the tags; nil when self-closing
	start, end int
}

// nextCell finds the next <c> element at or after from.
func nextCell(b []byte, from int) (rawCell, bool) {
	i := bytes.Index(b[from:], []byte(`<c r="`))
	if i < 0 {
		return rawCell{}, false
	}
	c := rawCell{start: from + i}
	gt := bytes.IndexByte(b[c.start:], '>')
	if gt < 0 {
		return rawCell{}, false
	}
	tagEnd := c.start + gt
	attrs := b[c.start+3 : tagEnd]
	if attrs[len(attrs)-1] == '/' {
		attrs = attrs[:len(attrs)-1]
		c.end = tagEnd + 1
	} else {
		n := bytes.Index(b[tagEnd:], []byte(`</c>`))
		if n < 0 {
			return rawCell{}, false
		}
		c.body = b[tagEnd+1 : tagEnd+n]
		c.end = tagEnd + n + len(`</c>`)
	}
	c.open = string(attrs)
	q := strings.IndexByte(c.open[3:], '"')
	c.ref = c.open[3 : 3+q]
	return c, true
}

func attr(open, name string) string {
	i := strings.Index(open, " "+name+`="`)
	if i < 0 {
		return ""
	}
	rest := open[i+len(name)+3:]
	return rest[:strings.IndexByte(rest, '"')]
}

// formula returns the cell's <f> element, or "".
func (c rawCell) formula() string {
	s := string(c.body)
	i := strings.Index(s, "<f")
	if i < 0 {
		return ""
	}
	gt := i + strings.IndexByte(s[i:], '>')
	if s[gt-1] == '/' {
		return s[i : gt+1]
	}
	return s[i : strings.Index(s, "</f>")+len("</f>")]
}

// patchSheet rewrites the given cells of a worksheet part.
func patchSheet(b []byte, values map[string]sheetCell) ([]byte, error) {
	limit := len(b)
	for r := lastFormRow + 1; r < lastFormRow+20; r++ {
		if i := bytes.Index(b, []byte(`<row r="`+strconv.Itoa(r)+`"`)); i >= 0 {
			limit = i
			break
		}
	}
	head := b[:limit]

	// Cells whose shared formula other cells reuse: si -> the formula and its home.
	type master struct{ ref, text string }
	moved := map[string]master{}
	for at := 0; ; {
		c, ok := nextCell(head, at)
		if !ok {
			break
		}
		at = c.end
		v, ok := values[c.ref]
		if !ok || (v.Source == Computed && !v.isTrue) {
			continue
		}
		fx := c.formula()
		if strings.Contains(fx, `t="shared"`) && strings.Contains(fx, ` ref="`) {
			si := sharedIdRe.FindStringSubmatch(fx)[1]
			moved[si] = master{c.ref, strings.TrimSuffix(fx[strings.IndexByte(fx, '>')+1:], "</f>")}
		}
	}

	var out bytes.Buffer
	out.Grow(len(b) + 16<<10)
	copied, done := 0, 0
	for at := 0; ; {
		c, ok := nextCell(head, at)
		if !ok {
			break
		}
		at = c.end
		repl := ""
		if v, ok := values[c.ref]; ok {
			done++
			var err error
			if repl, err = renderCell(c, v, moved[sharedID(c)].text, moved[sharedID(c)].ref); err != nil {
				return nil, err
			}
		} else if m, ok := moved[sharedID(c)]; ok {
			// Its formula lived in a cell that is now a typed value: spell it out here.
			fx, err := shiftFormula(m.text, m.ref, c.ref)
			if err != nil {
				return nil, err
			}
			repl = "<c " + c.open + ">" + strings.Replace(string(c.body), c.formula(), "<f>"+fx+"</f>", 1) + "</c>"
		} else {
			continue
		}
		out.Write(b[copied:c.start])
		out.WriteString(repl)
		copied = c.end
	}
	if done != len(values) {
		return nil, fmt.Errorf("%d of %d form cells not found in the workbook", len(values)-done, len(values))
	}
	// A shared formula may also be reused below the form; none is in this workbook.
	for si := range moved {
		if bytes.Contains(b[limit:], []byte(`t="shared" si="`+si+`"`)) || bytes.Contains(b[limit:], []byte(`t="shared" ca="1" si="`+si+`"`)) {
			return nil, fmt.Errorf("shared formula %s is used outside the form", si)
		}
	}
	out.Write(b[copied:])
	return out.Bytes(), nil
}

// sharedID returns the cell's shared formula id, or "".
func sharedID(c rawCell) string {
	fx := c.formula()
	if !strings.Contains(fx, `t="shared"`) {
		return ""
	}
	return sharedIdRe.FindStringSubmatch(fx)[1]
}

// renderCell builds the new <c> element, keeping the cell's style. shared and
// home describe the shared formula the cell relied on, if that one was displaced.
func renderCell(c rawCell, v sheetCell, shared, home string) (string, error) {
	start := `<c r="` + c.ref + `"`
	if s := attr(c.open, "s"); s != "" {
		start += ` s="` + s + `"`
	}
	fx := c.formula()
	if v.isTrue {
		return start + ` t="b"><v>1</v></c>`, nil
	}
	if v.Source == Computed {
		if fx == "" {
			return "", fmt.Errorf("cell %s should hold a formula", c.ref)
		}
		if shared != "" {
			text, err := shiftFormula(shared, home, c.ref)
			if err != nil {
				return "", err
			}
			fx = "<f>" + text + "</f>"
		}
		if v.Num != nil {
			return start + ">" + fx + "<v>" + number(*v.Num) + "</v></c>", nil
		}
		return start + ` t="str">` + fx + "<v>" + escapeXML(v.Text) + "</v></c>", nil
	}
	if fx != "" && v.Source == Input {
		return "", fmt.Errorf("cell %s holds a formula but was given as plain input", c.ref)
	}
	switch {
	case v.Num != nil:
		return start + "><v>" + number(*v.Num) + "</v></c>", nil
	case v.Text != "":
		return start + ` t="inlineStr"><is><t xml:space="preserve">` + escapeXML(v.Text) + "</t></is></c>", nil
	case fx != "":
		// A cleared formula cell holds empty text: other cells copy some of
		// these, and a copy of a truly empty cell shows as 0.
		return start + ` t="str"><f>""</f><v></v></c>`, nil
	}
	return start + "/>", nil
}

func number(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

// escapeXML escapes text for element content and drops characters XML forbids.
func escapeXML(s string) string {
	var sb strings.Builder
	for _, r := range strings.ReplaceAll(s, "\r\n", "\n") {
		switch {
		case r == '&':
			sb.WriteString("&amp;")
		case r == '<':
			sb.WriteString("&lt;")
		case r == '>':
			sb.WriteString("&gt;")
		case r == '\t' || r == '\n' || (r >= 0x20 && r != 0xFFFE && r != 0xFFFF):
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// shiftFormula rewrites a formula's relative references as Excel does when the
// formula is copied from one cell to another. Text in quotes is left alone.
func shiftFormula(fx, from, to string) (string, error) {
	fc, fr, err1 := splitRef(from)
	tc, tr, err2 := splitRef(to)
	if err1 != nil || err2 != nil {
		return "", fmt.Errorf("bad cell reference %s or %s", from, to)
	}
	var sb strings.Builder
	for i := 0; i < len(fx); {
		ch := fx[i]
		if ch == '"' || ch == '\'' {
			j := i + 1 + strings.IndexByte(fx[i+1:], ch)
			if j <= i {
				return "", fmt.Errorf("unbalanced quotes in formula %s", fx)
			}
			sb.WriteString(fx[i : j+1])
			i = j + 1
			continue
		}
		if !isWord(ch) {
			sb.WriteByte(ch)
			i++
			continue
		}
		j := i
		for j < len(fx) && isWord(fx[j]) {
			j++
		}
		word := fx[i:j]
		if m := refPartsRe.FindStringSubmatch(word); m != nil && (j == len(fx) || fx[j] != '(') {
			col, row := m[2], m[4]
			if m[1] == "" {
				col = colName(colNumber(col) + tc - fc)
			}
			if m[3] == "" {
				n, _ := strconv.Atoi(row)
				row = strconv.Itoa(n + tr - fr)
			}
			word = m[1] + col + m[3] + row
		}
		sb.WriteString(word)
		i = j
	}
	return sb.String(), nil
}

var refPartsRe = regexp.MustCompile(`^(\$?)([A-Z]{1,3})(\$?)([0-9]+)$`)

func isWord(c byte) bool {
	return c == '$' || c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func splitRef(ref string) (col, row int, err error) {
	if !cellRefRe.MatchString(ref) {
		return 0, 0, fmt.Errorf("bad cell reference %q", ref)
	}
	i := strings.IndexAny(ref, "0123456789")
	row, err = strconv.Atoi(ref[i:])
	return colNumber(ref[:i]), row, err
}

func colNumber(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*26 + int(s[i]-'A') + 1
	}
	return n
}

func colName(n int) string {
	s := ""
	for ; n > 0; n = (n - 1) / 26 {
		s = string(rune('A'+(n-1)%26)) + s
	}
	return s
}
