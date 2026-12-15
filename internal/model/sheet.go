// Package model holds the strongly typed data sheet (ENG FORM 6116-8, NCNE v2.0)
// exactly as the React UI stores it, plus the engine's output types.
//
// JSON tags mirror the UI state so `JSON.stringify(data)` decodes directly.
package model

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Num is a numeric form field. The UI stores numbers as strings ("6", "12.5"),
// but numbers and null are accepted too. Blank means "not entered".
type Num string

// UnmarshalJSON accepts a string, a number or null.
func (n *Num) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	switch {
	case s == "null":
		*n = ""
	case strings.HasPrefix(s, `"`):
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		*n = Num(str)
	default:
		*n = Num(s)
	}
	return nil
}

// Float returns the parsed value and whether the field holds a valid number.
func (n Num) Float() (float64, bool) {
	s := strings.TrimSpace(string(n))
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// Blank reports whether nothing was entered.
func (n Num) Blank() bool { return strings.TrimSpace(string(n)) == "" }

// Sheet is the whole data sheet (all pages).
type Sheet struct {
	Site       Site       `json:"site"`
	Overrides  Overrides  `json:"overrides"`
	Hydrology  Hydrology  `json:"hydrology"`
	Vegetation Vegetation `json:"vegetation"`
	Soil       Soil       `json:"soil"`
}

// Site is the Page 1 header and site conditions.
type Site struct {
	ProjectName          string `json:"projectName"`
	CityCounty           string `json:"cityCounty"`
	SamplingDate         string `json:"samplingDate"`
	ApplicantOwner       string `json:"applicantOwner"`
	State                string `json:"state"`
	SamplingPoint        string `json:"samplingPoint"`
	Investigators        string `json:"investigators"`
	SectionTownshipRange string `json:"sectionTownshipRange"`
	Landform             string `json:"landform"`
	LocalRelief          string `json:"localRelief"`
	SlopePct             Num    `json:"slopePct"`
	Subregion            string `json:"subregion"`
	Latitude             Num    `json:"latitude"`
	Longitude            Num    `json:"longitude"`
	Datum                string `json:"datum"`
	SoilMapUnit          string `json:"soilMapUnit"`
	NWIClassification    string `json:"nwiClassification"`
	ClimaticTypical      string `json:"climaticTypical"`
	DisturbedVeg         bool   `json:"disturbedVeg"`
	DisturbedSoil        bool   `json:"disturbedSoil"`
	DisturbedHydro       bool   `json:"disturbedHydro"`
	ProblematicVeg       bool   `json:"problematicVeg"`
	ProblematicSoil      bool   `json:"problematicSoil"`
	ProblematicHydro     bool   `json:"problematicHydro"`
	NormalCircumstances  string `json:"normalCircumstances"`
	WetlandSiteID        string `json:"wetlandSiteId"`
	SummaryRemarks       string `json:"summaryRemarks"`
}

// VegAtypical reports whether vegetation is significantly disturbed or naturally problematic.
func (s Site) VegAtypical() bool { return s.DisturbedVeg || s.ProblematicVeg }

// SoilAtypical reports whether soil is significantly disturbed or naturally problematic.
func (s Site) SoilAtypical() bool { return s.DisturbedSoil || s.ProblematicSoil }

// HydroAtypical reports whether hydrology is significantly disturbed or naturally problematic.
func (s Site) HydroAtypical() bool { return s.DisturbedHydro || s.ProblematicHydro }

// Overrides are the user's Yes/No overrides of the Summary of Findings (nil = computed).
type Overrides struct {
	Veg     *string `json:"veg"`
	Soil    *string `json:"soil"`
	Hydro   *string `json:"hydro"`
	Wetland *string `json:"wetland"`
}

// Hydrology is Page 1: field observations and indicator overrides.
type Hydrology struct {
	SurfaceWaterPresent string          `json:"surfaceWaterPresent"`
	SurfaceWaterDepth   Num             `json:"surfaceWaterDepth"`
	WaterTablePresent   string          `json:"waterTablePresent"`
	WaterTableDepth     Num             `json:"waterTableDepth"`
	SaturationPresent   string          `json:"saturationPresent"`
	SaturationDepth     Num             `json:"saturationDepth"`
	IndicatorOverrides  map[string]bool `json:"indicatorOverrides"`
	RecordedData        string          `json:"recordedData"`
	Remarks             string          `json:"remarks"`
}

// HydrologyObservation is one Field Observations row (Page 1 rows 38-40).
type HydrologyObservation struct {
	Present  bool
	Depth    float64
	HasDepth bool
}

// Observations returns surface water, water table and saturation observations.
func (h Hydrology) Observations() (surface, table, saturation HydrologyObservation) {
	mk := func(present string, depth Num) HydrologyObservation {
		d, ok := depth.Float()
		return HydrologyObservation{Present: present == "Yes", Depth: d, HasDepth: ok && d >= 0}
	}
	return mk(h.SurfaceWaterPresent, h.SurfaceWaterDepth),
		mk(h.WaterTablePresent, h.WaterTableDepth),
		mk(h.SaturationPresent, h.SaturationDepth)
}

// Vegetation is Page 2.
type Vegetation struct {
	PlotSizes                map[string]string            `json:"plotSizes"`
	Entries                  map[string][]VegetationEntry `json:"entries"`
	SkipDominanceTest        bool                         `json:"skipDominanceTest"`
	SkipPrevalenceIndex      bool                         `json:"skipPrevalenceIndex"`
	RapidTest                bool                         `json:"rapidTest"`
	MorphologicalAdaptations bool                         `json:"morphologicalAdaptations"`
	ProblematicVegetation    bool                         `json:"problematicVegetation"`
	Remarks                  string                       `json:"remarks"`
}

// Strata in form order.
var Strata = []string{"tree", "sapling", "herb", "vine"}

// VegetationEntry is one species row.
type VegetationEntry struct {
	ID             string `json:"id"`
	Species        string `json:"species"`
	Cover          Num    `json:"cover"`
	StatusOverride string `json:"statusOverride"`
}

// Soil is Page 3.
type Soil struct {
	Layers             []SoilLayer     `json:"layers"`
	RestrictiveType    string          `json:"restrictiveType"`
	RestrictiveDepth   Num             `json:"restrictiveDepth"`
	IndicatorOverrides map[string]bool `json:"indicatorOverrides"`
	Remarks            string          `json:"remarks"`
}

// SoilLayer is one horizon. On the paper form it takes one row plus one row for
// each additional redox feature.
type SoilLayer struct {
	ID            string         `json:"id"`
	DepthStart    Num            `json:"depthStart"`
	DepthEnd      Num            `json:"depthEnd"`
	MatrixColor   string         `json:"matrixColor"`
	MatrixPct     Num            `json:"matrixPct"`
	Texture       string         `json:"texture"`
	RedoxFeatures []RedoxFeature `json:"redoxFeatures"`
	Remarks       string         `json:"remarks"`
}

// RedoxFeature is a redoximorphic feature within a layer.
type RedoxFeature struct {
	ID       string `json:"id"`
	Color    string `json:"color"`
	Pct      Num    `json:"pct"`
	Type     string `json:"type"`     // C, D, RM, MS
	Location string `json:"location"` // PL, M, PL/M
}

// Tri is a checkbox value: "X" (met), "?" (possibly met; confirm) or "" (not met).
type Tri = string

// Checkbox values.
const (
	Met      Tri = "X"
	Possible Tri = "?"
	NotMet   Tri = ""
)

// Indicator is one checkbox with its computed suggestion and the user's override.
type Indicator struct {
	Code         string `json:"code"`
	Key          string `json:"key"`
	Group        string `json:"group"`
	Label        string `json:"label,omitempty"`
	Computed     Tri    `json:"computed"`
	UserOverride *bool  `json:"userOverride,omitempty"`
	Resolved     Tri    `json:"resolved"`
	Reason       string `json:"reason,omitempty"`
}

// Determination is the Summary of Findings.
type Determination struct {
	VegStatus          string            `json:"vegStatus"`
	SoilStatus         string            `json:"soilStatus"`
	HydroStatus        string            `json:"hydroStatus"`
	WetlandStatus      string            `json:"wetlandStatus"`
	BP29Met            bool              `json:"bp29Met"`
	BS24Met            bool              `json:"bs24Met"`
	PIIndicatorChecked bool              `json:"piIndicatorChecked"`
	Reasons            map[string]string `json:"reasons"`
}

// Status values used in the Summary of Findings.
const (
	Yes          = "Yes"
	No           = "No"
	Undetermined = "Undetermined"
)
