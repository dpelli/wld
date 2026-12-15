// Package export fills in the official data sheet (ENG FORM 6116-8, NCNE v2.0)
// as the USACE workbook (.xlsm) and as a PDF of its printed pages. Both writers
// take their content from Build, so the two files always agree.
package export

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"wetland/internal/engine"
	"wetland/internal/model"
)

// Form pages, named as in public/data/form_layout.json.
const (
	PageHydrology  = "hydrology"
	PageVegetation = "vegetation"
	PageSoil       = "soil"
	PageVegCont    = "vegetation2" // "Vegetation Continued", used only on overflow
	PagePrivacy    = "privacy"
)

// Source says who decided a cell's value.
type Source int

const (
	// Input is data the user entered; the cell has no formula on the form.
	Input Source = iota
	// Computed is the engine's result for a cell the workbook calculates. The
	// workbook keeps its formula.
	Computed
	// Override is a user's (or workbook macro's) value that replaces the formula.
	Override
)

// Value is the content of one form cell. Num is set for numeric cells.
type Value struct {
	Text   string
	Num    *float64
	Source Source
}

// Blank reports whether the cell shows nothing.
func (v Value) Blank() bool { return v.Num == nil && v.Text == "" }

// Form is the filled-in data sheet: page -> cell reference -> value.
type Form struct {
	Cells    map[string]map[string]Value
	Title    string
	Warnings []string
	// SkipDominanceTest and SkipPrevalenceIndex are the two "do not calculate"
	// form controls on Page 2.
	SkipDominanceTest, SkipPrevalenceIndex bool
}

// UsesVegCont reports whether any species spill over to "Vegetation Continued".
func (f *Form) UsesVegCont() bool {
	for _, v := range f.Cells[PageVegCont] {
		if v.Source == Input && !v.Blank() {
			return true
		}
	}
	return false
}

func (f *Form) set(page, ref string, v Value) {
	if f.Cells[page] == nil {
		f.Cells[page] = map[string]Value{}
	}
	f.Cells[page][ref] = v
}

func (f *Form) text(page, ref, s string) {
	if s = strings.TrimSpace(s); s != "" {
		f.set(page, ref, Value{Text: s})
	}
}

func (f *Form) num(page, ref string, n model.Num) {
	if x, ok := n.Float(); ok {
		f.set(page, ref, Value{Num: &x})
	} else {
		f.text(page, ref, string(n))
	}
}

func (f *Form) tick(page, ref string, on bool) {
	if on {
		f.set(page, ref, Value{Text: model.Met})
	}
}

func (f *Form) yesNo(page, yes, no, answer string) {
	f.tick(page, yes, answer == model.Yes)
	f.tick(page, no, answer == model.No)
}

// result sets a Yes/No pair that the workbook computes. When Yes is typed in, No
// keeps its formula, which clears itself; when No is typed in, Yes must be
// cleared by hand.
func (f *Form) result(page, yes, no, answer string, src Source) {
	y, n := Value{Source: src}, Value{Source: src}
	switch answer {
	case model.Yes:
		y.Text, n.Source = model.Met, Computed
	case model.No:
		n.Text = model.Met
	}
	f.set(page, yes, y)
	f.set(page, no, n)
}

func (f *Form) warn(format string, args ...any) {
	f.Warnings = append(f.Warnings, fmt.Sprintf(format, args...))
}

// hydroCells maps hydrology indicators to their Page 1 checkbox.
var hydroCells = map[string]string{
	"A1": "B26", "A2": "B27", "A3": "B28", "B1": "B29", "B2": "B30", "B3": "B31", "B4": "B32",
	"B5": "B33", "B7": "B34", "B8": "B35", "B9": "P26", "B13": "P27", "B15": "P28", "C1": "P29",
	"C3": "P30", "C4": "P31", "C6": "P32", "C7": "P33", "Other": "P34",
	"B6": "AE25", "B10": "AE26", "B16": "AE27", "C2": "AE28", "C8": "AE29", "C9": "AE30",
	"D1": "AE31", "D2": "AE32", "D3": "AE33", "D4": "AE34", "D5": "AE35",
}

// hydroFormula lists the Page 1 checkboxes that hold a formula; the rest are
// ticked by hand.
var hydroFormula = map[string]bool{
	"A1": true, "A2": true, "A3": true, "B8": true, "C1": true, "C4": true, "C7": true,
	"C2": true, "D3": true, "D5": true,
}

// stratum describes one block of species rows. Page 2 and Vegetation Continued
// share the same rows.
type stratum struct {
	key, label, plot, total string
	rows                    []int
}

var strata = []stratum{
	{"tree", "Tree", "N3", "AA12", []int{4, 5, 6, 7, 8, 9, 10}},
	{"sapling", "Sapling/Shrub", "R13", "AA22", []int{14, 15, 16, 17, 18, 19, 20}},
	{"herb", "Herb", "N23", "AA36", []int{24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35}},
	{"vine", "Woody Vine", "R37", "AA42", []int{38, 39, 40, 41}},
}

// Soil profile rows on Page 3.
const (
	soilFirstRow = 6
	soilLastRow  = 17
)

// soilRemarkWidth is the usable width in points of the profile's Remarks column.
const soilRemarkWidth = 135

// Build fills in the form from the sheet and the engine's evaluation of it.
func Build(s *model.Sheet, r engine.Result) *Form {
	f := &Form{
		Cells:               map[string]map[string]Value{},
		Warnings:            []string{},
		SkipDominanceTest:   s.Vegetation.SkipDominanceTest,
		SkipPrevalenceIndex: s.Vegetation.SkipPrevalenceIndex,
	}
	f.Title = strings.TrimSpace("Wetland Determination Data Sheet " + strings.TrimSpace(s.Site.SamplingPoint))
	f.page1(s, r)
	f.page2(s, r)
	f.page3(s, r)
	return f
}

// formDate turns the UI's YYYY-MM-DD into the form's MM/DD/YYYY.
func formDate(s string) string {
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(s)); err == nil {
		return t.Format("01/02/2006")
	}
	return s
}

func (f *Form) page1(s *model.Sheet, r engine.Result) {
	const p = PageHydrology
	site, h := s.Site, s.Hydrology
	for ref, v := range map[string]string{
		"G2": site.ProjectName, "AC2": site.CityCounty, "AP2": formDate(site.SamplingDate),
		"I3": site.ApplicantOwner, "AI3": site.State, "AQ3": site.SamplingPoint,
		"H4": site.Investigators, "AI4": site.SectionTownshipRange,
		"M5": site.Landform, "AH5": site.LocalRelief, "AR5": string(site.SlopePct),
		"L6": site.Subregion, "S6": string(site.Latitude), "AE6": string(site.Longitude), "AP6": site.Datum,
		"I7": site.SoilMapUnit, "AL7": site.NWIClassification,
		"AI14": site.WetlandSiteID, "B17": site.SummaryRemarks,
		"B43": h.RecordedData, "B46": h.Remarks,
	} {
		f.text(p, ref, v)
	}
	f.yesNo(p, "AD8", "AH8", site.ClimaticTypical)
	f.yesNo(p, "AO9", "AR9", site.NormalCircumstances)
	f.tick(p, "H9", site.DisturbedVeg)
	f.tick(p, "L9", site.DisturbedSoil)
	f.tick(p, "Q9", site.DisturbedHydro)
	f.tick(p, "H10", site.ProblematicVeg)
	f.tick(p, "L10", site.ProblematicSoil)
	f.tick(p, "Q10", site.ProblematicHydro)

	for _, def := range engine.HydrologyCatalog {
		f.indicator(p, hydroCells[def.Code], hydroFormula[def.Code],
			r.Hydro.Resolved[def.Code], r.Hydro.Computed[def.Code], h.IndicatorOverrides, def.Code)
	}

	for _, o := range []struct {
		row     string
		present string
		depth   model.Num
	}{
		{"38", h.SurfaceWaterPresent, h.SurfaceWaterDepth},
		{"39", h.WaterTablePresent, h.WaterTableDepth},
		{"40", h.SaturationPresent, h.SaturationDepth},
	} {
		f.yesNo(p, "M"+o.row, "Q"+o.row, o.present)
		if o.present == model.Yes {
			f.num(p, "W"+o.row, o.depth)
		}
	}

	// Page decisions, and the Summary of Findings that copies them.
	d := r.Determination
	f.result(p, "AO40", "AR40", d.HydroStatus, overridden(s.Overrides.Hydro))
	f.result(p, "Q12", "S12", d.VegStatus, Computed)
	f.result(p, "Q13", "S13", d.SoilStatus, Computed)
	f.result(p, "Q14", "S14", d.HydroStatus, Computed)
	f.result(p, "AJ13", "AN13", d.WetlandStatus, overridden(s.Overrides.Wetland))
}

func overridden(o *string) Source {
	if o != nil && *o != "" {
		return Override
	}
	return Computed
}

// indicator sets one checkbox. A cell with a formula keeps it unless the user
// ticked the box or cleared a suggestion.
func (f *Form) indicator(page, ref string, formula bool, resolved, computed string, overrides map[string]bool, key string) {
	ticked, has := overrides[key]
	switch {
	case !formula:
		if resolved != "" {
			f.set(page, ref, Value{Text: resolved})
		}
	case has && (ticked || computed != ""):
		f.set(page, ref, Value{Text: resolved, Source: Override})
	default:
		f.set(page, ref, Value{Text: resolved, Source: Computed})
	}
}

func (f *Form) page2(s *model.Sheet, r engine.Result) {
	const p = PageVegetation
	v := s.Vegetation
	point := strings.TrimSpace(s.Site.SamplingPoint)
	num := func(page, ref string, x float64, show bool) {
		c := Value{Source: Computed}
		if show {
			c.Num = &x
		}
		f.set(page, ref, c)
	}

	var extra []string
	for _, st := range strata {
		f.text(p, st.plot, v.PlotSizes[st.key])
		i := 0
		left := []string{}
		for _, en := range r.Veg.ResolvedEntries[st.key] {
			name := strings.TrimSpace(en.Species)
			if name == "" && en.Cover.Blank() {
				continue
			}
			status := en.EffectiveStatus
			if status == "NI" { // no indicator status: the form leaves it blank
				status = ""
			}
			dominant := ""
			if en.CoverNum > 0 {
				dominant = model.No
				if en.Dominant {
					dominant = model.Yes
				}
			}
			page, n := p, i
			if n >= len(st.rows) {
				page, n = PageVegCont, n-len(st.rows)
			}
			i++
			if n >= len(st.rows) {
				left = append(left, fmt.Sprintf("%s, %s%%, %s, dominant: %s", name, en.Cover, orDash(status), orDash(dominant)))
				continue
			}
			row := fmt.Sprint(st.rows[n])
			f.text(page, "D"+row, name)
			f.num(page, "AA"+row, en.Cover)
			f.set(page, "AG"+row, Value{Text: dominant, Source: Computed})
			src := Computed
			if status != "" && strings.EqualFold(strings.TrimSpace(en.StatusOverride), status) {
				src = Override
			}
			f.set(page, "AM"+row, Value{Text: status, Source: src})
		}
		if len(left) > 0 {
			extra = append(extra, st.label+" stratum: "+strings.Join(left, "; ")+".")
			f.warn("%s stratum: %d species do not fit on the form and were listed in the Vegetation remarks. Excel leaves them out of its calculations.", st.label, len(left))
		}
		total := r.Veg.StratumTotals[st.key]
		num(p, st.total, total, total > 0)
	}
	remarks := strings.TrimSpace(v.Remarks)
	if len(extra) > 0 {
		remarks = joinLines(remarks, "Additional species (absolute % cover, indicator status): "+strings.Join(extra, " "))
	}
	f.text(p, "B45", remarks)

	// Dominance Test worksheet.
	showDT := !v.SkipDominanceTest && r.Veg.TotalDominants > 0
	num(p, "BF5", float64(r.Veg.HydroDominants), showDT)
	num(p, "BF7", float64(r.Veg.TotalDominants), showDT)
	num(p, "BF9", r.Veg.DominanceRatio, showDT)

	// Prevalence Index worksheet.
	showPI := r.Veg.PrevalenceIndex != nil
	for i, st := range []string{"OBL", "FACW", "FAC", "FACU", "UPL"} {
		row := fmt.Sprint(13 + i)
		num(p, "AZ"+row, r.Veg.CoverByStatus[st], showPI)
		num(p, "BH"+row, r.Veg.CoverByStatus[st]*float64(i+1), showPI)
	}
	num(p, "AZ18", r.Veg.RatedCover, showPI)
	num(p, "BH18", r.Veg.WeightedSum, showPI)
	pi := 0.0
	if showPI {
		pi = *r.Veg.PrevalenceIndex
	}
	num(p, "BG19", pi, showPI)

	// Hydrophytic vegetation indicators and decision.
	f.tick(p, "AT22", v.RapidTest)
	check := func(ref string, on bool) {
		c := Value{Source: Computed}
		if on {
			c.Text = model.Met
		}
		f.set(p, ref, c)
	}
	check("AT23", r.Veg.DominanceTestPassed)
	check("AT24", r.Determination.PIIndicatorChecked)
	f.tick(p, "AT25", v.MorphologicalAdaptations)
	f.tick(p, "AT27", v.ProblematicVegetation)

	src := overridden(s.Overrides.Veg)
	if src == Computed && r.Determination.VegStatus == model.Yes &&
		!v.RapidTest && !r.Veg.DominanceTestPassed && !r.Determination.PIIndicatorChecked {
		// Yes through indicator 4 or Problematic Vegetation alone: the workbook's
		// formula looks only at indicators 1-3 and leaves this to the user.
		src = Override
	}
	f.result(p, "BC41", "BH41", r.Determination.VegStatus, src)

	f.set(p, "BH1", Value{Text: point, Source: Computed})
	if f.UsesVegCont() {
		f.set(PageVegCont, "BH1", Value{Text: point, Source: Computed})
		for _, st := range strata {
			total := r.Veg.StratumTotals[st.key]
			num(PageVegCont, st.total, total, total > 0)
		}
	}
}

func (f *Form) page3(s *model.Sheet, r engine.Result) {
	const p = PageSoil
	row := soilFirstRow
	var notes, extra []string
	for _, l := range s.Soil.Layers {
		if l.DepthStart.Blank() && l.DepthEnd.Blank() && strings.TrimSpace(l.MatrixColor) == "" && len(l.RedoxFeatures) == 0 {
			continue
		}
		depth := strings.TrimSpace(string(l.DepthStart)) + "-" + strings.TrimSpace(string(l.DepthEnd))
		lines := l.RedoxFeatures
		if len(lines) == 0 {
			lines = []model.RedoxFeature{{}}
		}
		for i, rf := range lines {
			contrast := ""
			if strings.Contains(strings.ToUpper(rf.Type), "C") { // concentrations only, as the workbook does
				contrast = r.Soil.RedoxContrasts[l.ID][rf.ID]
			}
			remark := contrast
			if own := strings.TrimSpace(l.Remarks); i == 0 && own != "" {
				remark = own
				if contrast != "" {
					remark = contrast + "; " + own
				}
				if strings.ContainsAny(own, "\r\n") || textWidth(remark, helvetica, 8) > soilRemarkWidth {
					notes = append(notes, depth+" in.: "+own)
					remark = strings.TrimPrefix(contrast+"; see Remarks", "; ")
					if contrast == "" {
						remark = "See Remarks"
					}
				}
			}
			if row > soilLastRow {
				extra = append(extra, soilLine(depth, l, rf, i == 0, contrast))
				continue
			}
			n := fmt.Sprint(row)
			row++
			if i == 0 {
				f.text(p, "B"+n, depth)
				f.text(p, "H"+n, l.MatrixColor)
				f.num(p, "R"+n, l.MatrixPct)
				f.text(p, "AQ"+n, l.Texture)
			}
			f.text(p, "V"+n, rf.Color)
			f.num(p, "AE"+n, rf.Pct)
			f.text(p, "AI"+n, rf.Type)
			f.text(p, "AM"+n, rf.Location)
			f.text(p, "AY"+n, remark)
		}
	}
	remarks := strings.TrimSpace(r.SoilRemarks)
	if len(notes) > 0 {
		remarks = joinLines(remarks, strings.Join(notes, "\n"))
	}
	if len(extra) > 0 {
		remarks = joinLines(remarks, "Additional profile rows: "+strings.Join(extra, "; ")+".")
		f.warn("The soil profile needs %d more row(s) than the form has. They were listed in the Soil remarks. Excel leaves them out of its calculations.", len(extra))
	}
	f.text(p, "B40", remarks)

	onlyMacro := true // Hydric Soil = Yes rests only on A2 or a problematic indicator
	for _, def := range engine.SoilIndicatorCatalog {
		if def.Group == "informational" {
			continue
		}
		resolved := r.Soil.ResolvedIndicators[def.Key]
		f.indicator(p, def.Cell, def.Key != "P-Other", resolved,
			r.Soil.ComputedIndicators[def.Key], s.Soil.IndicatorOverrides, def.Key)
		if resolved == model.Met && def.Group == "standard" && def.Key != "A2" {
			onlyMacro = false
		}
	}

	f.text(p, "G36", s.Soil.RestrictiveType)
	f.num(p, "K37", s.Soil.RestrictiveDepth)

	src := overridden(s.Overrides.Soil)
	if src == Computed && r.Determination.SoilStatus == model.Yes && onlyMacro {
		src = Override // the workbook's macro types this X; no formula gives it
	}
	f.result(p, "BE37", "BI37", r.Determination.SoilStatus, src)
	f.set(p, "BF1", Value{Text: strings.TrimSpace(s.Site.SamplingPoint), Source: Computed})
}

// soilLine describes a profile row that has no room on the form.
func soilLine(depth string, l model.SoilLayer, rf model.RedoxFeature, first bool, contrast string) string {
	parts := []string{depth + " in."}
	if first {
		parts = append(parts, strings.TrimSpace(fmt.Sprintf("matrix %s %s%%", l.MatrixColor, l.MatrixPct)), l.Texture)
	}
	if rf.Color != "" {
		parts = append(parts, strings.TrimSpace(fmt.Sprintf("redox %s %s%% %s %s %s", rf.Color, rf.Pct, rf.Type, rf.Location, strings.ToLower(contrast))))
	}
	out := parts[:0]
	for _, x := range parts {
		if x != "" {
			out = append(out, x)
		}
	}
	return strings.Join(out, ", ")
}

func joinLines(a, b string) string {
	if a == "" {
		return b
	}
	return a + "\n" + b
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// sortedKeys returns the keys of m in order, so output is reproducible.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
