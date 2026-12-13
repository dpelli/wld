package engine

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"wetland/internal/model"
)

var (
	testEngine     *Engine
	testEngineOnce sync.Once
	testEngineErr  error
)

// loadEngine loads the real extracted reference data from public/data.
func loadEngine(t *testing.T) *Engine {
	t.Helper()
	testEngineOnce.Do(func() {
		dir := filepath.Join("..", "..", "public", "data")
		read := func(name string) []byte {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil && testEngineErr == nil {
				testEngineErr = err
			}
			return b
		}
		p, m, s := read("plants.json"), read("munsell.json"), read("subregions.json")
		if testEngineErr != nil {
			return
		}
		testEngine, testEngineErr = LoadJSON(p, m, s)
	})
	if testEngineErr != nil {
		t.Fatalf("loading reference data (run scripts/extract_reference_data.py first): %v", testEngineErr)
	}
	return testEngine
}

func TestReferenceDataRoundTrip(t *testing.T) {
	e := loadEngine(t)
	c := e.Counts()
	if c["plants"] < 20000 || c["colors"] != 436 || c["contrast"] != 384 || c["subregions"] != 32 || c["rules"] < 30 {
		t.Fatalf("unexpected reference counts: %v", c)
	}
	if st, ok := e.LookupStatus("acer RUBRUM", "NCNE"); !ok || st != "FAC" {
		t.Errorf("Acer rubrum NCNE = %q, %v; want FAC", st, ok)
	}
}

// ---------------------------------------------------------------------------
// Sheet builders.

func str(s string) *string { return &s }

func blankSheet() *model.Sheet {
	return &model.Sheet{
		Site: model.Site{State: "MA", Subregion: "LRR R, MLRA 144A"},
		Hydrology: model.Hydrology{
			SurfaceWaterPresent: "No", WaterTablePresent: "No", SaturationPresent: "No",
			IndicatorOverrides: map[string]bool{},
		},
		Vegetation: model.Vegetation{Entries: map[string][]model.VegetationEntry{}},
		Soil:       model.Soil{IndicatorOverrides: map[string]bool{}},
	}
}

type L struct {
	from, to string
	color    string
	pct      string
	texture  string
	redox    []model.RedoxFeature
}

func rf(color, pct, typ string) model.RedoxFeature {
	return model.RedoxFeature{ID: color + typ, Color: color, Pct: model.Num(pct), Type: typ, Location: "M"}
}

func withSoil(s *model.Sheet, layers ...L) *model.Sheet {
	s.Soil.Layers = nil
	for i, l := range layers {
		pct := l.pct
		if pct == "" {
			pct = "100"
		}
		s.Soil.Layers = append(s.Soil.Layers, model.SoilLayer{
			ID: "l" + string(rune('1'+i)), DepthStart: model.Num(l.from), DepthEnd: model.Num(l.to),
			MatrixColor: l.color, MatrixPct: model.Num(pct), Texture: l.texture, RedoxFeatures: l.redox,
		})
	}
	return s
}

func blocks(t *testing.T, s *model.Sheet) map[string]string {
	t.Helper()
	e := loadEngine(t)
	p := e.buildProfile(&s.Soil)
	return p.runSoilBlocks(s.Site.Subregion, false, false).cells
}

// sampleSheet mirrors the UI's "Load sample" forested wetland.
func sampleSheet() *model.Sheet {
	s := blankSheet()
	s.Hydrology.WaterTablePresent, s.Hydrology.WaterTableDepth = "Yes", "8"
	s.Hydrology.SaturationPresent, s.Hydrology.SaturationDepth = "Yes", "4"
	s.Hydrology.IndicatorOverrides = map[string]bool{"B9": true, "C3": true, "D2": true}
	v := func(id, sp, cover string) model.VegetationEntry {
		return model.VegetationEntry{ID: id, Species: sp, Cover: model.Num(cover)}
	}
	s.Vegetation.Entries = map[string][]model.VegetationEntry{
		"tree":    {v("t1", "Acer rubrum", "55"), v("t2", "Ulmus americana", "15")},
		"sapling": {v("s1", "Ilex verticillata", "25"), v("s2", "Clethra alnifolia", "15")},
		"herb":    {v("h1", "Symplocarpus foetidus", "45"), v("h2", "Onoclea sensibilis", "30"), v("h3", "Osmundastrum cinnamomeum", "15")},
		"vine":    {v("v1", "Toxicodendron radicans", "10")},
	}
	return withSoil(s,
		L{from: "0", to: "7", color: "10YR 2/1", texture: TexMuckyLoamClay},
		L{from: "7", to: "18", color: "10YR 4/1", pct: "85", texture: TexSandy, redox: []model.RedoxFeature{rf("7.5YR 4/6", "15", "C")}},
	)
}
