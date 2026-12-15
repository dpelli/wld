package engine

import (
	"encoding/json"
	"os"
	"testing"

	"wetland/internal/model"
)

// TestWorkbookXcheckDump is the engine half of scripts/workbook_xcheck/run.sh:
// it evaluates the soil profiles in XCHECK_CASES and writes the workbook block
// cells (row 18) the engine computes to XCHECK_OUT. Skipped in normal runs.
func TestWorkbookXcheckDump(t *testing.T) {
	in, out := os.Getenv("XCHECK_CASES"), os.Getenv("XCHECK_OUT")
	if in == "" {
		t.Skip("XCHECK_CASES not set")
	}
	e := loadEngine(t)
	b, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		ID               string            `json:"id"`
		Subregion        string            `json:"subregion"`
		RestrictiveType  string            `json:"restrictiveType"`
		RestrictiveDepth string            `json:"restrictiveDepth"`
		Marl             bool              `json:"marl"`
		C1               bool              `json:"c1"`
		Layers           []model.SoilLayer `json:"layers"`
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	res := map[string]map[string]string{}
	for _, c := range cases {
		s := &model.Sheet{}
		s.Site.Subregion = c.Subregion
		s.Soil.Layers = c.Layers
		s.Soil.RestrictiveType = c.RestrictiveType
		s.Soil.RestrictiveDepth = model.Num(c.RestrictiveDepth)
		s.Soil.IndicatorOverrides = map[string]bool{}
		s.Hydrology.IndicatorOverrides = map[string]bool{}
		r := e.evaluateSoil(s, c.C1, c.Marl, false)
		res[c.ID] = r.Blocks
	}
	j, _ := json.MarshalIndent(res, "", " ")
	if err := os.WriteFile(out, j, 0o644); err != nil {
		t.Fatal(err)
	}
}
