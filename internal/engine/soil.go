package engine

import (
	"fmt"
	"strconv"
	"strings"

	"wetland/internal/model"
)

// Textures (Page 3 BX58:BX64).
const (
	TexLoamyClayey   = "Loamy/Clayey"    // BX58
	TexSandy         = "Sandy"           // BX59
	TexMuckyLoamClay = "Mucky Loam/Clay" // BX60
	TexMuckySand     = "Mucky Sand"      // BX61
	TexMuck          = "Muck"            // BX62
	TexMuckyPeat     = "Mucky Peat"      // BX63
	TexPeat          = "Peat"            // BX64
)

var canonicalTexture = map[string]string{}

func init() {
	for _, t := range []string{TexLoamyClayey, TexSandy, TexMuckyLoamClay, TexMuckySand, TexMuck, TexMuckyPeat, TexPeat} {
		canonicalTexture[strings.ToLower(t)] = t
	}
}

func normTexture(t string) string {
	t = strings.TrimSpace(t)
	if c, ok := canonicalTexture[strings.ToLower(t)]; ok {
		return c
	}
	return t
}

func isMineral(t string) bool { // BX58:BX61
	return t == TexLoamyClayey || t == TexSandy || t == TexMuckyLoamClay || t == TexMuckySand
}
func isOrganic(t string) bool { return t == TexMuck || t == TexMuckyPeat || t == TexPeat } // BX62:BX64
func isSandy(t string) bool   { return t == TexSandy || t == TexMuckySand }                // BX59, BX61
func isLoamy(t string) bool   { return t == TexLoamyClayey || t == TexMuckyLoamClay }      // BX58, BX60

// ParseDepthRange parses a workbook depth cell, "start-end" in inches (e.g. "0-6").
func ParseDepthRange(s string) (start, end float64, err error) {
	s = strings.TrimSpace(s)
	i := strings.IndexByte(s, '-')
	if i <= 0 || i == len(s)-1 {
		return 0, 0, fmt.Errorf("depth %q must be start-end in inches, e.g. 0-6", s)
	}
	start, err1 := strconv.ParseFloat(strings.TrimSpace(s[:i]), 64)
	end, err2 := strconv.ParseFloat(strings.TrimSpace(s[i+1:]), 64)
	if err1 != nil || err2 != nil || start < 0 {
		return 0, 0, fmt.Errorf("depth %q must be start-end in inches, e.g. 0-6", s)
	}
	if end <= start {
		return 0, 0, fmt.Errorf("depth %q: end must be greater than start", s)
	}
	return start, end, nil
}

// redoxRow is one redox feature (one form row).
type redoxRow struct {
	ID       string
	Color    Color
	Pct      float64
	Type     string // C, D, RM, MS
	Contrast string // contrast vs the layer matrix (all types; display)
}

// isConc reports a redox concentration (helper column CA only rates rows whose type contains "C").
func (r redoxRow) isConc() bool {
	return strings.Contains(strings.ToUpper(r.Type), "C") && !strings.EqualFold(r.Type, "CS")
}

// isDepletion reports a depletion (SEARCH("D", AI)).
func (r redoxRow) isDepletion() bool { return strings.Contains(strings.ToUpper(r.Type), "D") }

// distinctOrProminent reports a concentration rated Distinct or Prominent (CA = BZ59|BZ60).
func (r redoxRow) distinctOrProminent() bool { return r.isConc() && IsDistinctOrProminent(r.Contrast) }

// layer is one horizon expanded the way the workbook sees it.
type layer struct {
	ID         string
	Index      int // position in the UI list
	Start, End float64
	Thick      float64
	TexRaw     string // AQ: texture entered on this layer
	Tex        string // CB: texture, inherited from the layer above when blank
	Valid      bool   // B and AQ both entered
	Matrix     Color  // BR/BS/BT, inherited from the layer above when blank
	Master     model.MunsellColor
	InMaster   bool
	MatrixPct  float64 // BU (0 when blank)
	Redox      []redoxRow
	Redox2     bool // CF: ≥ 2% distinct/prominent concentrations in the layer
	Redox5     bool // CJ: ≥ 5%
}

// profile is the soil profile prepared for the indicator engine.
type profile struct {
	e                *Engine
	L                []layer
	restrictiveType  string
	restrictiveDepth float64
	restrictiveOK    bool
}

// SoilValidation checks the profile like the workbook's entry checks (spec §2.4).
func (e *Engine) SoilValidation(s *model.Soil) []string {
	errs := []string{} // never nil: the UI reads .length
	prevEnd, havePrev := 0.0, false
	for i, l := range s.Layers {
		n := i + 1
		start, okS := l.DepthStart.Float()
		end, okE := l.DepthEnd.Float()
		switch {
		case l.DepthStart.Blank() && l.DepthEnd.Blank():
			errs = append(errs, fmt.Sprintf("Horizon %d: enter the depth as start-end in inches (e.g. 0-6).", n))
			havePrev = false
			continue
		case !okS || !okE || start < 0:
			errs = append(errs, fmt.Sprintf("Horizon %d: depth must be numbers only (start-end in inches).", n))
			havePrev = false
			continue
		case end <= start:
			errs = append(errs, fmt.Sprintf("Horizon %d: end depth must be greater than start depth.", n))
		}
		if havePrev && start != prevEnd {
			errs = append(errs, fmt.Sprintf("Horizon %d: start depth (%s\") should equal the previous horizon's end depth (%s\").",
				n, trimNum(start), trimNum(prevEnd)))
		}
		if i == 0 && start != 0 {
			errs = append(errs, "Horizon 1: the profile should start at the soil surface (0 in.).")
		}
		prevEnd, havePrev = end, true

		if c := strings.TrimSpace(l.MatrixColor); c != "" {
			if _, ok := e.MasterColor(c); !ok {
				errs = append(errs, fmt.Sprintf("Horizon %d: matrix color %q is not in the Munsell soil color list (hue value/chroma, e.g. 10YR 4/2).", n, c))
			}
		}
		if t := strings.TrimSpace(l.Texture); t != "" {
			if _, ok := canonicalTexture[strings.ToLower(t)]; !ok {
				errs = append(errs, fmt.Sprintf("Horizon %d: texture %q is not one of the form's textures.", n, t))
			}
		}
		if pct, ok := l.MatrixPct.Float(); ok && (pct < 0 || pct > 100) {
			errs = append(errs, fmt.Sprintf("Horizon %d: matrix %% must be between 0 and 100.", n))
		}
		for j, rf := range l.RedoxFeatures {
			if c := strings.TrimSpace(rf.Color); c != "" {
				if _, ok := e.MasterColor(c); !ok {
					errs = append(errs, fmt.Sprintf("Horizon %d, redox feature %d: color %q is not in the Munsell soil color list.", n, j+1, c))
				}
			}
			if pct, ok := rf.Pct.Float(); ok && (pct < 0 || pct > 100) {
				errs = append(errs, fmt.Sprintf("Horizon %d, redox feature %d: %% must be between 0 and 100.", n, j+1))
			}
		}
	}
	if !s.RestrictiveDepth.Blank() {
		if d, ok := s.RestrictiveDepth.Float(); !ok || d < 0 {
			errs = append(errs, "Restrictive layer depth must be a single number of inches.")
		}
	}
	return errs
}

func trimNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// buildProfile converts the UI layers into the workbook's row model. Layers whose
// depth cannot be read are left out (they are reported by SoilValidation).
func (e *Engine) buildProfile(s *model.Soil) *profile {
	p := &profile{e: e, restrictiveType: s.RestrictiveType}
	p.restrictiveDepth, p.restrictiveOK = s.RestrictiveDepth.Float()

	var prevTex string
	var prevMatrix Color
	var prevMaster model.MunsellColor
	var prevInMaster bool
	var prevPct float64
	for i, l := range s.Layers {
		start, okS := l.DepthStart.Float()
		end, okE := l.DepthEnd.Float()
		if !okS || !okE || end <= start {
			continue
		}
		ly := layer{ID: l.ID, Index: i, Start: start, End: end, Thick: end - start}
		ly.TexRaw = normTexture(l.Texture)
		ly.Tex = ly.TexRaw
		if ly.Tex == "" {
			ly.Tex = prevTex
		}
		ly.Valid = ly.TexRaw != ""
		if strings.TrimSpace(l.MatrixColor) != "" {
			ly.Matrix = ParseMunsell(l.MatrixColor)
			ly.Master, ly.InMaster = e.MasterColor(l.MatrixColor)
			ly.MatrixPct, _ = l.MatrixPct.Float()
		} else {
			ly.Matrix, ly.Master, ly.InMaster, ly.MatrixPct = prevMatrix, prevMaster, prevInMaster, prevPct
		}
		sum2 := 0.0
		for _, rf := range l.RedoxFeatures {
			pct, _ := rf.Pct.Float()
			rr := redoxRow{ID: rf.ID, Color: ParseMunsell(rf.Color), Pct: pct, Type: strings.ToUpper(strings.TrimSpace(rf.Type))}
			rr.Contrast = e.Contrast(ly.Matrix, rr.Color)
			if rr.distinctOrProminent() && pct > 0 {
				sum2 += pct
				if pct >= 2 {
					ly.Redox2 = true
				}
				if pct >= 5 {
					ly.Redox5 = true
				}
			}
			ly.Redox = append(ly.Redox, rr)
		}
		// CC/CD/CE/CF (2%) and CG/CH/CI/CJ (5%): one feature, or the layer's
		// features together, reach the threshold.
		if sum2 >= 2 {
			ly.Redox2 = true
		}
		if sum2 >= 5 {
			ly.Redox5 = true
		}
		p.L = append(p.L, ly)
		prevTex, prevMatrix, prevMaster, prevInMaster, prevPct = ly.Tex, ly.Matrix, ly.Master, ly.InMaster, ly.MatrixPct
	}
	return p
}

// depleted/gleyed/redox flags from the Master Soil List (columns 2-4).
func (l layer) depleted() bool    { return l.InMaster && l.Master.Depleted }
func (l layer) gleyed() bool      { return l.InMaster && l.Master.Gleyed }
func (l layer) redoxMatrix() bool { return l.InMaster && l.Master.Redox }
func (l layer) hasMatrix() bool   { return !l.Matrix.Blank() }

// thick returns the layer thickness when cond holds, else 0.
func (l layer) thickIf(cond bool) float64 {
	if cond {
		return l.Thick
	}
	return 0
}

// ---------------------------------------------------------------------------
// Running totals. Each indicator block accumulates the thickness (q) of
// qualifying layers row by row.

// runMaxStart is the "Min Cum. Thickness / Max Start Depth" pattern (e.g. DL):
// accumulation stops once a layer starts below maxStart without anything
// qualifying above, a non-qualifying layer resets a total that has not yet
// reached minThk, and rows without depth or texture are carried over.
// When startInclusive is set, "below" means start ≥ maxStart (A12, DY).
func (p *profile) runMaxStart(q []float64, minThk, maxStart float64, startInclusive bool) []float64 {
	rt := make([]float64, len(p.L))
	beyond := func(s float64) bool {
		if startInclusive {
			return s >= maxStart
		}
		return s > maxStart
	}
	for i, l := range p.L {
		if i == 0 {
			if !beyond(l.Start) {
				rt[0] = q[0]
			}
			continue
		}
		prev := rt[i-1]
		switch {
		case beyond(l.Start) && prev == 0:
			rt[i] = 0
		case !l.Valid || l.Start > minThk+maxStart:
			rt[i] = prev
		case q[i] == 0 && prev < minThk:
			rt[i] = 0
		default:
			rt[i] = prev + q[i]
		}
	}
	return rt
}

// runCapped is the "Min Cum. Thickness / Max Comp. Depth" pattern (e.g. GY):
// only the part of each layer above capDepth counts. With reset, a
// non-qualifying layer resets a total that has not yet reached minThk.
func (p *profile) runCapped(q []float64, minThk, capDepth float64, reset bool) []float64 {
	rt := make([]float64, len(p.L))
	for i, l := range p.L {
		prev := 0.0
		if i > 0 {
			prev = rt[i-1]
			if !l.Valid {
				rt[i] = prev
				continue
			}
		}
		switch {
		case i > 0 && reset && q[i] == 0 && prev < minThk:
			rt[i] = 0
		case l.End <= capDepth:
			rt[i] = prev + q[i]
		case l.Start < capDepth && q[i] > 0:
			rt[i] = prev + q[i] - (l.End - capDepth)
		default:
			rt[i] = prev
		}
	}
	return rt
}

// interrupted is the "chroma > 2 mineral ≥ 6 in. above the indicator" test
// (e.g. columns CO/CP): it sums the thickness of mineral layers with matrix
// chroma > 2 that lie above the point where the indicator starts, and blocks the
// indicator once that reaches 6 in. started(i) reports whether the indicator has
// started at or above layer i.
func (p *profile) interrupted(started func(i int) bool) bool {
	sum := 0.0
	for i, l := range p.L {
		if isMineral(l.Tex) && !started(i) && l.Matrix.ChromaOver(2) {
			sum += l.Thick
		}
		if l.Valid && sum >= 6 {
			return true
		}
	}
	return false
}

// startedByTotal: the indicator has started once its running total is non-zero.
func startedByTotal(rt []float64) func(int) bool {
	return func(i int) bool {
		for j := 0; j <= i; j++ {
			if rt[j] > 0 {
				return true
			}
		}
		return false
	}
}

// startedByFlag: the indicator has started once any layer qualified.
func startedByFlag(flag []bool) func(int) bool {
	return func(i int) bool {
		for j := 0; j <= i; j++ {
			if flag[j] {
				return true
			}
		}
		return false
	}
}

func last(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	return v[len(v)-1]
}

func anyTrue(v []bool) bool {
	for _, b := range v {
		if b {
			return true
		}
	}
	return false
}

func sum(v []float64) float64 {
	t := 0.0
	for _, x := range v {
		t += x
	}
	return t
}
