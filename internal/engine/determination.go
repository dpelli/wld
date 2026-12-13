package engine

import (
	"strings"

	"wetland/internal/model"
)

// Result is everything evaluateWetlandSheet returns to the UI.
type Result struct {
	Region        string              `json:"region"`
	Veg           VegetationResult    `json:"veg"`
	Soil          SoilResult          `json:"soil"`
	Hydro         HydrologyResult     `json:"hydro"`
	Determination model.Determination `json:"determination"`
	// SoilRemarks is the soil remarks text with the reduced-matrix note inserted
	// or removed; SoilRemarksChanged tells the UI to store it.
	SoilRemarks        string   `json:"soilRemarks"`
	SoilRemarksChanged bool     `json:"soilRemarksChanged"`
	Warnings           []string `json:"warnings"`
}

func status(override *string, yes, atypical bool) string {
	switch {
	case override != nil && *override != "":
		return *override
	case yes:
		return model.Yes
	case atypical:
		return model.Undetermined
	default:
		return model.No
	}
}

// Evaluate computes the whole data sheet.
//
// The workbook's pages depend on each other in a cycle (problematic soil
// indicators need the vegetation gate, vegetation indicator 3 needs hydric soil).
// It is broken in this order:
//  1. vegetation tests and hydrology (hydrology needs only the soil profile);
//  2. a provisional hydric soil status from the standard indicators;
//  3. provisional vegetation status, then BS24;
//  4. all soil indicators with BS24, final hydric soil status;
//  5. BP29, final vegetation status and the wetland determination.
func (e *Engine) Evaluate(s *model.Sheet) Result {
	if s.Hydrology.IndicatorOverrides == nil {
		s.Hydrology.IndicatorOverrides = map[string]bool{}
	}
	if s.Soil.IndicatorOverrides == nil {
		s.Soil.IndicatorOverrides = map[string]bool{}
	}
	site := s.Site
	veg := e.Vegetation(s)

	// Soil pass 1 (no BS24) for the profile facts hydrology needs.
	soilA4Ticked := s.Soil.IndicatorOverrides["A4"]
	marl := s.Hydrology.IndicatorOverrides["B15"]
	pre := e.evaluateSoil(s, false, marl, false)

	hydro := e.Hydrology(s, hydroInputs{
		facNeutral:   veg.FacNeutralMet,
		sparseHerb:   veg.SparselyVegetatedHerb,
		reducedIron:  pre.HasReducedMatrixUpper12,
		thinMuck:     pre.ThinMuckSurface,
		soilA4Ticked: soilA4Ticked,
	})
	c1 := hydro.Resolved["C1"] == model.Met

	// Provisional soil status (standard indicators only) for BP29 -> PI -> vegetation.
	pre = e.evaluateSoil(s, c1, marl, false)
	soilYesPre := anyStandardMet(pre) || anyProblematicTicked(s)
	soilPre := status(s.Overrides.Soil, soilYesPre, site.SoilAtypical())
	hydroOK := hydro.Status == model.Yes || site.HydroAtypical()
	bp29Pre := hydroOK && (soilPre == model.Yes || site.SoilAtypical())
	vegPre := vegStatus(s, veg, bp29Pre)

	// BS24 (Page 3 BS20:BS24).
	bs20 := site.HydroAtypical()
	bs21 := hydro.Status == model.Yes
	bs22 := site.VegAtypical() || s.Vegetation.ProblematicVegetation
	bs23 := vegPre == model.Yes
	bs24 := (bs20 || bs21) && (bs22 || bs23)

	soil := e.evaluateSoil(s, c1, marl, bs24)
	soilYes := false
	for _, def := range SoilIndicatorCatalog {
		if def.Group != "informational" && soil.ResolvedIndicators[def.Key] == model.Met {
			soilYes = true
		}
	}
	soilStatus := status(s.Overrides.Soil, soilYes, site.SoilAtypical())

	// BP29 (Page 2): hydrology and hydric soil present, or disturbed/problematic.
	bp29 := hydroOK && (soilStatus == model.Yes || site.SoilAtypical())
	vStatus := vegStatus(s, veg, bp29)
	piChecked := veg.PrevalenceIndex != nil && *veg.PrevalenceIndex <= 3.0 && bp29

	wetland := model.No
	if vStatus == model.Yes && soilStatus == model.Yes && hydro.Status == model.Yes {
		wetland = model.Yes
	}
	if s.Overrides.Wetland != nil && *s.Overrides.Wetland != "" {
		wetland = *s.Overrides.Wetland
	}

	det := model.Determination{
		VegStatus: vStatus, SoilStatus: soilStatus, HydroStatus: hydro.Status, WetlandStatus: wetland,
		BP29Met: bp29, BS24Met: bs24, PIIndicatorChecked: piChecked,
		Reasons: map[string]string{
			"veg":     vegReason(s, veg, bp29),
			"soil":    soilReason(soil, soilYes, site.SoilAtypical()),
			"hydro":   hydroReason(hydro, site.HydroAtypical()),
			"wetland": "Within a wetland only when hydrophytic vegetation, hydric soil and wetland hydrology are all present",
		},
	}

	res := Result{Region: veg.Region, Veg: veg, Soil: soil, Hydro: hydro, Determination: det}
	res.SoilRemarks = e.reducedMatrixRemark(s.Soil.Remarks, soil.HasReducedMatrixUpper12 || hydro.Resolved["C4"] == model.Met)
	res.SoilRemarksChanged = res.SoilRemarks != s.Soil.Remarks
	res.Warnings = e.warnings(s, veg, hydro, soil, det)
	return res
}

func anyStandardMet(r SoilResult) bool {
	for _, def := range SoilIndicatorCatalog {
		if def.Group == "standard" && r.ResolvedIndicators[def.Key] == model.Met {
			return true
		}
	}
	return false
}

func anyProblematicTicked(s *model.Sheet) bool {
	for k, v := range s.Soil.IndicatorOverrides {
		if v && (IsProblematicKey(k) || k == "A2") {
			return true
		}
	}
	return false
}

// vegStatus: Yes with indicator 1 (Rapid Test), 2 (Dominance Test) or 3
// (Prevalence Index ≤ 3.0 with BP29); indicator 4 or Problematic Vegetation
// count only with BP29. No when nothing applies and vegetation is typical.
func vegStatus(s *model.Sheet, v VegetationResult, bp29 bool) string {
	ind3 := v.PrevalenceIndex != nil && *v.PrevalenceIndex <= 3.0 && bp29
	ind4 := (s.Vegetation.MorphologicalAdaptations || s.Vegetation.ProblematicVegetation) && bp29
	yes := s.Vegetation.RapidTest || v.DominanceTestPassed || ind3 || ind4
	atypical := s.Site.VegAtypical() || s.Vegetation.MorphologicalAdaptations || s.Vegetation.ProblematicVegetation
	return status(s.Overrides.Veg, yes, atypical)
}

func vegReason(s *model.Sheet, v VegetationResult, bp29 bool) string {
	switch {
	case s.Vegetation.RapidTest:
		return "Indicator 1: Rapid Test for Hydrophytic Vegetation"
	case v.DominanceTestPassed:
		return "Indicator 2: Dominance Test > 50%"
	case v.PrevalenceIndex != nil && *v.PrevalenceIndex <= 3.0 && bp29:
		return "Indicator 3: Prevalence Index ≤ 3.0"
	case (s.Vegetation.MorphologicalAdaptations || s.Vegetation.ProblematicVegetation) && bp29:
		return "Indicator 4 / Problematic Hydrophytic Vegetation"
	}
	return "No hydrophytic vegetation indicator met"
}

func soilReason(r SoilResult, yes, atypical bool) string {
	if yes {
		var met []string
		for _, def := range SoilIndicatorCatalog {
			if def.Group != "informational" && r.ResolvedIndicators[def.Key] == model.Met {
				met = append(met, def.Code)
			}
		}
		return "Indicator(s) checked: " + strings.Join(met, ", ")
	}
	if atypical {
		return "No indicator checked; soil marked disturbed or problematic"
	}
	return "No hydric soil indicator checked"
}

func hydroReason(h HydrologyResult, atypical bool) string {
	if h.AutoPresent {
		return "At least one primary or two secondary indicators"
	}
	if atypical {
		return "Indicators not met; hydrology marked disturbed or problematic"
	}
	return "Fewer than one primary or two secondary indicators"
}

// reducedMatrixRemark inserts or removes the workbook's standard reduced-matrix
// note (Page 3 BQ53) in the soil remarks. Only the exact inserted text is
// removed, so anything the user typed is kept.
func (e *Engine) reducedMatrixRemark(remarks string, present bool) string {
	note := e.munsell.ReducedMatrixRemark
	if note == "" {
		return remarks
	}
	has := strings.Contains(remarks, note)
	switch {
	case present && !has:
		if strings.TrimSpace(remarks) == "" {
			return note
		}
		return strings.TrimRight(remarks, " \n") + "\n" + note
	case !present && has:
		out := strings.Replace(remarks, note, "", 1)
		out = strings.ReplaceAll(out, "\n\n\n", "\n\n")
		return strings.TrimSpace(out)
	}
	return remarks
}

func (e *Engine) warnings(s *model.Sheet, v VegetationResult, h HydrologyResult, soil SoilResult, d model.Determination) []string {
	w := []string{}
	surface, table, sat := s.Hydrology.Observations()
	ov := s.Hydrology.IndicatorOverrides
	if ov["A1"] && !surface.Present {
		w = append(w, "Hydrology A1 is checked but Surface Water is not recorded under Field Observations.")
	}
	if ov["A2"] && !(table.Present && table.HasDepth) {
		w = append(w, "Hydrology A2 is checked but the Water Table observation and depth are not recorded.")
	}
	if ov["A3"] && !(sat.Present && sat.HasDepth) {
		w = append(w, "Hydrology A3 is checked but the Saturation observation and depth are not recorded.")
	}
	if v.RapidTestWarning {
		w = append(w, "Rapid Test is checked but not all dominant species are OBL or FACW.")
	}
	if (s.Vegetation.MorphologicalAdaptations || s.Vegetation.ProblematicVegetation) && !d.BP29Met {
		w = append(w, "Indicator 4 / Problematic Vegetation needs hydric soil and wetland hydrology present (or disturbed/problematic).")
	}
	for _, def := range SoilIndicatorCatalog {
		if def.Group == "problematic" && s.Soil.IndicatorOverrides[def.Key] && !d.BS24Met {
			w = append(w, "Problematic soil indicator "+def.Code+" needs hydrophytic vegetation and wetland hydrology present (or disturbed/problematic).")
		}
	}
	if s.Site.State == "OH" && v.Region == "" {
		w = append(w, "Ohio: choose an LRR R or LRR L subregion to look up plant indicator status.")
	}
	return w
}

// ---------------------------------------------------------------------------
// Linked toggles.

// ToggleAction is a checkbox tap from the UI.
type ToggleAction struct {
	Page string `json:"page"` // hydrology | soil | vegetation
	Key  string `json:"key"`  // indicator code / soil key / vegetation flag
	Op   string `json:"op"`   // toggle | reset
}

// ToggleResult carries the state subtrees the UI should replace.
type ToggleResult struct {
	HydrologyOverrides map[string]bool `json:"hydrologyOverrides"`
	SoilOverrides      map[string]bool `json:"soilOverrides"`
	Vegetation         map[string]bool `json:"vegetation"`
	Warnings           []string        `json:"warnings"`
}

// ApplyToggle applies a checkbox tap with the workbook's linked effects
// (VBA double-click handlers):
//   - toggling checks the box if it is not currently checked, otherwise clears it;
//     reset returns the box to its computed value;
//   - Soil A4 (Hydrogen Sulfide) and Hydrology C1 (Hydrogen Sulfide Odor) follow each other;
//   - warnings are returned for checks the workbook would question.
//
// Hydric soil = Yes after a problematic indicator or A2 is checked, and the
// reduced-matrix remark after C4 changes, follow from Evaluate.
func (e *Engine) ApplyToggle(s *model.Sheet, a ToggleAction) ToggleResult {
	cur := e.Evaluate(s)
	hov := copyMap(s.Hydrology.IndicatorOverrides)
	sov := copyMap(s.Soil.IndicatorOverrides)
	vflags := map[string]bool{
		"rapidTest":                s.Vegetation.RapidTest,
		"morphologicalAdaptations": s.Vegetation.MorphologicalAdaptations,
		"problematicVegetation":    s.Vegetation.ProblematicVegetation,
	}
	res := ToggleResult{Warnings: []string{}}
	surface, table, sat := s.Hydrology.Observations()

	switch a.Page {
	case "hydrology":
		if a.Op == "reset" {
			delete(hov, a.Key)
			if a.Key == "C1" {
				delete(sov, "A4")
			}
			break
		}
		next := cur.Hydro.Resolved[a.Key] != model.Met
		hov[a.Key] = next
		if a.Key == "C1" {
			sov["A4"] = next
		}
		if next {
			switch {
			case a.Key == "A1" && !surface.Present:
				res.Warnings = append(res.Warnings, "Surface Water is not recorded as present under Field Observations.")
			case a.Key == "A2" && !(table.Present && table.HasDepth):
				res.Warnings = append(res.Warnings, "Water Table depth is not recorded under Field Observations.")
			case a.Key == "A3" && !(sat.Present && sat.HasDepth):
				res.Warnings = append(res.Warnings, "Saturation depth is not recorded under Field Observations.")
			}
		}
	case "soil":
		if a.Op == "reset" {
			delete(sov, a.Key)
			if a.Key == "A4" {
				delete(hov, "C1")
			}
			break
		}
		next := cur.Soil.ResolvedIndicators[a.Key] != model.Met
		sov[a.Key] = next
		if a.Key == "A4" {
			hov["C1"] = next
		}
		if next && IsProblematicKey(a.Key) && !cur.Determination.BS24Met {
			res.Warnings = append(res.Warnings, "Problematic hydric soil indicators require hydrophytic vegetation and wetland hydrology (or disturbed/problematic conditions).")
		}
	case "vegetation":
		if _, ok := vflags[a.Key]; !ok {
			break
		}
		next := !vflags[a.Key]
		if a.Op == "reset" {
			next = false
		}
		vflags[a.Key] = next
		if next && a.Key == "rapidTest" && !cur.Veg.AllDominantsOblOrFacw {
			res.Warnings = append(res.Warnings, "Rapid Test: not all dominant species are OBL or FACW.")
		}
		if next && (a.Key == "morphologicalAdaptations" || a.Key == "problematicVegetation") && !cur.Determination.BP29Met {
			res.Warnings = append(res.Warnings, "Hydric soil and wetland hydrology must be present (unless disturbed or problematic) to use this indicator.")
		}
	}
	res.HydrologyOverrides, res.SoilOverrides, res.Vegetation = hov, sov, vflags
	return res
}

func copyMap(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
