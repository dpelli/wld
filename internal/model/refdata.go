package model

// Plant is one record of public/data/plants.json ('Plant List'!A3:C29710).
type Plant struct {
	Name   string `json:"name"`
	NCNE   string `json:"ncne,omitempty"`
	NCGL   string `json:"ncgl,omitempty"`
	Common string `json:"common,omitempty"`
	Sel    int    `json:"sel,omitempty"` // 1 = in the workbook's species dropdown (Selectable_Plants)
}

// Status returns the plant's indicator status for a region ("NCNE" or "NCGL").
func (p Plant) Status(region string) string {
	if region == "NCGL" {
		return p.NCGL
	}
	return p.NCNE
}

// MunsellColor is one Master Soil List entry ('Page 3 (Soil)'!BO59:BR494).
type MunsellColor struct {
	Code     string  `json:"code"`
	Hue      string  `json:"hue"`
	Value    float64 `json:"value"`
	Chroma   float64 `json:"chroma"`
	Depleted bool    `json:"depleted"`
	Redox    bool    `json:"redox"`
	Gleyed   bool    `json:"gleyed"`
}

// HueEntry is one row of the hue differential table (CC59:CD78). Index is nil for N.
type HueEntry struct {
	Hue   string `json:"hue"`
	Index *int   `json:"index"`
}

// MunsellData is public/data/munsell.json.
type MunsellData struct {
	Colors              []MunsellColor    `json:"colors"`
	HueOrder            []HueEntry        `json:"hueOrder"`
	Contrast            map[string]string `json:"contrast"` // "dh-dv.0-dc" -> Faint|Distinct|Prominent
	Textures            []string          `json:"textures"`
	RedoxTypes          []string          `json:"redoxTypes"`
	RedoxLocations      []string          `json:"redoxLocations"`
	ReducedMatrixRemark string            `json:"reducedMatrixRemark"`
}

// EligibilityRule is one form checkbox's rule, derived from the workbook's
// 'Page 3 (Soil)'!BO/BP/BQ 20-33 formulas.
type EligibilityRule struct {
	Code   string `json:"code"`
	Group  string `json:"group"` // standard | problematic
	Cell   string `json:"cell"`
	Label  string `json:"label"`
	Source string `json:"source"` // helper cell holding the indicator result, e.g. DJ18
	When   string `json:"when"`   // X | ? | any
	List   string `json:"list"`   // e.g. CO94:CO117 ("" = no subregion restriction)
	Mode   string `json:"mode"`   // in | notIn
	Gate   string `json:"gate"`   // BS24 or ""
	Result string `json:"result"` // X | ? | source
}

// SubregionData is public/data/subregions.json.
type SubregionData struct {
	States               []string            `json:"states"`
	Subregions           []string            `json:"subregions"`
	RegionByState        map[string][]string `json:"regionByState"`
	OhioRegion           map[string][]string `json:"ohioRegion"`
	Lists                map[string][]string `json:"lists"`
	IndicatorEligibility []EligibilityRule   `json:"indicatorEligibility"`
}
