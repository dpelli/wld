package engine

import (
	"math"
	"sort"
	"strings"

	"wetland/internal/model"
)

// Indicator status weights for the Prevalence Index (Page 2).
var statusWeight = map[string]float64{"OBL": 1, "FACW": 2, "FAC": 3, "FACU": 4, "UPL": 5}

// ResolvedEntry is a species row with its looked-up and effective status.
type ResolvedEntry struct {
	model.VegetationEntry
	LookupStatus    string  `json:"lookupStatus"`
	EffectiveStatus string  `json:"effectiveStatus"`
	CoverNum        float64 `json:"coverNum"`
	Dominant        bool    `json:"dominant"`
	InPlantList     bool    `json:"inPlantList"`
}

// StratumDominance is the 50/20 result for one stratum.
type StratumDominance struct {
	TotalCover  float64  `json:"totalCover"`
	Threshold50 float64  `json:"threshold50"`
	Threshold20 float64  `json:"threshold20"`
	DominantIDs []string `json:"dominantIds"`
	Skipped     bool     `json:"skipped"`
}

// VegetationResult mirrors the prototype's vegCalc object.
type VegetationResult struct {
	Region                string                      `json:"region"`
	ResolvedEntries       map[string][]ResolvedEntry  `json:"resolvedEntries"`
	StratumTotals         map[string]float64          `json:"stratumTotals"`
	StratumDominance      map[string]StratumDominance `json:"stratumDominance"`
	TotalDominants        int                         `json:"totalDominants"`
	HydroDominants        int                         `json:"hydroDominants"`
	DominanceRatio        float64                     `json:"dominanceRatio"` // A/B rounded to 3 decimals
	DominancePct          float64                     `json:"dominancePct"`
	DominanceTestPassed   bool                        `json:"dominanceTestPassed"`
	CoverByStatus         map[string]float64          `json:"coverByStatus"`
	RatedCover            float64                     `json:"ratedCover"`
	TotalAllCover         float64                     `json:"totalAllCover"`
	RatedRatio            float64                     `json:"ratedRatio"`
	WeightedSum           float64                     `json:"weightedSum"`
	PrevalenceIndex       *float64                    `json:"prevalenceIndex"`
	AllDominantsOblOrFacw bool                        `json:"allDominantsOblOrFacw"`
	FacNeutralMet         bool                        `json:"facNeutralMet"`
	SparselyVegetatedHerb bool                        `json:"sparselyVegetatedHerb"`
	RapidTestWarning      bool                        `json:"rapidTestWarning"`
}

func round(x float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(x*p) / p
}

// normStatus returns OBL/FACW/FAC/FACU/UPL or "".
func normStatus(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if _, ok := statusWeight[s]; ok {
		return s
	}
	return ""
}

// Dominance applies the 50/20 rule to one stratum (Page 2 AG, CF:CH):
//  1. sort covers, largest first;
//  2. take cover values until their cumulative share exceeds 50% of the stratum
//     total; species having any of those cover values are dominant (ties included);
//  3. any other species with ≥ 20% of the total is also dominant;
//  4. a stratum with total cover < 5% has no dominants unless it is the only
//     stratum with any cover.
func Dominance(entries []ResolvedEntry, soleVegetated bool) StratumDominance {
	total := 0.0
	covers := []float64{}
	for _, en := range entries {
		if en.CoverNum > 0 && strings.TrimSpace(en.Species) != "" {
			total += en.CoverNum
			covers = append(covers, en.CoverNum)
		}
	}
	d := StratumDominance{TotalCover: total, Threshold50: total * 0.5, Threshold20: total * 0.2, DominantIDs: []string{}}
	if total == 0 {
		d.Skipped = true
		return d
	}
	if total < 5 && !soleVegetated {
		d.Skipped = true
		return d
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(covers)))
	domValues := map[float64]bool{}
	cum := 0.0
	for _, c := range covers {
		if cum > 0.5 { // CH5: IF(AND(CF5>0,SUM(CG$4:CG4)>0.5),"",CF5)
			break
		}
		domValues[c] = true
		cum += c / total
	}
	for _, en := range entries {
		if en.CoverNum <= 0 || strings.TrimSpace(en.Species) == "" {
			continue
		}
		if domValues[en.CoverNum] || en.CoverNum/total >= 0.2 {
			d.DominantIDs = append(d.DominantIDs, en.ID)
		}
	}
	return d
}

// Vegetation computes Page 2: status lookup, dominance, Dominance Test,
// Prevalence Index, FAC-neutral (Page 1 D5) and the B8 hint.
func (e *Engine) Vegetation(s *model.Sheet) VegetationResult {
	region := e.Region(s.Site.State, s.Site.Subregion)
	v := s.Vegetation
	r := VegetationResult{
		Region:           region,
		ResolvedEntries:  map[string][]ResolvedEntry{},
		StratumTotals:    map[string]float64{},
		StratumDominance: map[string]StratumDominance{},
		CoverByStatus:    map[string]float64{"OBL": 0, "FACW": 0, "FAC": 0, "FACU": 0, "UPL": 0, "NI": 0},
	}

	vegetated := 0
	for _, st := range model.Strata {
		list := make([]ResolvedEntry, 0, len(v.Entries[st]))
		total := 0.0
		for _, en := range v.Entries[st] {
			cover, _ := en.Cover.Float()
			if cover < 0 {
				cover = 0
			}
			look, found := "", false
			if region != "" {
				look, found = e.LookupStatus(en.Species, region)
			} else {
				_, found = e.LookupStatus(en.Species, "NCNE")
			}
			look = normStatus(look)
			lookup := look
			if lookup == "" {
				lookup = "NI"
			}
			eff := normStatus(en.StatusOverride)
			if eff == "" {
				eff = lookup
			}
			list = append(list, ResolvedEntry{VegetationEntry: en, LookupStatus: lookup, EffectiveStatus: eff, CoverNum: cover, InPlantList: found})
			if strings.TrimSpace(en.Species) != "" {
				total += cover
			}
		}
		r.ResolvedEntries[st] = list
		r.StratumTotals[st] = total
		if total > 0 {
			vegetated++
		}
	}

	hydroDomAll, uplDomAll := 0, 0 // FAC-neutral, dominants
	hydroAll, uplAll := 0, 0       // FAC-neutral tie-break, all species
	allOblFacw := true
	for _, st := range model.Strata {
		dom := Dominance(r.ResolvedEntries[st], vegetated == 1 && r.StratumTotals[st] > 0)
		r.StratumDominance[st] = dom
		isDom := map[string]bool{}
		for _, id := range dom.DominantIDs {
			isDom[id] = true
		}
		for i := range r.ResolvedEntries[st] {
			en := &r.ResolvedEntries[st][i]
			if strings.TrimSpace(en.Species) == "" {
				continue
			}
			status := en.EffectiveStatus
			switch status {
			case "OBL", "FACW":
				hydroAll++
			case "FACU", "UPL":
				uplAll++
			}
			if en.CoverNum > 0 {
				if _, rated := statusWeight[status]; rated {
					r.CoverByStatus[status] += en.CoverNum
				} else {
					r.CoverByStatus["NI"] += en.CoverNum
				}
			}
			if !isDom[en.ID] {
				continue
			}
			en.Dominant = true
			r.TotalDominants++
			switch status {
			case "OBL", "FACW":
				r.HydroDominants++
				hydroDomAll++
			case "FAC":
				r.HydroDominants++
				allOblFacw = false
			case "FACU", "UPL":
				uplDomAll++
				allOblFacw = false
			default:
				allOblFacw = false
			}
		}
	}

	// Dominance Test (indicator 2): A/B rounded to 3 decimals, met if > 0.5.
	if r.TotalDominants > 0 {
		r.DominanceRatio = round(float64(r.HydroDominants)/float64(r.TotalDominants), 3)
		r.DominancePct = round(r.DominanceRatio*100, 1)
	}
	r.DominanceTestPassed = !v.SkipDominanceTest && r.TotalDominants > 0 && r.DominanceRatio > 0.5

	// Prevalence Index (indicator 3).
	for _, st := range []string{"OBL", "FACW", "FAC", "FACU", "UPL"} {
		r.RatedCover += r.CoverByStatus[st]
		r.WeightedSum += r.CoverByStatus[st] * statusWeight[st]
	}
	r.TotalAllCover = r.RatedCover + r.CoverByStatus["NI"]
	if r.TotalAllCover > 0 {
		r.RatedRatio = r.RatedCover / r.TotalAllCover
	}
	if !v.SkipPrevalenceIndex && r.RatedCover > 0 && r.RatedRatio >= 0.8 {
		pi := round(r.WeightedSum/r.RatedCover, 2)
		r.PrevalenceIndex = &pi
	}

	r.AllDominantsOblOrFacw = r.TotalDominants > 0 && allOblFacw
	r.RapidTestWarning = v.RapidTest && !r.AllDominantsOblOrFacw

	// FAC-neutral (Page 1 AU28): OBL/FACW dominants vs FACU/UPL dominants;
	// on a tie, the same comparison over all species.
	if hydroDomAll > uplDomAll {
		r.FacNeutralMet = true
	} else if hydroDomAll == uplDomAll {
		r.FacNeutralMet = hydroAll > uplAll
	}

	// B8 hint (Page 1 AT29): herb cover blank or < 5% while another stratum has cover.
	r.SparselyVegetatedHerb = r.StratumTotals["herb"] < 5 &&
		(r.StratumTotals["tree"] > 0 || r.StratumTotals["sapling"] > 0 || r.StratumTotals["vine"] > 0)
	return r
}
