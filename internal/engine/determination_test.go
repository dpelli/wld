package engine

import (
	"strings"
	"testing"

	"wetland/internal/model"
)

func TestSampleSheetIsWetland(t *testing.T) {
	e := loadEngine(t)
	r := e.Evaluate(sampleSheet())
	d := r.Determination
	if d.VegStatus != model.Yes || d.SoilStatus != model.Yes || d.HydroStatus != model.Yes || d.WetlandStatus != model.Yes {
		t.Fatalf("determination = %+v; soil=%v hydro=%v", d, r.Soil.ResolvedIndicators, r.Hydro.Resolved)
	}
	if r.Veg.DominancePct != 100 || !r.Veg.DominanceTestPassed {
		t.Errorf("dominance = %v%% passed=%v", r.Veg.DominancePct, r.Veg.DominanceTestPassed)
	}
	if r.Hydro.Resolved["A2"] != "X" || r.Hydro.Resolved["A3"] != "X" {
		t.Errorf("A2/A3 = %q/%q, want X/X", r.Hydro.Resolved["A2"], r.Hydro.Resolved["A3"])
	}
	if r.Soil.ComputedIndicators["A11"] != "X" {
		t.Errorf("A11 = %q, want X", r.Soil.ComputedIndicators["A11"])
	}
	if r.Soil.ComputedIndicators["F1"] != "" {
		t.Errorf("F1 = %q in LRR R, want blank (LRR K, L only)", r.Soil.ComputedIndicators["F1"])
	}
	if c := r.Soil.RedoxContrasts["l2"]["7.5YR 4/6C"]; c != Prominent {
		t.Errorf("redox contrast = %q, want Prominent", c)
	}
}

func TestSummaryNeedsAllThree(t *testing.T) {
	e := loadEngine(t)
	s := sampleSheet()
	s.Hydrology.WaterTablePresent, s.Hydrology.SaturationPresent = "No", "No"
	s.Hydrology.IndicatorOverrides = map[string]bool{"D2": true, "D5": false} // one secondary only
	r := e.Evaluate(s)
	if r.Determination.HydroStatus != model.No || r.Determination.WetlandStatus != model.No {
		t.Errorf("hydro=%s wetland=%s; want No/No", r.Determination.HydroStatus, r.Determination.WetlandStatus)
	}
	s.Site.ProblematicHydro = true
	if r := e.Evaluate(s); r.Determination.HydroStatus != model.Undetermined || r.Determination.WetlandStatus != model.No {
		t.Errorf("problematic hydrology: hydro=%s wetland=%s", r.Determination.HydroStatus, r.Determination.WetlandStatus)
	}
}

func TestHydrologySuggestions(t *testing.T) {
	e := loadEngine(t)
	s := blankSheet()
	s.Hydrology.WaterTablePresent, s.Hydrology.WaterTableDepth = "Yes", "18"
	s.Soil.RestrictiveType, s.Soil.RestrictiveDepth = "dense till", "20"
	s = withSoil(s, L{from: "0", to: "1", color: "10YR 2/1", texture: TexMuck}, L{from: "1", to: "10", color: "10YR 4/2", texture: TexLoamyClayey})
	r := e.Evaluate(s)
	want := map[string]string{"A2": "", "C2": "?", "D3": "?", "C7": "X"}
	for code, v := range want {
		if r.Hydro.Computed[code] != v {
			t.Errorf("%s = %q, want %q", code, r.Hydro.Computed[code], v)
		}
	}
	s.Hydrology.SurfaceWaterPresent = "Yes"
	if r := e.Evaluate(s); r.Hydro.Computed["D3"] != "X" {
		t.Errorf("D3 with A1 = %q, want X", r.Hydro.Computed["D3"])
	}
}

func TestPrevalenceIndexNeedsBP29(t *testing.T) {
	e := loadEngine(t)
	s := vegSheet(map[string][][2]string{
		"herb": {{"Acer rubrum", "40"}, {"Quercus alba", "40"}, {"Typha latifolia", "20"}},
	}, nil)
	// DT: 3 dominants, 2 hydrophytic? Acer rubrum FAC, Typha OBL -> 2/3 passes; make it fail:
	s.Vegetation.SkipDominanceTest = true
	r := e.Evaluate(s)
	if r.Veg.PrevalenceIndex == nil || *r.Veg.PrevalenceIndex > 3 {
		t.Fatalf("PI = %v, want ≤ 3", r.Veg.PrevalenceIndex)
	}
	if r.Determination.PIIndicatorChecked || r.Determination.VegStatus == model.Yes {
		t.Errorf("PI indicator used without hydric soil and hydrology (BP29)")
	}
	s.Site.ProblematicHydro, s.Site.ProblematicSoil = true, true
	if r := e.Evaluate(s); !r.Determination.BP29Met || !r.Determination.PIIndicatorChecked || r.Determination.VegStatus != model.Yes {
		t.Errorf("with BP29 met: bp29=%v pi=%v veg=%s", r.Determination.BP29Met, r.Determination.PIIndicatorChecked, r.Determination.VegStatus)
	}
}

func TestA4C1LinkedToggle(t *testing.T) {
	e := loadEngine(t)
	s := sampleSheet()
	res := e.ApplyToggle(s, ToggleAction{Page: "soil", Key: "A4", Op: "toggle"})
	if !res.SoilOverrides["A4"] || !res.HydrologyOverrides["C1"] {
		t.Fatalf("checking soil A4 should check hydrology C1: %+v", res)
	}
	s.Soil.IndicatorOverrides, s.Hydrology.IndicatorOverrides = res.SoilOverrides, res.HydrologyOverrides
	r := e.Evaluate(s)
	if r.Hydro.Resolved["C1"] != "X" || r.Soil.ResolvedIndicators["A4"] != "X" {
		t.Errorf("C1/A4 resolved = %q/%q", r.Hydro.Resolved["C1"], r.Soil.ResolvedIndicators["A4"])
	}
	res = e.ApplyToggle(s, ToggleAction{Page: "hydrology", Key: "C1", Op: "toggle"})
	if res.SoilOverrides["A4"] || res.HydrologyOverrides["C1"] {
		t.Errorf("unchecking C1 should uncheck A4: %+v", res)
	}
	// Computed link: a user-checked A4 suggests C1 even without an override on C1.
	s2 := sampleSheet()
	s2.Soil.IndicatorOverrides = map[string]bool{"A4": true}
	if r := e.Evaluate(s2); r.Hydro.Computed["C1"] != "X" {
		t.Errorf("C1 computed = %q with A4 checked", r.Hydro.Computed["C1"])
	}
}

func TestReducedMatrixRemark(t *testing.T) {
	e := loadEngine(t)
	note := e.munsell.ReducedMatrixRemark
	s := withSoil(blankSheet(),
		L{from: "0", to: "6", color: "10YR 3/2", texture: TexLoamyClayey},
		L{from: "6", to: "14", color: "N 5/", texture: TexLoamyClayey, redox: []model.RedoxFeature{rf("N 5/", "100", "RM")}},
	)
	s.Soil.Remarks = "Field notes."
	r := e.Evaluate(s)
	if r.Hydro.Computed["C4"] != "X" || !r.SoilRemarksChanged || !strings.Contains(r.SoilRemarks, note) || !strings.HasPrefix(r.SoilRemarks, "Field notes.") {
		t.Fatalf("remark not inserted: C4=%q changed=%v remarks=%q", r.Hydro.Computed["C4"], r.SoilRemarksChanged, r.SoilRemarks)
	}
	s.Soil.Remarks = r.SoilRemarks
	if r := e.Evaluate(s); r.SoilRemarksChanged {
		t.Error("remark inserted twice")
	}
	s.Soil.Layers[1].RedoxFeatures = nil
	r = e.Evaluate(s)
	if !r.SoilRemarksChanged || r.SoilRemarks != "Field notes." {
		t.Errorf("remark not removed cleanly: %q", r.SoilRemarks)
	}
	// Hydrology C4 checked by the user also inserts the note.
	s.Hydrology.IndicatorOverrides["C4"] = true
	if r := e.Evaluate(s); !strings.Contains(r.SoilRemarks, note) {
		t.Error("C4 checked on Page 1 should insert the reduced-matrix note")
	}
}

func TestProblematicSoilSetsHydricSoil(t *testing.T) {
	e := loadEngine(t)
	s := blankSheet()
	s.Soil.IndicatorOverrides = map[string]bool{"P-F12": true}
	r := e.Evaluate(s)
	if r.Determination.SoilStatus != model.Yes {
		t.Errorf("checked problematic indicator: soil=%s, want Yes", r.Determination.SoilStatus)
	}
	found := false
	for _, w := range r.Warnings {
		if strings.Contains(w, "F12") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a BS24 warning for F12, got %v", r.Warnings)
	}
}

func TestApproxHex(t *testing.T) {
	for _, code := range []string{"10YR 2/1", "7.5YR 4/6", "N 5/", "5GY 6/1", "bogus"} {
		h := ApproxHex(code)
		if len(h) != 7 || h[0] != '#' {
			t.Errorf("ApproxHex(%q) = %q", code, h)
		}
	}
	if ApproxHex("10YR 8/1") <= ApproxHex("10YR 2/1") { // lighter value -> larger hex digits
		t.Error("value 8 should render lighter than value 2")
	}
}
