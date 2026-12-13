// Package engine implements every calculation, lookup and validation rule of the
// USACE NCNE Automated Wetland Determination Data Sheet (ADS v1.35, ENG FORM 6116-8).
//
// reference/3031_ADS_workbook_spec.md is the source of truth; cell references in
// comments point back to the original workbook (reference/3031.xlsm).
package engine

import (
	"encoding/json"
	"fmt"
	"strings"

	"wetland/internal/model"
)

// Engine holds the reference data and lookup indexes. It is immutable after New
// and safe for concurrent use.
type Engine struct {
	plants      []model.Plant
	plantByName map[string]int // lower-case name -> index (first occurrence, like VLOOKUP)
	plantIndex  []plantKey

	colors   map[string]model.MunsellColor // upper-case code -> color
	colorSeq []model.MunsellColor
	hueIndex map[string]int // CC59:CD78
	contrast map[string]string
	munsell  model.MunsellData

	sub   model.SubregionData
	lists map[string]map[string]bool
	rules []model.EligibilityRule
}

// New builds an engine from decoded reference data.
func New(plants []model.Plant, munsell model.MunsellData, sub model.SubregionData) *Engine {
	e := &Engine{
		plants:      plants,
		plantByName: make(map[string]int, len(plants)),
		colors:      make(map[string]model.MunsellColor, len(munsell.Colors)),
		colorSeq:    munsell.Colors,
		hueIndex:    map[string]int{},
		contrast:    munsell.Contrast,
		munsell:     munsell,
		sub:         sub,
		lists:       map[string]map[string]bool{},
		rules:       sub.IndicatorEligibility,
	}
	for i, p := range plants {
		k := strings.ToLower(strings.TrimSpace(p.Name))
		if _, dup := e.plantByName[k]; !dup {
			e.plantByName[k] = i
		}
	}
	e.buildPlantIndex()
	for _, c := range munsell.Colors {
		e.colors[normColor(c.Code)] = c
	}
	for _, h := range munsell.HueOrder {
		if h.Index != nil {
			e.hueIndex[strings.ToUpper(h.Hue)] = *h.Index
		}
	}
	for name, values := range sub.Lists {
		set := make(map[string]bool, len(values))
		for _, v := range values {
			set[strings.TrimSpace(v)] = true
		}
		e.lists[name] = set
	}
	return e
}

// LoadJSON decodes the three reference files and builds an engine.
func LoadJSON(plantsJSON, munsellJSON, subregionsJSON []byte) (*Engine, error) {
	var plants []model.Plant
	var munsell model.MunsellData
	var sub model.SubregionData
	if err := json.Unmarshal(plantsJSON, &plants); err != nil {
		return nil, fmt.Errorf("plants.json: %w", err)
	}
	if err := json.Unmarshal(munsellJSON, &munsell); err != nil {
		return nil, fmt.Errorf("munsell.json: %w", err)
	}
	if err := json.Unmarshal(subregionsJSON, &sub); err != nil {
		return nil, fmt.Errorf("subregions.json: %w", err)
	}
	if len(plants) == 0 || len(munsell.Colors) == 0 || len(sub.Subregions) == 0 {
		return nil, fmt.Errorf("reference data is empty (plants=%d, colors=%d, subregions=%d)",
			len(plants), len(munsell.Colors), len(sub.Subregions))
	}
	return New(plants, munsell, sub), nil
}

// Counts summarises the loaded reference data.
func (e *Engine) Counts() map[string]int {
	return map[string]int{
		"plants":     len(e.plants),
		"colors":     len(e.colorSeq),
		"contrast":   len(e.contrast),
		"subregions": len(e.sub.Subregions),
		"rules":      len(e.rules),
	}
}

// inList reports whether subregion is in a named eligibility list (e.g. "CO58:CO80").
func (e *Engine) inList(list, subregion string) bool {
	return e.lists[list][strings.TrimSpace(subregion)]
}

// Region returns NCNE or NCGL from the state (and, for Ohio, the subregion).
// Page 2 CI4: Ohio LRR R / LRR R, MLRA 139 -> NCNE; LRR L / LRR L, MLRA 99 -> NCGL.
func (e *Engine) Region(state, subregion string) string {
	state = strings.ToUpper(strings.TrimSpace(state))
	subregion = strings.TrimSpace(subregion)
	contains := func(list []string, v string) bool {
		for _, x := range list {
			if x == v {
				return true
			}
		}
		return false
	}
	byState := e.sub.RegionByState
	if len(byState) == 0 {
		byState = defaultRegionByState
	}
	if contains(byState["NCNE"], state) {
		return "NCNE"
	}
	if contains(byState["NCGL"], state) {
		return "NCGL"
	}
	if state == "OH" {
		ohio := e.sub.OhioRegion
		if len(ohio) == 0 {
			ohio = defaultOhioRegion
		}
		if contains(ohio["NCNE"], subregion) {
			return "NCNE"
		}
		if contains(ohio["NCGL"], subregion) {
			return "NCGL"
		}
		return "" // workbook leaves status blank until a valid Ohio subregion is chosen
	}
	return ""
}

var defaultRegionByState = map[string][]string{
	"NCNE": {"CT", "MA", "ME", "NH", "NJ", "NY", "PA", "RI", "VT"},
	"NCGL": {"IL", "IN", "MI", "MN", "WI"},
}

var defaultOhioRegion = map[string][]string{
	"NCNE": {"LRR R", "LRR R, MLRA 139"},
	"NCGL": {"LRR L", "LRR L, MLRA 99"},
}

// LookupStatus is VLOOKUP(species, Plant_List, 2|3, FALSE): exact, case-insensitive.
func (e *Engine) LookupStatus(species, region string) (string, bool) {
	i, ok := e.plantByName[strings.ToLower(strings.TrimSpace(species))]
	if !ok {
		return "", false
	}
	return e.plants[i].Status(region), true
}
