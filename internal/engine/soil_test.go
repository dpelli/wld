package engine

import (
	"strings"
	"testing"

	"wetland/internal/model"
)

func TestParseMunsell(t *testing.T) {
	c := ParseMunsell("10YR 4/2")
	if c.Hue != "10YR" || c.Value != 4 || !c.ChromaOK || c.Chroma != 2 {
		t.Errorf("10YR 4/2 parsed as %+v", c)
	}
	n := ParseMunsell("N 4/")
	if n.Hue != "N" || n.Value != 4 || n.ChromaOK {
		t.Errorf("N 4/ parsed as %+v", n)
	}
	if !n.ChromaAtMost(1) {
		t.Error("blank chroma should qualify for chroma ≤ 1 (workbook OR($BT=1,$BT=\"\"))")
	}
	if g := ParseMunsell("2.5Y 2.5/1"); g.Value != 2.5 || g.Chroma != 1 {
		t.Errorf("2.5Y 2.5/1 parsed as %+v", g)
	}
}

func TestParseDepthRange(t *testing.T) {
	if s, e, err := ParseDepthRange("0-6"); err != nil || s != 0 || e != 6 {
		t.Errorf("0-6 -> %v %v %v", s, e, err)
	}
	if s, e, err := ParseDepthRange(" 6.5 - 12 "); err != nil || s != 6.5 || e != 12 {
		t.Errorf("6.5 - 12 -> %v %v %v", s, e, err)
	}
	for _, bad := range []string{"6", "6-", "-6", "a-b", "8-4"} {
		if _, _, err := ParseDepthRange(bad); err == nil {
			t.Errorf("%q should not parse", bad)
		}
	}
}

func TestContrast(t *testing.T) {
	e := loadEngine(t)
	cases := []struct{ m, r, want string }{
		{"10YR 3/1", "10YR 2/2", Faint},             // both value ≤ 3, chroma ≤ 2
		{"10YR 5/1", "10YR 5/2", Faint},             // 0-0.0-1
		{"10YR 5/2", "10YR 5/4", Distinct},          // 0-0.0-2
		{"10YR 5/2", "10YR 5/6", Prominent},         // 0-0.0-4
		{"10YR 4/1", "7.5YR 4/6", Prominent},        // 1-0.0-5
		{"10YR 5/2", "2.5YR 4/6", Prominent},        // hue difference ≥ 3
		{"N 5/", "10YR 5/6", e.contrast["1-0.0-6"]}, // neutral: hue difference read as 1
		{"10YR 5/2", "", ""},
	}
	for _, c := range cases {
		if got := e.Contrast(ParseMunsell(c.m), ParseMunsell(c.r)); got != c.want {
			t.Errorf("Contrast(%s, %s) = %q, want %q", c.m, c.r, got, c.want)
		}
	}
}

func TestSoilValidation(t *testing.T) {
	e := loadEngine(t)
	s := withSoil(blankSheet(),
		L{from: "0", to: "6", color: "10YR 2/1", texture: TexLoamyClayey},
		L{from: "8", to: "12", color: "10YR 9/9", texture: TexLoamyClayey},
		L{from: "12", to: "10", color: "10YR 4/1", texture: "Gravel"},
	)
	errs := strings.Join(e.SoilValidation(&s.Soil), "\n")
	for _, want := range []string{"Horizon 2: start depth", "not in the Munsell", "Horizon 3: end depth must be greater", "texture \"Gravel\""} {
		if !strings.Contains(errs, want) {
			t.Errorf("validation missing %q in:\n%s", want, errs)
		}
	}
}

func TestHydricSoilIndicatorBlocks(t *testing.T) {
	conc := func(color, pct string) []model.RedoxFeature { return []model.RedoxFeature{rf(color, pct, "C")} }
	cases := []struct {
		name   string
		layers []L
		cell   string
		want   string
	}{
		{"A1 Histosol ≥16 in. organic", []L{{from: "0", to: "18", color: "10YR 2/1", texture: TexPeat}}, "CK18", "?"},
		{"A1 not met with 10 in. organic", []L{{from: "0", to: "10", color: "10YR 2/1", texture: TexPeat}, {from: "10", to: "20", color: "10YR 5/1", texture: TexLoamyClayey}}, "CK18", ""},
		{"A2 Histic Epipedon", []L{{from: "0", to: "10", color: "10YR 2/1", texture: TexMuck}, {from: "10", to: "20", color: "10YR 4/1", texture: TexLoamyClayey}}, "CQ18", "X"},
		{"A3 Black Histic", []L{{from: "0", to: "9", color: "10YR 2/1", texture: TexMuck}, {from: "9", to: "20", color: "10YR 4/1", texture: TexLoamyClayey}}, "CU18", "X"},
		{"A10 2 cm Muck", []L{{from: "0", to: "1", color: "10YR 2/1", texture: TexMuck}, {from: "1", to: "10", color: "10YR 4/3", texture: TexLoamyClayey}}, "DJ18", "X"},
		{"A11 Depleted Below Dark Surface", []L{{from: "0", to: "8", color: "10YR 2/1", texture: TexLoamyClayey}, {from: "8", to: "16", color: "10YR 5/1", pct: "90", texture: TexLoamyClayey}}, "DO18", "X"},
		{"A11 only 2-6 in. depleted -> ?", []L{{from: "0", to: "8", color: "10YR 2/1", texture: TexLoamyClayey}, {from: "8", to: "11", color: "10YR 5/1", texture: TexLoamyClayey}, {from: "11", to: "20", color: "10YR 4/4", texture: TexLoamyClayey}}, "DO18", "?"},
		{"A12 Thick Dark Surface", []L{{from: "0", to: "14", color: "10YR 2/1", texture: TexLoamyClayey}, {from: "14", to: "22", color: "10YR 5/1", texture: TexLoamyClayey}}, "DW18", "X"},
		{"S1 Sandy Mucky Mineral", []L{{from: "0", to: "3", color: "10YR 2/1", texture: TexMuckySand}}, "EU18", "X"},
		{"S3 5 cm Mucky Peat over sand", []L{{from: "0", to: "3", color: "10YR 2/1", texture: TexMuckyPeat}, {from: "3", to: "12", color: "10YR 5/2", texture: TexSandy}}, "EZ18", "X"},
		{"S4 Sandy Gleyed Matrix", []L{{from: "0", to: "4", color: "10YR 2/1", texture: TexSandy}, {from: "4", to: "12", color: "N 5/", texture: TexSandy}}, "FF18", "X"},
		{"S5 Sandy Redox", []L{{from: "0", to: "6", color: "10YR 4/2", pct: "85", texture: TexSandy, redox: conc("7.5YR 4/6", "15")}}, "FK18", "X"},
		{"S6 Stripped Matrix", []L{{from: "2", to: "8", color: "10YR 5/2", pct: "80", texture: TexSandy}}, "FO18", "?"},
		{"S7 Dark Surface", []L{{from: "0", to: "5", color: "10YR 2/1", texture: TexSandy}, {from: "5", to: "12", color: "10YR 5/2", texture: TexSandy}}, "FR18", "?"},
		{"F1 Loamy Mucky Mineral", []L{{from: "0", to: "6", color: "10YR 2/1", texture: TexMuckyLoamClay}}, "GN18", "X"},
		{"F2 Loamy Gleyed Matrix", []L{{from: "0", to: "4", color: "10YR 3/2", texture: TexLoamyClayey}, {from: "4", to: "12", color: "N 5/", texture: TexLoamyClayey}}, "GR18", "X"},
		{"F3 Depleted Matrix (6 in. within 10)", []L{{from: "0", to: "4", color: "10YR 3/2", texture: TexLoamyClayey}, {from: "4", to: "12", color: "10YR 5/1", texture: TexLoamyClayey}}, "GW18", "X"},
		{"F3 redox matrix with 2% redox", []L{{from: "0", to: "4", color: "10YR 3/2", texture: TexLoamyClayey}, {from: "4", to: "12", color: "10YR 5/2", pct: "95", texture: TexLoamyClayey, redox: conc("10YR 5/6", "5")}}, "GW18", "X"},
		{"F3 blocked by 8 in. chroma > 2 above", []L{{from: "0", to: "8", color: "10YR 4/3", texture: TexLoamyClayey}, {from: "8", to: "16", color: "10YR 5/1", texture: TexLoamyClayey}}, "GW18", ""},
		{"F6 Redox Dark Surface", []L{{from: "0", to: "8", color: "10YR 3/1", pct: "95", texture: TexLoamyClayey, redox: conc("7.5YR 4/6", "5")}}, "HD18", "X"},
		{"F7 Depleted Dark Surface", []L{{from: "0", to: "6", color: "10YR 3/1", pct: "85", texture: TexLoamyClayey, redox: []model.RedoxFeature{rf("10YR 6/1", "15", "D")}}}, "HI18", "X"},
		{"F8 Redox Depressions", []L{{from: "0", to: "4", color: "10YR 4/2", pct: "90", texture: TexLoamyClayey, redox: conc("7.5YR 4/6", "10")}}, "HT18", "?"},
		{"F21 Red Parent Material", []L{{from: "0", to: "8", color: "5YR 3/3", pct: "85", texture: TexLoamyClayey, redox: conc("10YR 6/1", "15")}}, "IN18", "X"},
		{"C4 reduced matrix within 12 in.", []L{{from: "0", to: "6", color: "10YR 3/2", texture: TexLoamyClayey}, {from: "6", to: "14", color: "N 5/", texture: TexLoamyClayey, redox: []model.RedoxFeature{rf("N 5/", "100", "RM")}}}, "JA18", "X"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := blocks(t, withSoil(blankSheet(), c.layers...))
			if got[c.cell] != c.want {
				t.Errorf("%s = %q, want %q (all: %v)", c.cell, got[c.cell], c.want, got)
			}
		})
	}
}

func TestCombinationIndicator(t *testing.T) {
	// 2 in. of S7 dark sand over 2 in. of S5 sandy redox: neither is thick
	// enough alone (4 in. each), together they are 4 in. over chroma ≤ 2.
	s := withSoil(blankSheet(),
		L{from: "0", to: "2", color: "10YR 2/1", texture: TexSandy},
		L{from: "2", to: "4", color: "10YR 4/2", pct: "85", texture: TexSandy, redox: []model.RedoxFeature{rf("7.5YR 4/6", "15", "C")}},
		L{from: "4", to: "12", color: "10YR 5/2", texture: TexSandy},
	)
	b := blocks(t, s)
	if b["FJ18"] != "" || b["BZ53"] != possibleCombo || b["FK18"] != possibleCombo {
		t.Errorf("S5+S7 combination: FJ18=%q BZ53=%q FK18=%q", b["FJ18"], b["BZ53"], b["FK18"])
	}
	e := loadEngine(t)
	r := e.Evaluate(s)
	if r.Soil.ComputedIndicators["S5"] != "?" || !strings.Contains(r.Soil.Reasons["S5"], "S5 + S7") {
		t.Errorf("form S5 = %q (%s); want ? by combination", r.Soil.ComputedIndicators["S5"], r.Soil.Reasons["S5"])
	}
}

// Profiles found by the workbook cross-check (random profiles run through
// ADS workbook 3031 and the engine, compared cell by cell).
func TestCombinationRespectsEachIndicatorsDepthRules(t *testing.T) {
	// The dark sand starts at 9.5 in., too deep for S7 (6 in.), and the depleted
	// layer at 12.5 in., too deep for F3(b) (10 in.). The workbook combines the
	// indicators' running totals, so neither counts and S7 + F3 (ED53) is not met.
	s := withSoil(blankSheet(),
		L{from: "0", to: "0.5", color: "10YR 3/1", pct: "91", texture: TexMuck, redox: []model.RedoxFeature{rf("10Y 5/1", "1", "RM")}},
		L{from: "0.5", to: "2.5", color: "7.5YR 8/3", pct: "90", texture: TexMuckySand, redox: []model.RedoxFeature{rf("5YR 4/6", "10", "C")}},
		L{from: "2.5", to: "5.5", color: "10YR 4/3", texture: TexSandy},
		L{from: "5.5", to: "9.5", color: "2.5Y 6/2", pct: "65", texture: TexSandy, redox: []model.RedoxFeature{rf("10YR 2/2", "20", "MS")}},
		L{from: "9.5", to: "12.5", color: "10B 2.5/1", texture: TexSandy},
		L{from: "12.5", to: "22.5", color: "10YR 6/2", texture: TexLoamyClayey},
	)
	s.Site.Subregion = "LRR R, MLRA 145"
	b := blocks(t, s)
	for _, cell := range []string{"DW53", "ED53", "GW18", "FR18"} {
		if b[cell] != "" {
			t.Errorf("%s = %q, want blank (workbook)", cell, b[cell])
		}
	}
}

func TestCombinationCountsEachLayerOnce(t *testing.T) {
	// S5 qualifies 1-4 in. (3 in.), S7 3-4 in. (1 in.): together 3 in., short
	// of 4. The workbook adds running totals row by row (2 + 3 = 5) and reports
	// S5 + S7; the engine does not count the 1-3 in. layer twice.
	s := withSoil(blankSheet(),
		L{from: "0", to: "1", color: "2.5YR 3/4", pct: "92", texture: TexLoamyClayey, redox: []model.RedoxFeature{rf("10YR 6/1", "8", "C")}},
		L{from: "1", to: "3", color: "10YR 4/1", pct: "98", texture: TexSandy, redox: []model.RedoxFeature{rf("10YR 4/3", "2", "C")}},
		L{from: "3", to: "4", color: "N 2.5/", pct: "98", texture: TexMuckySand, redox: []model.RedoxFeature{rf("10YR 6/2", "2", "C")}},
	)
	b := blocks(t, s)
	if b["BZ53"] != "" || b["FK18"] != "" {
		t.Errorf("BZ53=%q FK18=%q, want blank: 3 in. combined is under 4 in.", b["BZ53"], b["FK18"])
	}
}

func TestSubregionEligibilityAndBS24(t *testing.T) {
	e := loadEngine(t)
	muck := []L{{from: "0", to: "1", color: "10YR 2/1", texture: TexMuck}, {from: "1", to: "10", color: "10YR 4/3", texture: TexLoamyClayey}}

	// A10 (problematic) needs LRR K/L/149B and the BS24 gate.
	s := withSoil(blankSheet(), muck...)
	s.Site.Subregion = "LRR K"
	if r := e.evaluateSoil(s, false, false, true); r.ComputedIndicators["P-A10"] != "?" {
		t.Errorf("A10 in LRR K with BS24 = %q, want ?", r.ComputedIndicators["P-A10"])
	}
	if r := e.evaluateSoil(s, false, false, false); r.ComputedIndicators["P-A10"] != "" {
		t.Errorf("A10 without BS24 = %q, want blank", r.ComputedIndicators["P-A10"])
	}
	s.Site.Subregion = "LRR R, MLRA 144A"
	if r := e.evaluateSoil(s, false, false, true); r.ComputedIndicators["P-A10"] != "" || r.Eligible["P-A10"] {
		t.Errorf("A10 in LRR R = %q eligible=%v, want blank/false", r.ComputedIndicators["P-A10"], r.Eligible["P-A10"])
	}

	// F1 (standard) is only an indicator in LRR K and L.
	f1 := withSoil(blankSheet(), L{from: "0", to: "6", color: "10YR 2/1", texture: TexMuckyLoamClay})
	f1.Site.Subregion = "LRR R"
	if r := e.evaluateSoil(f1, false, false, false); r.ComputedIndicators["F1"] != "" {
		t.Errorf("F1 in LRR R = %q, want blank", r.ComputedIndicators["F1"])
	}
	f1.Site.Subregion = "LRR L, MLRA 99"
	if r := e.evaluateSoil(f1, false, false, false); r.ComputedIndicators["F1"] != "X" {
		t.Errorf("F1 in LRR L = %q, want X", r.ComputedIndicators["F1"])
	}
}
