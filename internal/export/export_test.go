package export

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"wetland/internal/engine"
	"wetland/internal/model"
)

func readFile(t *testing.T, parts ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func species(n int, prefix string) []model.VegetationEntry {
	out := make([]model.VegetationEntry, n)
	for i := range out {
		out[i] = model.VegetationEntry{ID: fmt.Sprint(prefix, i), Species: "Acer rubrum", Cover: model.Num(fmt.Sprint(10 + i))}
	}
	return out
}

// testSheet is an invented wetland record.
func testSheet() *model.Sheet {
	return &model.Sheet{
		Site: model.Site{
			ProjectName: `Smith & Sons <Lot "4">`, SamplingDate: "2026-03-09", State: "MA", SamplingPoint: "DP-1",
			Subregion: "LRR R, MLRA 144A", ClimaticTypical: "Yes", NormalCircumstances: "No", DisturbedSoil: true,
		},
		Hydrology: model.Hydrology{
			SurfaceWaterPresent: "No", WaterTablePresent: "Yes", WaterTableDepth: "8",
			SaturationPresent: "Yes", SaturationDepth: "4", IndicatorOverrides: map[string]bool{"B9": true},
		},
		Vegetation: model.Vegetation{
			PlotSizes: map[string]string{"tree": "30 ft"},
			Entries: map[string][]model.VegetationEntry{
				"tree": {{ID: "t1", Species: "Acer rubrum", Cover: "60"}},
				"herb": {{ID: "h1", Species: "Unlisted sp.", Cover: "5", StatusOverride: "UPL"}, {ID: "h2", Species: "Onoclea sensibilis", Cover: "40"}},
			},
		},
		Soil: model.Soil{
			Layers: []model.SoilLayer{
				{ID: "a", DepthStart: "0", DepthEnd: "4", MatrixColor: "10YR 2/1", MatrixPct: "100", Texture: "Loamy/Clayey"},
				{ID: "b", DepthStart: "4", DepthEnd: "16", MatrixColor: "10YR 5/2", MatrixPct: "80", Texture: "Loamy/Clayey", RedoxFeatures: []model.RedoxFeature{
					{ID: "1", Color: "7.5YR 5/6", Pct: "15", Type: "C", Location: "M"},
					{ID: "2", Color: "10YR 6/1", Pct: "5", Type: "D", Location: "M"},
				}},
			},
			IndicatorOverrides: map[string]bool{},
		},
	}
}

func build(t *testing.T, s *model.Sheet) *Form {
	t.Helper()
	e, err := engine.LoadJSON(readFile(t, "public", "data", "plants.json"), readFile(t, "public", "data", "munsell.json"), readFile(t, "public", "data", "subregions.json"))
	if err != nil {
		t.Fatal(err)
	}
	return Build(s, e.Evaluate(s))
}

func show(v Value) string {
	if v.Num != nil {
		return number(*v.Num)
	}
	return v.Text
}

func TestBuildCells(t *testing.T) {
	f := build(t, testSheet())
	want := map[string]map[string]string{
		PageHydrology: {"AP2": "03/09/2026", "AD8": "X", "AH8": "", "AO9": "", "AR9": "X", "L9": "X", "H9": "",
			"Q38": "X", "M39": "X", "W39": "8", "B27": "X", "P26": "X", "AO40": "X", "Q14": "X", "AJ13": "X"},
		PageVegetation: {"N3": "30 ft", "D4": "Acer rubrum", "AA4": "60", "AG4": "Yes", "AM4": "FAC", "AM24": "UPL", "AM25": "FACW", "AA12": "60", "BC41": "X", "BH41": ""},
		PageSoil: {"B6": "0-4", "B7": "4-16", "V7": "7.5YR 5/6", "AY7": "Prominent", "B8": "", "H8": "", "V8": "10YR 6/1", "AI8": "D", "AY8": "",
			"V27": "X", "BE37": "X", "BI37": ""},
	}
	for page, cells := range want {
		for ref, w := range cells {
			if got := show(f.Cells[page][ref]); got != w {
				t.Errorf("%s %s = %q, want %q", page, ref, got, w)
			}
		}
	}
	for ref, src := range map[string]Source{"AM4": Computed, "AM24": Override} {
		if got := f.Cells[PageVegetation][ref].Source; got != src {
			t.Errorf("%s source = %v, want %v", ref, got, src)
		}
	}
	if len(f.Warnings) != 0 || f.UsesVegCont() {
		t.Errorf("unexpected warnings %v or overflow", f.Warnings)
	}
}

func TestOverflow(t *testing.T) {
	s := testSheet()
	s.Vegetation.Entries["vine"] = species(9, "v") // 4 + 4 fit
	s.Vegetation.Entries["tree"] = species(8, "t")
	s.Soil.Layers = nil
	for i := 0; i < 14; i++ {
		s.Soil.Layers = append(s.Soil.Layers, model.SoilLayer{ID: fmt.Sprint(i), DepthStart: model.Num(fmt.Sprint(i)), DepthEnd: model.Num(fmt.Sprint(i + 1)),
			MatrixColor: "10YR 3/3", MatrixPct: "100", Texture: "Sandy"})
	}
	s.Soil.Layers[0].Remarks = "A remark that is far too long for the narrow profile column"
	f := build(t, s)
	if got := show(f.Cells[PageVegCont]["AA4"]); got != "17" {
		t.Errorf("eighth tree on the continued page = %q, want 17", got)
	}
	if got := f.Cells[PageVegetation]["B45"].Text; !strings.Contains(got, "Acer rubrum, 18%, FAC") {
		t.Errorf("ninth vine is not in the remarks: %q", got)
	}
	soil := f.Cells[PageSoil]["B40"].Text
	for _, w := range []string{"0-1 in.: A remark that", "12-13 in., matrix 10YR 3/3 100%, Sandy", "13-14 in."} {
		if !strings.Contains(soil, w) {
			t.Errorf("soil remarks lack %q: %q", w, soil)
		}
	}
	if got := f.Cells[PageSoil]["AY6"].Text; got != "See Remarks" {
		t.Errorf("AY6 = %q", got)
	}
	if len(f.Warnings) != 2 {
		t.Errorf("warnings = %v, want 2", f.Warnings)
	}
}

func unzip(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, zf := range zr.File {
		data, err := readPart(zf)
		if err != nil {
			t.Fatal(err)
		}
		parts[zf.Name] = string(data)
	}
	return parts
}

func cellXML(t *testing.T, sheet, ref string) string {
	t.Helper()
	i := strings.Index(sheet, `<c r="`+ref+`"`)
	if i < 0 {
		t.Fatalf("no cell %s", ref)
	}
	c, _ := nextCell([]byte(sheet), i)
	return sheet[c.start:c.end]
}

func TestXlsm(t *testing.T) {
	template := readFile(t, "reference", "3031.xlsm")
	s := testSheet()
	no := "No"
	s.Overrides.Veg = &no
	s.Vegetation.SkipPrevalenceIndex = true
	// B22 and V23 own formulas that the cells below them share.
	s.Soil.IndicatorOverrides = map[string]bool{"A3": true, "S9": true, "F3": false}
	f := build(t, s)
	out, err := Xlsm(f, template)
	if err != nil {
		t.Fatal(err)
	}
	was, now := unzip(t, template), unzip(t, out)

	changed := map[string]bool{"[Content_Types].xml": true, "xl/workbook.xml": true, "xl/_rels/workbook.xml.rels": true,
		"xl/worksheets/sheet1.xml": true, "xl/worksheets/sheet2.xml": true, "xl/worksheets/sheet3.xml": true, "xl/ctrlProps/ctrlProp2.xml": true}
	for name, data := range was {
		got, ok := now[name]
		switch {
		case name == calcChainPart:
			if ok {
				t.Error("calcChain.xml was kept")
			}
		case !ok:
			t.Errorf("%s is missing", name)
		case changed[name] == (got == data):
			t.Errorf("%s: changed = %v, want %v", name, got != data, changed[name])
		}
	}
	for name := range changed {
		dec := xml.NewDecoder(strings.NewReader(now[name]))
		for {
			if _, err := dec.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s is not well formed: %v", name, err)
			}
		}
		if strings.Contains(now[name], "calcChain") {
			t.Errorf("%s still mentions calcChain", name)
		}
	}
	if wb := now["xl/workbook.xml"]; !strings.Contains(wb, `fullCalcOnLoad="1"`) || !strings.Contains(wb, `name="Vegetation Continued" sheetId="4" state="hidden"`) {
		t.Error("workbook.xml: recalculation or hidden sheet not set")
	}

	p1, p2, p3 := now["xl/worksheets/sheet1.xml"], now["xl/worksheets/sheet2.xml"], now["xl/worksheets/sheet3.xml"]
	for _, c := range []struct{ sheet, ref, want string }{
		{p1, "G2", `<c r="G2" s="107" t="inlineStr"><is><t xml:space="preserve">Smith &amp; Sons &lt;Lot "4"&gt;</t></is></c>`},
		{p1, "W39", `<c r="W39" s="144"><v>8</v></c>`},
		{p1, "B27", `<f>AT27</f><v>X</v>`},
		{p2, "BC41", `<c r="BC41" s="43" t="str"><f>""</f><v></v></c>`}, // cleared: No was chosen
		{p2, "BH41", `>X</t>`},
		{p2, "AM24", `>UPL</t>`},
		{p2, "AM25", `<f>IF(CJ35=0,"",CJ35)</f><v>FACW</v>`},
		{p2, "BN11", `t="b"><v>1</v>`},
		{p3, "B22", `>X</t>`},
		{p3, "B25", `<f>BO25</f>`},
		{p3, "V24", `<f>BP24</f>`},
		{p3, "V27", `<c r="V27" s="42" t="str"><f>""</f><v></v></c>`}, // suggestion cleared by the user
	} {
		if got := cellXML(t, c.sheet, c.ref); !strings.Contains(got, c.want) {
			t.Errorf("%s = %s, want %s", c.ref, got, c.want)
		}
	}
	if n, m := strings.Count(p3, `<c r="`), strings.Count(was["xl/worksheets/sheet3.xml"], `<c r="`); n != m {
		t.Errorf("sheet3 has %d cells, was %d", n, m)
	}
}

func TestShiftFormula(t *testing.T) {
	for _, c := range []struct{ fx, from, to, want string }{
		{`IF(CJ19=0,"",CJ19)`, "AM14", "AM19", `IF(CJ24=0,"",CJ24)`},
		{`$A1+B$2+$C$3+SUM(Z1:AA2)`, "A1", "B3", `$A3+C$2+$C$3+SUM(AA3:AB4)`},
		{`'Page 1 (Hydrology)'!A1&"B2"&LOG10(C3)`, "A1", "A2", `'Page 1 (Hydrology)'!A2&"B2"&LOG10(C4)`},
	} {
		if got, err := shiftFormula(c.fx, c.from, c.to); err != nil || got != c.want {
			t.Errorf("shiftFormula(%s) = %s, %v; want %s", c.fx, got, err, c.want)
		}
	}
}

var streamRe = regexp.MustCompile(`(?s)stream\n(.*?)\nendstream`)

// pdfPages returns the drawing operators of each page.
func pdfPages(t *testing.T, b []byte) []string {
	t.Helper()
	var out []string
	for _, m := range streamRe.FindAllSubmatch(b, -1) {
		zr, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(data))
	}
	return out
}

func TestPDF(t *testing.T) {
	layout, err := ParseLayout(readFile(t, "public", "data", "form_layout.json"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := PDF(build(t, testSheet()), layout)
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, out)
	if len(pages) != 4 {
		t.Fatalf("%d pages, want 4", len(pages))
	}
	for i, want := range []string{`(Smith & Sons <Lot "4">)`, "(Acer rubrum)", "(7.5YR 5/6)", "(PRIVACY "} {
		if !strings.Contains(pages[i], want) {
			t.Errorf("page %d lacks %s", i+1, want)
		}
	}
	// Each cross-reference entry must point at its object.
	for i, m := range regexp.MustCompile(`(\d{10}) 00000 n `).FindAllSubmatch(out, -1) {
		var off int
		fmt.Sscan(strings.TrimLeft(string(m[1]), "0"), &off)
		if !bytes.HasPrefix(out[off:], []byte(fmt.Sprintf("%d 0 obj", i+1))) {
			t.Errorf("xref entry %d is wrong", i+1)
		}
	}

	// Long remarks and extra species add pages; nothing is lost.
	s := testSheet()
	s.Vegetation.Entries["tree"] = species(8, "t")
	s.Hydrology.Remarks = strings.Repeat("Standing water was seen across the plot. ", 120) + "The end ≥ 植"
	f := build(t, s)
	if out, err = PDF(f, layout); err != nil {
		t.Fatal(err)
	}
	pages = pdfPages(t, out)
	if len(pages) != 6 {
		t.Fatalf("%d pages, want 6", len(pages))
	}
	if !strings.Contains(pages[4], "REMARKS \\(continued\\)") || !strings.Contains(pages[4], "The end ") {
		t.Error("the continuation page lacks the full remarks")
	}
	if len(f.Warnings) != 1 || !strings.Contains(f.Warnings[0], "植") {
		t.Errorf("warnings = %v, want one about 植", f.Warnings)
	}
}

func TestBlankSheetExports(t *testing.T) {
	layout, err := ParseLayout(readFile(t, "public", "data", "form_layout.json"))
	if err != nil {
		t.Fatal(err)
	}
	f := build(t, &model.Sheet{})
	if _, err := PDF(f, layout); err != nil {
		t.Error(err)
	}
	if _, err := Xlsm(f, readFile(t, "reference", "3031.xlsm")); err != nil {
		t.Error(err)
	}
}
