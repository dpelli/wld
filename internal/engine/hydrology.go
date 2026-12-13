package engine

import (
	"wetland/internal/model"
)

// HydrologyIndicatorDef is one Page 1 indicator checkbox.
type HydrologyIndicatorDef struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Primary bool   `json:"primary"`
}

// HydrologyCatalog lists the Page 1 indicators in form order.
var HydrologyCatalog = []HydrologyIndicatorDef{
	{"A1", "Surface Water", true}, {"A2", "High Water Table", true}, {"A3", "Saturation", true},
	{"B1", "Water Marks", true}, {"B2", "Sediment Deposits", true}, {"B3", "Drift Deposits", true},
	{"B4", "Algal Mat or Crust", true}, {"B5", "Iron Deposits", true}, {"B7", "Inundation Visible on Aerial Imagery", true},
	{"B8", "Sparsely Vegetated Concave Surface", true}, {"B9", "Water-Stained Leaves", true},
	{"B13", "Aquatic Fauna", true}, {"B15", "Marl Deposits", true}, {"C1", "Hydrogen Sulfide Odor", true},
	{"C3", "Oxidized Rhizospheres on Living Roots", true}, {"C4", "Presence of Reduced Iron", true},
	{"C6", "Recent Iron Reduction in Tilled Soils", true}, {"C7", "Thin Muck Surface", true},
	{"Other", "Other (Explain in Remarks)", true},
	{"B6", "Surface Soil Cracks", false}, {"B10", "Drainage Patterns", false}, {"B16", "Moss Trim Lines", false},
	{"C2", "Dry-Season Water Table", false}, {"C8", "Crayfish Burrows", false},
	{"C9", "Saturation Visible on Aerial Imagery", false}, {"D1", "Stunted or Stressed Plants", false},
	{"D2", "Geomorphic Position", false}, {"D3", "Shallow Aquitard", false},
	{"D4", "Microtopographic Relief", false}, {"D5", "FAC-Neutral Test", false},
}

// HydrologyResult mirrors the prototype's hydroCalc object.
type HydrologyResult struct {
	Computed       map[string]string `json:"computed"`
	Resolved       map[string]string `json:"resolved"`
	Reasons        map[string]string `json:"reasons"`
	PrimaryCount   int               `json:"primaryCount"`
	SecondaryCount int               `json:"secondaryCount"`
	AutoPresent    bool              `json:"autoPresent"`
	Status         string            `json:"status"`
}

// hydroInputs are the values hydrology needs from the other pages.
type hydroInputs struct {
	facNeutral   bool // vegetation FAC-neutral test (D5)
	sparseHerb   bool // B8 hint
	reducedIron  bool // soil JA18 (C4)
	thinMuck     bool // first soil layer ≤ 1 in. of muck (C7)
	soilA4Ticked bool // soil A4 checked by the user (DA8, feeds C1)
}

// Hydrology computes the Page 1 indicator suggestions (hidden AT26:AU28) and
// Wetland Hydrology Present.
func (e *Engine) Hydrology(s *model.Sheet, in hydroInputs) HydrologyResult {
	h := s.Hydrology
	surface, table, sat := h.Observations()
	restr, restrOK := s.Soil.RestrictiveDepth.Float()
	r := HydrologyResult{Computed: map[string]string{}, Resolved: map[string]string{}, Reasons: map[string]string{}}
	set := func(code, v, why string) {
		if v != "" {
			r.Computed[code] = v
			r.Reasons[code] = why
		}
	}

	// A1 (AT26): Surface Water present.
	if surface.Present {
		set("A1", model.Met, "Surface water observed")
	}
	// A2 (AT27): Water Table present at ≤ 12 in.
	if table.Present && table.HasDepth && table.Depth <= 12 {
		set("A2", model.Met, "Water table at ≤ 12 in.")
	}
	// A3 (AT28): Saturation at ≤ 12 in., above the water table or a restrictive layer within 12 in.
	if sat.Present && sat.HasDepth && sat.Depth <= 12 &&
		((table.Present && table.HasDepth && table.Depth > sat.Depth) ||
			(restrOK && restr <= 12 && restr > sat.Depth)) {
		set("A3", model.Met, "Saturation at ≤ 12 in. above the water table or a restrictive layer")
	}
	// B8 (AT29): herb cover < 5% while other strata have cover.
	if in.sparseHerb {
		set("B8", model.Possible, "Herb stratum cover < 5% with other strata present; confirm concave surface")
	}
	// C1 (AT30): soil A4 (Hydrogen Sulfide) checked.
	if in.soilA4Ticked {
		set("C1", model.Met, "Soil indicator A4 (Hydrogen Sulfide) checked")
	}
	// C4 (AT31): reduced matrix within 12 in. (JA18).
	if in.reducedIron {
		set("C4", model.Met, "Reduced matrix (RM) recorded in a layer starting within 12 in.")
	}
	// C7 (AT32): first layer ≤ 1 in. of muck.
	if in.thinMuck {
		set("C7", model.Met, "Surface layer is ≤ 1 in. of muck")
	}
	// C2 (AU26): water table at 12-24 in.
	if table.Present && table.HasDepth && table.Depth > 12 && table.Depth <= 24 {
		set("C2", model.Possible, "Water table at 12–24 in.; confirm dry-season conditions")
	}
	// D5 (AU28): FAC-neutral test.
	if in.facNeutral {
		set("D5", model.Met, "More OBL/FACW than FACU/UPL dominants")
	}
	resolveAll := func() {
		for _, d := range HydrologyCatalog {
			r.Resolved[d.Code] = resolve(h.IndicatorOverrides, d.Code, r.Computed[d.Code])
		}
	}
	resolveAll()
	// D3 (AU27): restrictive layer within 24 in.; X when A1 or A2 is checked.
	if restrOK && restr <= 24 {
		v := model.Possible
		if r.Resolved["A1"] == model.Met || r.Resolved["A2"] == model.Met {
			v = model.Met
		}
		set("D3", v, "Restrictive layer within 24 in.")
		resolveAll()
	}

	for _, d := range HydrologyCatalog {
		if r.Resolved[d.Code] != model.Met {
			continue
		}
		if d.Primary {
			r.PrimaryCount++
		} else {
			r.SecondaryCount++
		}
	}
	r.AutoPresent = r.PrimaryCount >= 1 || r.SecondaryCount >= 2
	switch {
	case s.Overrides.Hydro != nil && *s.Overrides.Hydro != "":
		r.Status = *s.Overrides.Hydro
	case r.AutoPresent:
		r.Status = model.Yes
	case s.Site.HydroAtypical():
		r.Status = model.Undetermined
	default:
		r.Status = model.No
	}
	return r
}
