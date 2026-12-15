package engine

import "wetland/internal/model"

// CatalogColor is a Master Soil List color with an approximate swatch color.
type CatalogColor struct {
	model.MunsellColor
	Hex string `json:"hex"`
}

// Catalog is everything the UI needs to build its pick lists.
type Catalog struct {
	States          []string                `json:"states"`
	Subregions      []string                `json:"subregions"`
	Colors          []CatalogColor          `json:"colors"`
	Textures        []string                `json:"textures"`
	RedoxTypes      []string                `json:"redoxTypes"`
	RedoxLocations  []string                `json:"redoxLocations"`
	SoilIndicators  []SoilIndicatorDef      `json:"soilIndicators"`
	HydroIndicators []HydrologyIndicatorDef `json:"hydroIndicators"`
	Counts          map[string]int          `json:"counts"`
}

// Catalog returns the reference lists for the UI.
func (e *Engine) Catalog() Catalog {
	colors := make([]CatalogColor, len(e.colorSeq))
	for i, c := range e.colorSeq {
		colors[i] = CatalogColor{MunsellColor: c, Hex: ApproxHex(c.Code)}
	}
	return Catalog{
		States:          e.sub.States,
		Subregions:      e.sub.Subregions,
		Colors:          colors,
		Textures:        e.munsell.Textures,
		RedoxTypes:      e.munsell.RedoxTypes,
		RedoxLocations:  e.munsell.RedoxLocations,
		SoilIndicators:  SoilIndicatorCatalog,
		HydroIndicators: HydrologyCatalog,
		Counts:          e.Counts(),
	}
}
