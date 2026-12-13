package engine

import (
	"sort"
	"testing"

	"wetland/internal/model"
)

func entries(covers ...float64) []ResolvedEntry {
	out := make([]ResolvedEntry, len(covers))
	for i, c := range covers {
		out[i] = ResolvedEntry{VegetationEntry: model.VegetationEntry{ID: string(rune('a' + i)), Species: "sp"}, CoverNum: c}
	}
	return out
}

func domIDs(d StratumDominance) string {
	ids := append([]string(nil), d.DominantIDs...)
	sort.Strings(ids)
	out := ""
	for _, id := range ids {
		out += id
	}
	return out
}

func TestDominance5020(t *testing.T) {
	cases := []struct {
		name   string
		covers []float64
		sole   bool
		want   string
		skip   bool
	}{
		{"largest exceeds 50%, second ≥ 20%", []float64{55, 15}, false, "ab", false},
		{"cumulative to 50% plus 20% rule", []float64{40, 30, 20, 10}, false, "abc", false},
		{"ties at the threshold are all dominant", []float64{30, 30, 30, 10}, false, "abc", false},
		{"single species", []float64{8}, false, "a", false},
		{"below 20% and after 50%", []float64{60, 25, 10, 5}, false, "ab", false},
		{"stratum under 5% skipped", []float64{3, 1}, false, "", true},
		{"stratum under 5% kept when sole vegetated stratum", []float64{3, 1}, true, "ab", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := Dominance(entries(c.covers...), c.sole)
			if got := domIDs(d); got != c.want || d.Skipped != c.skip {
				t.Errorf("dominants=%q skipped=%v; want %q skipped=%v", got, d.Skipped, c.want, c.skip)
			}
		})
	}
}

func vegSheet(strata map[string][][2]string, overrides map[string]string) *model.Sheet {
	s := blankSheet()
	for st, rows := range strata {
		for i, r := range rows {
			s.Vegetation.Entries[st] = append(s.Vegetation.Entries[st], model.VegetationEntry{
				ID: st + string(rune('0'+i)), Species: r[0], Cover: model.Num(r[1]), StatusOverride: overrides[r[0]],
			})
		}
	}
	return s
}

func TestDominanceTestAndPrevalenceIndex(t *testing.T) {
	e := loadEngine(t)
	s := vegSheet(map[string][][2]string{
		"herb": {{"Typha latifolia", "50"}, {"Carex stricta", "30"}, {"Solidago canadensis", "20"}},
	}, nil)
	v := e.Vegetation(s)
	// dominants: 50 (cum 0.5 not > 0.5), 30 -> cum 0.8 ; 20 is ≥ 20% -> 3 dominants
	if v.TotalDominants != 3 {
		t.Fatalf("dominants = %d, want 3 (%+v)", v.TotalDominants, v.StratumDominance)
	}
	if v.HydroDominants != 2 || v.DominanceRatio != 0.667 || !v.DominanceTestPassed {
		t.Errorf("DT = %d/%d ratio %.3f passed %v; want 2/3 0.667 true", v.HydroDominants, v.TotalDominants, v.DominanceRatio, v.DominanceTestPassed)
	}
	// PI = (50*1 + 30*1 + 20*4) / 100 = 1.6 (Solidago canadensis is FACU in NCNE)
	if v.PrevalenceIndex == nil || *v.PrevalenceIndex != 1.6 {
		t.Errorf("PI = %v, want 1.6", v.PrevalenceIndex)
	}

	s.Vegetation.SkipDominanceTest, s.Vegetation.SkipPrevalenceIndex = true, true
	v = e.Vegetation(s)
	if v.DominanceTestPassed || v.PrevalenceIndex != nil {
		t.Errorf("'do not calculate' boxes ignored: DT=%v PI=%v", v.DominanceTestPassed, v.PrevalenceIndex)
	}
}

func TestPrevalenceIndexNeeds80PercentRated(t *testing.T) {
	e := loadEngine(t)
	s := vegSheet(map[string][][2]string{
		"herb": {{"Typha latifolia", "70"}, {"Unknown plant xyz", "30"}},
	}, nil)
	if v := e.Vegetation(s); v.PrevalenceIndex != nil {
		t.Errorf("PI = %v with 70%% rated cover; want not calculated", *v.PrevalenceIndex)
	}
	s = vegSheet(map[string][][2]string{
		"herb": {{"Typha latifolia", "80"}, {"Unknown plant xyz", "20"}},
	}, nil)
	if v := e.Vegetation(s); v.PrevalenceIndex == nil || *v.PrevalenceIndex != 1 {
		t.Errorf("PI = %v with 80%% rated cover; want 1.00", v.PrevalenceIndex)
	}
}

func TestStatusOverrideAndRapidTest(t *testing.T) {
	e := loadEngine(t)
	s := vegSheet(map[string][][2]string{"herb": {{"Acer rubrum", "60"}}}, map[string]string{"Acer rubrum": "OBL"})
	s.Vegetation.RapidTest = true
	v := e.Vegetation(s)
	if v.ResolvedEntries["herb"][0].LookupStatus != "FAC" || v.ResolvedEntries["herb"][0].EffectiveStatus != "OBL" {
		t.Errorf("lookup/effective = %s/%s; want FAC/OBL", v.ResolvedEntries["herb"][0].LookupStatus, v.ResolvedEntries["herb"][0].EffectiveStatus)
	}
	if v.RapidTestWarning {
		t.Error("rapid test warning with an OBL dominant")
	}
	s = vegSheet(map[string][][2]string{"herb": {{"Acer rubrum", "60"}}}, nil)
	s.Vegetation.RapidTest = true
	if v := e.Vegetation(s); !v.RapidTestWarning {
		t.Error("no rapid test warning with a FAC dominant")
	}
}

func TestFacNeutralTieBreak(t *testing.T) {
	e := loadEngine(t)
	// Dominants: Typha (OBL) and Quercus alba (FACU) -> tie 1:1.
	// All species: + Carex stricta (OBL, not dominant) -> 2 OBL/FACW vs 1 FACU/UPL -> met.
	s := vegSheet(map[string][][2]string{
		"herb": {{"Typha latifolia", "45"}, {"Quercus alba", "45"}, {"Carex stricta", "5"}},
	}, nil)
	if v := e.Vegetation(s); !v.FacNeutralMet {
		t.Errorf("FAC-neutral tie-break not applied: %+v", v.StratumDominance["herb"])
	}
	s = vegSheet(map[string][][2]string{
		"herb": {{"Typha latifolia", "45"}, {"Quercus alba", "45"}, {"Acer saccharum", "5"}},
	}, nil)
	if v := e.Vegetation(s); v.FacNeutralMet {
		t.Error("FAC-neutral met on a tie with more upland species overall")
	}
}

func TestRegionSelection(t *testing.T) {
	e := loadEngine(t)
	cases := []struct{ state, sub, want string }{
		{"MA", "", "NCNE"}, {"NY", "LRR L", "NCNE"}, {"MI", "LRR K", "NCGL"}, {"WI", "", "NCGL"},
		{"OH", "LRR R", "NCNE"}, {"OH", "LRR R, MLRA 139", "NCNE"},
		{"OH", "LRR L", "NCGL"}, {"OH", "LRR L, MLRA 99", "NCGL"}, {"OH", "LRR K", ""},
	}
	for _, c := range cases {
		if got := e.Region(c.state, c.sub); got != c.want {
			t.Errorf("Region(%s, %s) = %q, want %q", c.state, c.sub, got, c.want)
		}
	}
}

func TestSearchPlants(t *testing.T) {
	e := loadEngine(t)
	hits := e.SearchPlants("acer rub", "NCNE", 10)
	if len(hits) == 0 || hits[0].Name != "Acer rubrum" || hits[0].Status != "FAC" {
		t.Fatalf("search 'acer rub' = %+v", hits)
	}
	hits = e.SearchPlants("red maple", "NCNE", 10)
	found := false
	for _, h := range hits {
		if h.Name == "Acer rubrum" {
			found = true
		}
	}
	if !found {
		t.Errorf("common-name search 'red maple' missed Acer rubrum: %+v", hits)
	}
	if hits := e.SearchPlants("", "NCNE", 25); len(hits) != 25 || !hits[0].Sel {
		t.Errorf("empty query should list 25 dropdown species, got %d", len(hits))
	}
}
