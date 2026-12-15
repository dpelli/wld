package engine

import (
	"sort"
	"strings"

	"wetland/internal/model"
)

// combo is one "Indicator Combinations" block (Page 3 rows 39-54): two
// indicators that are each too thin on their own may together meet the
// thickness requirement. Each layer counts once, toward whichever indicator it
// qualifies for.
type combo struct {
	cell     string // result cell (row 53)
	a, b     string // calc keys in soilBlocks.calc
	minThick float64
	maxStart float64 // Max Start Depth (runMaxStart) ...
	capDepth float64 // ... or Max Comp. Depth (runCapped) when > 0
	s7       bool    // Dark Surface combination: needs a chroma ≤ 2 layer below, else > min
	f1List   bool    // restricted to LRR K, L, R subregions in CO58:CO80
}

var combos = []combo{
	{cell: "BZ53", a: "S5", b: "S7", minThick: 4, maxStart: 6, s7: true},
	{cell: "CG53", a: "S5", b: "F1", minThick: 4, maxStart: 6, f1List: true},
	{cell: "CN53", a: "S5", b: "F3", minThick: 4, maxStart: 6},
	{cell: "CU53", a: "S5", b: "F3", minThick: 6, maxStart: 10},
	{cell: "DB53", a: "S5", b: "F6", minThick: 4, maxStart: 6},
	{cell: "DI53", a: "S5", b: "F7", minThick: 4, maxStart: 6},
	{cell: "DP53", a: "S7", b: "F1", minThick: 4, maxStart: 6, s7: true, f1List: true},
	{cell: "DW53", a: "S7", b: "F3", minThick: 4, maxStart: 6, s7: true},
	{cell: "ED53", a: "S7", b: "F3", minThick: 6, maxStart: 10, s7: true},
	{cell: "EK53", a: "S7", b: "F6", minThick: 4, maxStart: 6, s7: true},
	{cell: "ER53", a: "S7", b: "F7", minThick: 4, maxStart: 6, s7: true},
	{cell: "EY53", a: "F1", b: "F3", minThick: 4, maxStart: 6, f1List: true},
	{cell: "FF53", a: "F1", b: "F3", minThick: 6, maxStart: 10, f1List: true},
	{cell: "FM53", a: "F1", b: "F6", minThick: 4, maxStart: 6, f1List: true},
	{cell: "FT53", a: "F1", b: "F7", minThick: 4, maxStart: 6, f1List: true},
	{cell: "GA53", a: "F3", b: "F6", minThick: 4, capDepth: 12},
	{cell: "GH53", a: "F3", b: "F6", minThick: 6, maxStart: 10},
	{cell: "GO53", a: "F3", b: "F7", minThick: 4, capDepth: 12},
	{cell: "GV53", a: "F3", b: "F7", minThick: 6, maxStart: 10},
	{cell: "HC53", a: "F6", b: "F7", minThick: 4, capDepth: 12},
}

// comboRT is the running total each combination block reads for an indicator
// (row 41 references). F3 always uses the F3(b) total GZ, also in the "(a)" blocks.
var comboRT = map[string]string{"S5": "S5", "S7": "S7", "F1": "F1", "F3": "F3b", "F6": "F6", "F7": "F7"}

// increments returns how much each layer added to a running total (0 where the
// total stayed the same or was reset).
func increments(rt []float64) []float64 {
	out := make([]float64, len(rt))
	prev := 0.0
	for i, v := range rt {
		if v > prev {
			out[i] = v - prev
		}
		prev = v
	}
	return out
}

// comboLabels names the indicators of each combination for UI reasons.
var comboLabels = map[string]string{
	"BZ53": "S5 + S7", "CG53": "S5 + F1", "CN53": "S5 + F3", "CU53": "S5 + F3",
	"DB53": "S5 + F6", "DI53": "S5 + F7", "DP53": "S7 + F1", "DW53": "S7 + F3",
	"ED53": "S7 + F3", "EK53": "S7 + F6", "ER53": "S7 + F7", "EY53": "F1 + F3",
	"FF53": "F1 + F3", "FM53": "F1 + F6", "FT53": "F1 + F7", "GA53": "F3 + F6",
	"GH53": "F3 + F6", "GO53": "F3 + F7", "GV53": "F3 + F7", "HC53": "F6 + F7",
}

// combine evaluates the combination blocks and the final S5 (FK18), S7 (FR18),
// F1 (GN18), F3 (GW18), F6 (HD18) and F7 (HI18) results.
func (p *profile) combine(b *soilBlocks, subregion string, interrupted map[string]bool) {
	f1Allowed := p.e.inList("CO58:CO80", subregion)
	for _, c := range combos {
		qa, qb := b.calc[c.a], b.calc[c.b]
		// A layer contributes what it added to each indicator's own running total
		// (so each indicator's start-depth rule still applies), and only once:
		// the larger of the two. The workbook (columns like EI/EJ) instead sums the
		// running totals row by row, which counts layers more than once.
		da, db := increments(b.rt[comboRT[c.a]]), increments(b.rt[comboRT[c.b]])
		q := make([]float64, len(p.L))
		for i := range q {
			q[i] = da[i]
			if db[i] > q[i] {
				q[i] = db[i]
			}
		}
		var rt []float64
		if c.capDepth > 0 {
			rt = p.runCapped(q, c.minThick, c.capDepth, true)
		} else {
			rt = p.runMaxStart(q, c.minThick, c.maxStart, false)
		}
		total := last(rt)
		enough := total >= c.minThick
		if c.s7 && !b.fu {
			enough = total > c.minThick
		}
		ok := enough && sum(qa) > 0 && sum(qb) > 0
		if c.f1List && !f1Allowed {
			ok = false
		}
		if ok {
			b.cells[c.cell] = possibleCombo
		} else {
			b.cells[c.cell] = ""
		}
	}

	is := func(cell string) bool { return b.cells[cell] == possibleCombo }
	blank := func(cell string) bool { return b.cells[cell] == "" }
	type partner struct {
		base   string   // partner indicator's own result cell (must be blank)
		combos []string // combination result cells
	}
	type fin struct {
		cell, base string
		partners   []partner
		f1Combo    []string // combination with F1 (allowed even when interrupted)
		key        string
	}
	finals := []fin{
		{"FK18", "FJ18", []partner{{"FQ18", []string{"BZ53"}}, {"GM18", []string{"CG53"}}, {"GV18", []string{"CN53", "CU53"}}, {"HC18", []string{"DB53"}}, {"HH18", []string{"DI53"}}}, []string{"CG53"}, "S5"},
		{"FR18", "FQ18", []partner{{"GM18", []string{"DP53"}}, {"FJ18", []string{"BZ53"}}, {"GV18", []string{"DW53", "ED53"}}, {"HC18", []string{"EK53"}}, {"HH18", []string{"ER53"}}}, []string{"DP53"}, "S7"},
		{"GN18", "GM18", []partner{{"FQ18", []string{"DP53"}}, {"FJ18", []string{"CG53"}}, {"GV18", []string{"EY53", "FF53"}}, {"HC18", []string{"FM53"}}, {"HH18", []string{"FT53"}}}, nil, "F1"},
		{"GW18", "GV18", []partner{{"FJ18", []string{"CN53", "CU53"}}, {"FQ18", []string{"DW53", "ED53"}}, {"GM18", []string{"EY53", "FF53"}}, {"HC18", []string{"GA53", "GH53"}}, {"HH18", []string{"GO53", "GV53"}}}, []string{"EY53", "FF53"}, "F3"},
		{"HD18", "HC18", []partner{{"FJ18", []string{"DB53"}}, {"FQ18", []string{"EK53"}}, {"GM18", []string{"FM53"}}, {"GV18", []string{"GA53", "GH53"}}, {"HH18", []string{"HC53"}}}, []string{"FM53"}, "F6"},
		{"HI18", "HH18", []partner{{"FJ18", []string{"DI53"}}, {"FQ18", []string{"ER53"}}, {"GM18", []string{"FT53"}}, {"GV18", []string{"GO53", "GV53"}}, {"HC18", []string{"HC53"}}}, []string{"FT53"}, "F7"},
	}
	reasons := map[string]string{}
	for _, f := range finals {
		base := b.cells[f.base]
		res := ""
		if !interrupted[f.key] {
			if base != "" {
				res = base
			} else {
				for _, pr := range f.partners {
					if !blank(pr.base) {
						continue
					}
					for _, cc := range pr.combos {
						if is(cc) {
							res = possibleCombo
							reasons[f.cell] = comboLabels[cc]
						}
					}
				}
			}
		} else if f.f1Combo != nil && !b.gq && base == "" && blank("GM18") {
			// Interrupted, but F1 is not: a combination with F1 may still apply.
			for _, cc := range f.f1Combo {
				if is(cc) {
					res = possibleCombo
					reasons[f.cell] = comboLabels[cc]
				}
			}
		}
		b.cells[f.cell] = res
	}
	for k, v := range reasons {
		b.cells["reason:"+k] = v
	}
}

// ---------------------------------------------------------------------------
// Form checkboxes.

// SoilIndicatorDef describes one checkbox on Page 3.
type SoilIndicatorDef struct {
	Key   string `json:"key"` // override key: the code, or "P-<code>" for problematic indicators
	Code  string `json:"code"`
	Group string `json:"group"` // standard | problematic | informational
	Label string `json:"label"`
	Note  string `json:"note,omitempty"` // LRR/MLRA restriction shown on the form
	Cell  string `json:"cell"`
}

// SoilIndicatorCatalog lists the form's hydric soil indicators in form order
// (columns B, V and AT), plus A16, which the workbook evaluates without a checkbox.
var SoilIndicatorCatalog = []SoilIndicatorDef{
	{"A1", "A1", "standard", "Histosol", "", "B20"},
	{"A2", "A2", "standard", "Histic Epipedon", "", "B21"},
	{"A3", "A3", "standard", "Black Histic", "", "B22"},
	{"A4", "A4", "standard", "Hydrogen Sulfide", "", "B23"},
	{"A5", "A5", "standard", "Stratified Layers", "", "B24"},
	{"A11", "A11", "standard", "Depleted Below Dark Surface", "", "B25"},
	{"A12", "A12", "standard", "Thick Dark Surface", "", "B26"},
	{"A17", "A17", "standard", "Mesic Spodic", "MLRA 144A, 145, 149B", "B27"},
	{"A18", "A18", "standard", "Iron Monosulfide", "", "B29"},
	{"S1", "S1", "standard", "Sandy Mucky Mineral", "", "B30"},
	{"S4", "S4", "standard", "Sandy Gleyed Matrix", "", "B31"},
	{"S5", "S5", "standard", "Sandy Redox", "", "B32"},
	{"S6", "S6", "standard", "Stripped Matrix", "", "B33"},
	{"S7", "S7", "standard", "Dark Surface", "", "V20"},
	{"S8", "S8", "standard", "Polyvalue Below Surface", "LRR R, MLRA 149B", "V21"},
	{"S9", "S9", "standard", "Thin Dark Surface", "LRR R, MLRA 149B", "V23"},
	{"S11", "S11", "standard", "High Chroma Sands", "LRR K, L", "V24"},
	{"F1", "F1", "standard", "Loamy Mucky Mineral", "LRR K, L", "V25"},
	{"F2", "F2", "standard", "Loamy Gleyed Matrix", "", "V26"},
	{"F3", "F3", "standard", "Depleted Matrix", "", "V27"},
	{"F6", "F6", "standard", "Redox Dark Surface", "", "V28"},
	{"F7", "F7", "standard", "Depleted Dark Surface", "", "V29"},
	{"F8", "F8", "standard", "Redox Depressions", "", "V30"},
	{"F10", "F10", "standard", "Marl", "LRR K, L", "V31"},
	{"F21", "F21", "standard", "Red Parent Material", "MLRA 145", "V32"},
	{"P-A10", "A10", "problematic", "2 cm Muck", "LRR K, L, MLRA 149B", "AT20"},
	{"P-S3", "S3", "problematic", "5 cm Mucky Peat or Peat", "LRR K, L, R", "AT21"},
	{"P-S8", "S8", "problematic", "Polyvalue Below Surface", "LRR K, L", "AT22"},
	{"P-S9", "S9", "problematic", "Thin Dark Surface", "LRR K, L", "AT23"},
	{"P-F12", "F12", "problematic", "Iron-Manganese Masses", "LRR K, L, R", "AT24"},
	{"P-F19", "F19", "problematic", "Piedmont Floodplain Soils", "MLRA 149B", "AT25"},
	{"P-F21", "F21", "problematic", "Red Parent Material", "outside MLRA 145", "AT26"},
	{"P-F22", "F22", "problematic", "Very Shallow Dark Surface", "", "AT27"},
	{"P-Other", "Other", "problematic", "Other (Explain in Remarks)", "", "AT28"},
	{"A16", "A16", "informational", "Coast Prairie Redox", "not on ENG Form 6116-8 NCNE", "EE18"},
}

// IsProblematicKey reports a problematic-indicator override key.
func IsProblematicKey(key string) bool { return strings.HasPrefix(key, "P-") }

// sourceCell maps a form cell to the helper cell it reads when no rule is loaded.
var defaultSource = map[string]string{
	"B20": "CK18", "B21": "CQ18", "B22": "CU18", "B23": "DA6", "B24": "DB18", "B25": "DO18",
	"B26": "DW18", "B27": "EH18", "B29": "ES18", "B30": "EU18", "B31": "FF18", "B32": "FK18",
	"B33": "FO18", "V20": "FR18", "V21": "FX18", "V23": "GF18", "V24": "GJ18", "V25": "GN18",
	"V26": "GR18", "V27": "GW18", "V28": "HD18", "V29": "HI18", "V30": "HT18", "V31": "HW18",
	"V32": "IN18", "AT20": "DJ18", "AT21": "EZ18", "AT22": "FX18", "AT23": "GF18", "AT24": "HY18",
	"AT25": "IG18", "AT26": "IN18", "AT27": "IU18", "EE18": "EE18",
}

// indicatorReasons summarise each indicator's definition for the UI.
var indicatorReasons = map[string]string{
	"CK18": "≥ 16 in. of organic material in the upper 32 in. (or organic material over a restrictive layer); confirm",
	"CQ18": "≥ 8 in. of organic material at the surface over mineral soil with chroma ≤ 2",
	"CU18": "≥ 8 in. of dark (10YR or yellower, value ≤ 3, chroma ≤ 1) organic material starting within 6 in.",
	"DA6":  "Hydrogen sulfide odor (hydrology C1) recorded",
	"DB18": "Stratified layers starting within 6 in.; confirm",
	"DO18": "Depleted or gleyed matrix starting within 12 in. below a dark surface",
	"DW18": "≥ 12 in. dark surface (value ≤ 2.5, chroma ≤ 1) over a depleted/gleyed matrix",
	"EH18": "Spodic-like dark surface over a lighter or dark subsurface; confirm",
	"ES18": "Dark (value ≤ 4, chroma ≤ 2) concentrations starting within 10 in.; check for iron monosulfide",
	"EU18": "≥ 2 in. of mucky sand starting within 6 in.",
	"FF18": "Sandy gleyed matrix (≥ 60%) starting within 6 in.",
	"FK18": "≥ 4 in. sandy, chroma ≤ 2 matrix with ≥ 2% distinct/prominent redox starting within 6 in.",
	"FO18": "Sandy layer within 6 in. with ≥ 10% stripped areas; confirm",
	"FR18": "≥ 4 in. dark sandy surface (value ≤ 3, chroma ≤ 1) starting within 6 in.; confirm",
	"FX18": "Dark sandy surface over a mixed dark/light layer; confirm",
	"GF18": "≥ 2 in. dark sandy surface over value ≤ 4, chroma ≤ 1; confirm",
	"GJ18": "≥ 2 in. sandy, chroma ≤ 4 with ≥ 2% distinct/prominent redox within 4 in.; confirm",
	"GN18": "≥ 4 in. mucky loam/clay starting within 6 in.",
	"GR18": "Loamy gleyed matrix (≥ 60%) starting within 12 in.",
	"GW18": "Depleted matrix: ≥ 2 in. within the upper 6 in. or ≥ 6 in. starting within 10 in.",
	"HD18": "≥ 4 in. dark loamy surface with distinct/prominent redox within 12 in.",
	"HI18": "≥ 4 in. dark loamy surface with ≥ 10%/20% redox depletions within 12 in.",
	"HT18": "≥ 2 in. with ≥ 5% distinct/prominent redox within 6 in. (closed depressions only); confirm",
	"HW18": "Light (value ≥ 5) loamy layer starting within 4 in.; X when Marl Deposits (B15) is checked",
	"HY18": "Iron-manganese masses (≥ 2%) in a chroma ≤ 2 loamy layer within 12 in.; confirm",
	"IG18": "≥ 6 in. loamy, chroma ≤ 3 with ≥ 20% distinct/prominent redox starting within 10 in.; confirm",
	"IN18": "≥ 4 in. red (7.5YR or redder) loamy layer with ≥ 10% redox starting within 10 in.",
	"IU18": "Very shallow dark surface over bedrock within 10 in.; confirm",
	"DJ18": "≥ 0.75 in. of muck (value ≤ 3, chroma ≤ 1) starting within 6 in.",
	"EZ18": "≥ 2 in. of mucky peat or peat starting within 6 in. over sand",
	"EE18": "≥ 4 in. with ≥ 2% redox starting within 6 in.",
}

// SoilResult is Page 3's indicator output.
type SoilResult struct {
	ValidationErrors        []string                     `json:"validationErrors"`
	ComputedIndicators      map[string]string            `json:"computedIndicators"`
	ResolvedIndicators      map[string]string            `json:"resolvedIndicators"`
	Reasons                 map[string]string            `json:"reasons"`
	Eligible                map[string]bool              `json:"eligible"`
	Blocks                  map[string]string            `json:"blocks"`
	HasReducedMatrixUpper12 bool                         `json:"hasReducedMatrixUpper12"`
	ThinMuckSurface         bool                         `json:"thinMuckSurface"`
	RedoxContrasts          map[string]map[string]string `json:"redoxContrasts"`
	Catalog                 []SoilIndicatorDef           `json:"catalog"`
}

// evaluateSoil computes Page 3's checkbox suggestions. c1 and marl are the
// resolved hydrology C1 and B15 checkboxes; bs24 is the vegetation/hydrology gate.
func (e *Engine) evaluateSoil(s *model.Sheet, c1, marl, bs24 bool) SoilResult {
	p := e.buildProfile(&s.Soil)
	blocks := p.runSoilBlocks(s.Site.Subregion, c1, marl)
	r := SoilResult{
		ValidationErrors:   e.SoilValidation(&s.Soil),
		ComputedIndicators: map[string]string{},
		ResolvedIndicators: map[string]string{},
		Reasons:            map[string]string{},
		Eligible:           map[string]bool{},
		Blocks:             map[string]string{},
		RedoxContrasts:     map[string]map[string]string{},
		Catalog:            SoilIndicatorCatalog,
	}
	for k, v := range blocks.cells {
		if !strings.HasPrefix(k, "reason:") && k != "comboReason" {
			r.Blocks[k] = v
		}
	}
	r.HasReducedMatrixUpper12 = blocks.c4

	// Thin Muck Surface (hydrology C7, Page 1 AT32): first layer ≤ 1 in. thick and Muck.
	if len(s.Soil.Layers) > 0 {
		l0 := s.Soil.Layers[0]
		st, ok1 := l0.DepthStart.Float()
		en, ok2 := l0.DepthEnd.Float()
		r.ThinMuckSurface = ok1 && ok2 && en > st && en-st <= 1 && normTexture(l0.Texture) == TexMuck
	}

	for _, l := range p.L {
		m := map[string]string{}
		for _, rr := range l.Redox {
			if rr.ID != "" {
				m[rr.ID] = rr.Contrast
			}
		}
		if l.ID != "" {
			r.RedoxContrasts[l.ID] = m
		}
	}

	rules := map[string]model.EligibilityRule{}
	for _, rule := range e.rules {
		rules[rule.Cell] = rule
	}
	for _, def := range SoilIndicatorCatalog {
		if def.Code == "Other" {
			r.ComputedIndicators[def.Key] = ""
			r.Eligible[def.Key] = true
			continue
		}
		rule, hasRule := rules[def.Cell]
		src := defaultSource[def.Cell]
		if hasRule && rule.Source != "" {
			src = rule.Source
		}
		v := blocks.cells[src]
		out, eligible := applyRule(e, rule, hasRule, v, s.Site.Subregion, bs24)
		r.ComputedIndicators[def.Key] = out
		r.Eligible[def.Key] = eligible
		if out != "" {
			reason := indicatorReasons[src]
			if v == possibleCombo {
				if c := blocks.cells["reason:"+src]; c != "" {
					reason = "Possible by combination of indicators " + c + "; confirm"
				}
			}
			r.Reasons[def.Key] = reason
		}
	}
	for _, def := range SoilIndicatorCatalog {
		r.ResolvedIndicators[def.Key] = resolve(s.Soil.IndicatorOverrides, def.Key, r.ComputedIndicators[def.Key])
	}
	return r
}

// applyRule turns a helper result into the checkbox value using the eligibility
// rule from subregions.json. It also reports whether the subregion allows the
// indicator at all (for the UI).
func applyRule(e *Engine, rule model.EligibilityRule, hasRule bool, v, subregion string, bs24 bool) (string, bool) {
	display := func(x string) string {
		if x == possibleCombo {
			return model.Possible
		}
		return x
	}
	if !hasRule {
		return display(v), true
	}
	eligible := listOK(e, rule, subregion)
	gateOK := rule.Gate != "BS24" || bs24
	var when bool
	switch rule.When {
	case "X":
		when = v == model.Met
	case "?":
		when = v == model.Possible
	default:
		when = v != ""
	}
	if !when || !eligible || !gateOK {
		return "", eligible
	}
	if rule.Result == "source" || rule.Result == "" {
		return display(v), true
	}
	return rule.Result, true
}

func listOK(e *Engine, rule model.EligibilityRule, subregion string) bool {
	if rule.List == "" {
		return true
	}
	in := e.inList(rule.List, subregion)
	if rule.Mode == "notIn" {
		return !in
	}
	return in
}

// resolve applies a user override: true = checked, false = cleared, absent = computed.
func resolve(overrides map[string]bool, key, computed string) string {
	if ov, ok := overrides[key]; ok {
		if ov {
			return model.Met
		}
		return model.NotMet
	}
	return computed
}

// SortedKeys returns map keys in order (helper for deterministic output).
func SortedKeys[M ~map[string]V, V any](m M) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
