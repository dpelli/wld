package engine

import (
	"strings"
)

// Block results carry the workbook's raw values: "X", "?", "?C" (possible by a
// combination of indicators) or "".
const possibleCombo = "?C"

// soilBlocks holds every indicator block's result (row 18 of its helper block),
// keyed by the helper cell the form checkboxes read.
type soilBlocks struct {
	cells map[string]string // e.g. "CK18" -> "?"
	calc  map[string][]float64
	rt    map[string][]float64
	fu    bool // FU: dark sandy surface directly over chroma ≤ 2 (S7 combinations)
	gq    bool // GQ: F1 interrupted by chroma > 2 mineral above
	c4    bool // JA18
}

// Indicator thresholds, named after the workbook's "Conditions" cells.
const (
	a1MinThick, a1MaxDepth     = 16.0, 32.0 // CK15, CK17
	a2MinThick                 = 8.0        // CQ15
	a3MinThick, a3MaxStart     = 8.0, 6.0   // CU15, CU17
	a5MaxStart                 = 6.0        // DB17
	a10MinThick, a10MaxStart   = 0.75, 6.0  // DJ15, DJ17
	a11MinThick, a11MaxStart   = 6.0, 12.0  // DO15, DO17
	a11bMinThick, a11bMaxStart = 2.0, 12.0  // DP15, DP17 (fragmental)
	a12UpperThick, a12UpperMax = 12.0, 6.0  // DW11, DW13
	a12LowerThick, a12LowerMin = 6.0, 12.0  // DW15, DW17
	a16MinThick, a16MaxStart   = 4.0, 6.0   // EE15, EE17
	a17LowerA, a17LowerB       = 3.0, 2.0   // EH7, EH9
	a17LowerMax, a17Under      = 12.0, 3.0  // EH11, EH13
	a17UpperThick, a17UpperMax = 2.0, 6.0   // EH15, EH17
	a18MaxStart                = 10.0       // ES17
	s1MinThick, s1MaxStart     = 2.0, 6.0   // EU15, EU17
	s3MinThick, s3MaxStart     = 2.0, 6.0   // EZ15, EZ17
	s4MaxStart                 = 6.0        // FF17
	s5MinThick, s5MaxStart     = 4.0, 6.0   // FJ15, FJ17
	s6MaxStart                 = 6.0        // FO17
	s7MinThick, s7MaxStart     = 4.0, 6.0   // FQ15, FQ17
	s8DarkPct, s8MaxStart      = 5.0, 6.0   // FX7, FX17
	s9MinThick, s9MaxStart     = 2.0, 6.0   // GF15, GF17
	s11MinThick, s11MaxStart   = 2.0, 4.0   // GJ15, GJ17
	f1MinThick, f1MaxStart     = 4.0, 6.0   // GM15, GM17
	f2MaxStart                 = 12.0       // GR17
	f3aMinThick, f3aMaxDepth   = 2.0, 6.0   // GV15, GV17
	f3bMinThick, f3bMaxStart   = 6.0, 10.0  // GW15, GW17
	f6MinThick, f6MaxDepth     = 4.0, 12.0  // HC15, HC17
	f7Depl10, f7Depl20         = 10.0, 20.0 // HH7, HH8
	f7MinThick, f7MaxDepth     = 4.0, 12.0  // HH15, HH17
	f8MinThick, f8MaxDepth     = 2.0, 6.0   // HT15, HT17
	f10MaxStart                = 4.0        // HW17
	f12RedoxPct                = 2.0        // HY7
	f12MinThick, f12MaxDepth   = 4.0, 12.0  // HY15, HY17
	f19RedoxPct                = 20.0       // IG7
	f19MinThick, f19MaxStart   = 6.0, 10.0  // IG15, IG17
	f21RedoxPct                = 10.0       // IN7
	f21MinThick, f21MaxStart   = 4.0, 10.0  // IN15, IN17
	f22MinThick, f22MaxStart   = 6.0, 4.0   // IU15, IU17
	c4MaxStart                 = 12.0       // JA17
)

// runSoilBlocks evaluates every indicator block (Page 3 columns CK-JB) and the
// combination blocks (rows 39-54). c1Checked is hydrology C1 (feeds A4, DA6);
// marlHydro is hydrology B15 (feeds F10, HW18).
func (p *profile) runSoilBlocks(subregion string, c1Checked, marlHydro bool) *soilBlocks {
	b := &soilBlocks{cells: map[string]string{}, calc: map[string][]float64{}, rt: map[string][]float64{}}
	n := len(p.L)
	L := p.L
	q := func(f func(l layer) bool) []float64 {
		out := make([]float64, n)
		for i, l := range L {
			out[i] = l.thickIf(f(l))
		}
		return out
	}
	flags := func(f func(i int, l layer) bool) []bool {
		out := make([]bool, n)
		for i, l := range L {
			out[i] = f(i, l)
		}
		return out
	}
	set := func(cell string, ok bool, v string) {
		if ok {
			b.cells[cell] = v
		} else {
			b.cells[cell] = ""
		}
	}

	// ---- A1 Histosol (CK): organic material ≥ 16 in. within 32 in., or organic
	// material over a restrictive layer at the bottom of the profile. Always "?".
	{
		cl := q(func(l layer) bool { return isOrganic(l.TexRaw) })
		cm := p.runCapped(cl, a1MinThick, a1MaxDepth, false)
		allOrganic := n > 0
		for _, l := range L {
			if !isOrganic(l.Tex) {
				allOrganic = false
			}
		}
		overRestrictive := allOrganic && p.restrictiveOK && n > 0 && p.restrictiveDepth == L[n-1].End
		set("CK18", !p.interrupted(startedByTotal(cm)) && (overRestrictive || last(cm) >= a1MinThick), "?")
	}

	// ---- A2 Histic Epipedon (CQ): ≥ 8 in. of organic material from the surface
	// directly over mineral soil with chroma ≤ 2.
	{
		cs := make([]float64, n)
		contiguous := true
		for i, l := range L {
			cr := l.thickIf(isOrganic(l.Tex))
			if cr == 0 {
				contiguous = false
			}
			switch {
			case i == 0:
				cs[0] = cr
			case !l.Valid:
				cs[i] = cs[i-1]
			case contiguous:
				cs[i] = cs[i-1] + cr
			default:
				cs[i] = 0
			}
		}
		ct := flags(func(i int, l layer) bool {
			return i > 0 && cs[i-1] >= a2MinThick && isMineral(l.Tex) && l.Matrix.ChromaAtMost(2)
		})
		set("CQ18", anyTrue(ct), "X")
	}

	// ---- A3 Black Histic (CU): ≥ 8 in. of organic material, hue 10YR or yellower,
	// value ≤ 3, chroma ≤ 1, starting within 6 in., over mineral chroma ≤ 2.
	{
		cv := q(func(l layer) bool {
			h := l.Matrix.Hue
			return isOrganic(l.TexRaw) && (h == "10YR" || h == "2.5Y" || h == "5Y") &&
				l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1)
		})
		cw := p.runMaxStart(cv, a3MinThick, a3MaxStart, false)
		cx := flags(func(i int, l layer) bool {
			return i > 0 && cw[i-1] >= a3MinThick && cv[i-1] > 0 && isMineral(l.TexRaw) && l.Matrix.ChromaAtMost(2)
		})
		set("CU18", !p.interrupted(startedByTotal(cw)) && anyTrue(cx), "X")
	}

	// ---- A4 Hydrogen Sulfide (DA6): follows hydrology C1.
	set("DA6", c1Checked, "X")

	// ---- A5 Stratified Layers (DB): several stratified layers starting within
	// 6 in., at least one dark (value ≤ 3, chroma ≤ 1) or mucky/organic, the
	// others chroma ≤ 2. Always "?".
	{
		const (
			no  = 0
			yes = 1
			na  = 2 // the workbook's 0: row not counted in this column
		)
		dc := make([]int, n)
		dd := make([]int, n)
		for i, l := range L {
			mucky := l.Tex == TexMuckyLoamClay || l.Tex == TexMuckySand || isOrganic(l.Tex)
			if (l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1)) || mucky {
				dc[i] = b2i(l.TexRaw != "")
			}
			if dc[i] == yes {
				dd[i] = na
			} else if l.Matrix.ChromaAtMost(2) {
				dd[i] = b2i(l.TexRaw != "")
			}
		}
		de := make([]int, n)
		for i, l := range L {
			prev := 0
			if i > 0 {
				prev = de[i-1]
			}
			de[i] = prev
			if l.Start <= a5MaxStart && dd[i] == yes {
				de[i] = prev + 1
			}
		}
		dcAbove := func(i int) bool { // any DC TRUE in rows < i
			for j := 0; j < i; j++ {
				if dc[j] == yes {
					return true
				}
			}
			return false
		}
		started := false
		dg19, killed := false, false
		for i, l := range L {
			if i > 0 {
				var df bool
				if !dcAbove(i) {
					df = de[i-1] >= 2 && dc[i] == yes
				} else {
					df = l.Start <= a5MaxStart && (dd[i] == yes || dc[i] == yes)
				}
				if df {
					dg19 = true
				}
				// DH/DI: once started, a layer that qualifies in neither column ends it.
				if started && dc[i] == no && dd[i] == no {
					killed = true
				}
			}
			// DG: a chroma ≤ 2 layer within 6 in. above a dark/mucky layer within 6 in.
			for j := i + 1; j < n; j++ {
				if dc[j] == yes {
					if l.Start <= a5MaxStart && L[j].Start <= a5MaxStart && dd[i] == yes {
						dg19 = true
					}
					break
				}
			}
			if dc[i] == yes || dd[i] == yes {
				started = true
			}
		}
		set("DB18", !killed && dg19, "?")
	}

	// ---- A10 2 cm Muck (DJ): ≥ 0.75 in. of muck, value ≤ 3, chroma ≤ 1, within 6 in.
	{
		dk := q(func(l layer) bool { return l.Tex == TexMuck && l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1) })
		dl := p.runMaxStart(dk, a10MinThick, a10MaxStart, false)
		set("DJ18", !p.interrupted(startedByTotal(dl)) && last(dl) >= a10MinThick, "X")
	}

	// ---- A11 Depleted Below Dark Surface (DO/DP): a depleted or gleyed matrix
	// (≥ 60%) starting within 12 in., directly below a dark surface.
	{
		const (
			dqFalse = iota
			dqTrue
			dqSand
		)
		dq := make([]int, n)
		for i, l := range L {
			cond := l.Start <= 6
			if i > 0 && dq[i-1] != dqFalse {
				cond = true
			}
			if !cond {
				continue
			}
			switch {
			case isSandy(l.Tex) && l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1):
				dq[i] = dqSand
			case (isLoamy(l.Tex) || isOrganic(l.Tex)) && l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(2):
				dq[i] = dqTrue
			}
		}
		dr := make([]float64, n)
		for i, l := range L {
			if i == 0 || !(dq[i-1] != dqFalse || (i >= 2 && dr[i-1] > 0)) {
				continue
			}
			if (l.depleted() || l.gleyed()) && l.MatrixPct >= 60 {
				dr[i] = l.Thick
			} else if l.redoxMatrix() && l.Redox2 && l.MatrixPct >= 60 {
				dr[i] = l.Thick
			}
		}
		ds := p.runMaxStart(dr, a11MinThick, a11MaxStart, false)
		dt := p.runMaxStart(dr, a11bMinThick, a11bMaxStart, false)
		dqTrueFlag := make([]bool, n)
		anySand, anyTrueDQ := false, false
		for i := range dq {
			dqTrueFlag[i] = dq[i] == dqTrue
			anySand = anySand || dq[i] == dqSand
			anyTrueDQ = anyTrueDQ || dq[i] == dqTrue
		}
		res := ""
		if !p.interrupted(startedByFlag(dqTrueFlag)) {
			switch {
			case anySand:
				if last(ds) >= a11MinThick || last(dt) >= a11bMinThick {
					res = "?"
				}
			case anyTrueDQ:
				if last(ds) >= a11MinThick {
					res = "X"
				} else if last(dt) >= a11bMinThick {
					res = "?"
				}
			}
		}
		b.cells["DO18"] = res
	}

	// ---- A12 Thick Dark Surface (DW): ≥ 12 in. of value ≤ 2.5, chroma ≤ 1 from
	// within 6 in., over a depleted/gleyed matrix ≥ 6 in. thick starting below 12 in.;
	// layers in between must be value ≤ 3, chroma ≤ 1.
	{
		dx := q(func(l layer) bool { return l.Matrix.ValueAtMost(2.5) && l.Matrix.ChromaAtMost(1) })
		dy := p.runMaxStart(dx, a12UpperThick, a12UpperMax, true)
		dz := make([]float64, n)
		for i, l := range L {
			if !l.hasMatrix() {
				continue
			}
			if ((l.depleted() || l.gleyed()) && l.MatrixPct >= 60) || (l.redoxMatrix() && l.Redox2 && l.MatrixPct >= 60) {
				dz[i] = l.Thick
			}
		}
		ea := make([]float64, n)
		for i, l := range L {
			if i == 0 {
				if l.Start >= a12LowerMin {
					ea[0] = dz[0]
				}
				continue
			}
			prev := ea[i-1]
			switch {
			case l.Start < a12LowerMin || (dz[i] == 0 && prev < a12LowerThick):
				ea[i] = 0
			case !l.Valid:
				ea[i] = prev
			default:
				ea[i] = prev + dz[i]
			}
		}
		res := ""
		if !p.interrupted(startedByTotal(dy)) && last(ea) >= a12LowerThick && last(dy) >= a12UpperThick {
			hasFalse, hasSand, hasTrue := false, false, false
			for i, l := range L {
				if !(dy[i] > 0 && ea[i] == 0) {
					continue
				}
				switch {
				case !(l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1)):
					hasFalse = true
				case isSandy(l.Tex):
					hasSand = true
				default:
					hasTrue = true
				}
			}
			switch {
			case hasFalse:
			case hasSand:
				res = "?"
			case hasTrue:
				res = "X"
			}
		}
		b.cells["DW18"] = res
	}

	// ---- A16 Coast Prairie Redox (EE): ≥ 4 in. with chroma ≤ 3 and ≥ 2%
	// distinct/prominent redox, starting within 6 in. (no form checkbox).
	{
		ef := q(func(l layer) bool { return l.Matrix.ChromaAtMost(3) && l.Redox2 })
		eg := p.runMaxStart(ef, a16MinThick, a16MaxStart, false)
		set("EE18", last(eg) >= a16MinThick, "X")
	}

	// ---- A17 Mesic Spodic (EH): ≥ 2 in. value ≤ 3, chroma ≤ 2 within 6 in.,
	// directly over ≥ 3 in. value ≤ 3, chroma ≤ 3, or ≥ 2 in. value ≥ 4,
	// chroma ≤ 2 over ≥ 3 in. value ≤ 3, chroma ≤ 3, within 12 in.
	{
		ei := q(func(l layer) bool { return l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(2) })
		ej := p.runMaxStart(ei, a17UpperThick, a17UpperMax, false)
		ek := make([]float64, n)
		em := make([]float64, n)
		eo := make([]float64, n)
		for i, l := range L {
			if i == 0 {
				continue
			}
			upperOK := ej[i-1] >= a17UpperThick
			if upperOK && (ei[i-1] > 0 || ek[i-1] > 0) && L[i-1].Start != l.Start &&
				l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(3) {
				ek[i] = l.Thick
			}
			if upperOK && (ei[i-1] > 0 || em[i-1] > 0) && l.Matrix.ValueAtLeast(4) && l.Matrix.ChromaAtMost(2) {
				em[i] = l.Thick
			}
		}
		el := p.runMaxStart(ek, a17LowerA, a17LowerMax, false)
		en := p.runMaxStart(em, a17LowerB, a17LowerMax, false)
		for i, l := range L {
			if i < 1 {
				continue
			}
			if en[i-1] >= a17LowerB && (em[i-1] > 0 || eo[i-1] > 0) && l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(3) {
				eo[i] = l.Thick
			}
		}
		ep := make([]float64, n)
		for i, l := range L {
			switch {
			case i == 0:
				ep[0] = eo[0]
			case !l.Valid:
				ep[i] = ep[i-1]
			case eo[i] == 0 && ep[i-1] < a17Under:
				ep[i] = 0
			default:
				ep[i] = ep[i-1] + eo[i]
			}
		}
		ok := !p.interrupted(startedByTotal(ej)) && last(ej) >= a17UpperThick &&
			(last(el) >= a17LowerA || (last(en) >= a17LowerB && last(ep) >= a17Under))
		set("EH18", ok, "?")
	}

	// ---- A18 Iron Monosulfide (ES): starting within 10 in., concentrations
	// (type C) with value ≤ 4 and chroma ≤ 2. Always "?".
	{
		ok := false
		for _, l := range L {
			for _, r := range l.Redox {
				if l.Start <= a18MaxStart && r.Type == "C" && r.Color.ValueAtMost(4) && r.Color.ChromaAtMost(2) {
					ok = true
				}
			}
		}
		set("ES18", ok, "?")
	}

	// ---- S1 Sandy Mucky Mineral (EU): ≥ 2 in. of mucky sand starting within 6 in.
	{
		ev := q(func(l layer) bool { return l.Tex == TexMuckySand })
		ew := p.runMaxStart(ev, s1MinThick, s1MaxStart, false)
		set("EU18", !p.interrupted(startedByTotal(ew)) && last(ew) >= s1MinThick, "X")
	}

	// ---- S3 5 cm Mucky Peat or Peat (EZ): ≥ 2 in. mucky peat or peat, value ≤ 3,
	// chroma ≤ 2, starting within 6 in., over sandy material.
	{
		fa := q(func(l layer) bool {
			return (l.Tex == TexMuckyPeat || l.Tex == TexPeat) && l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(2)
		})
		fb := p.runMaxStart(fa, s3MinThick, s3MaxStart, false)
		fc := flags(func(i int, l layer) bool { return i > 0 && fb[i-1] >= s3MinThick && fa[i-1] > 0 && isSandy(l.Tex) })
		set("EZ18", !p.interrupted(startedByTotal(fb)) && anyTrue(fc), "X")
	}

	// ---- S4 Sandy Gleyed Matrix (FF): sandy, gleyed matrix ≥ 60%, starting within 6 in.
	{
		fg := flags(func(_ int, l layer) bool {
			return l.hasMatrix() && l.Valid && isSandy(l.Tex) && l.gleyed() && l.MatrixPct >= 60 && l.Start <= s4MaxStart
		})
		set("FF18", !p.interrupted(startedByFlag(fg)) && anyTrue(fg), "X")
	}

	// ---- S5 Sandy Redox (FJ): ≥ 4 in. sandy, matrix ≥ 60% chroma ≤ 2 with ≥ 2%
	// distinct/prominent redox concentrations, starting within 6 in.
	fk := q(func(l layer) bool { return isSandy(l.Tex) && l.MatrixPct >= 60 && l.Matrix.ChromaAtMost(2) && l.Redox2 })
	fl := p.runMaxStart(fk, s5MinThick, s5MaxStart, false)
	s5Int := p.interrupted(startedByTotal(fl))
	set("FJ18", !s5Int && last(fl) >= s5MinThick, "X")
	b.calc["S5"], b.rt["S5"] = fk, fl

	// ---- S6 Stripped Matrix (FO): sandy layer starting within 6 in. with ≥ 10%
	// stripped areas (matrix ≤ 90%). Always "?".
	{
		fp := flags(func(_ int, l layer) bool {
			return l.Valid && isSandy(l.Tex) && l.Start <= s6MaxStart && l.MatrixPct > 0 && l.MatrixPct <= 90
		})
		set("FO18", anyTrue(fp), "?")
	}

	// ---- S7 Dark Surface (FQ): ≥ 4 in. sandy, value ≤ 3, chroma ≤ 1, starting
	// within 6 in., directly over chroma ≤ 2. Always "?".
	fr := q(func(l layer) bool { return isSandy(l.Tex) && l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1) })
	fs := p.runMaxStart(fr, s7MinThick, s7MaxStart, false)
	{
		ft := flags(func(i int, l layer) bool {
			if i == 0 {
				return fr[0] > s7MinThick && l.Start <= s7MaxStart && l.Valid
			}
			thick := (fr[i] > s7MinThick && l.Start <= s7MaxStart) || (fs[i] > s7MinThick && fr[i-1] > 0) ||
				(fs[i-1] >= s7MinThick && fr[i-1] > 0)
			return thick && l.Valid && l.Matrix.ChromaAtMost(2)
		})
		for i, l := range L {
			if i > 0 && fr[i-1] > 0 && l.Valid && l.Matrix.ChromaAtMost(2) {
				b.fu = true
			}
		}
		set("FQ18", !p.interrupted(startedByTotal(fs)) && anyTrue(ft), "?")
	}
	s7Int := p.interrupted(startedByTotal(fs))
	b.calc["S7"], b.rt["S7"] = fr, fs

	// ---- S8 Polyvalue Below Surface (FX): a sandy layer (value ≤ 3, chroma ≤ 1)
	// starting within 6 in., over a layer with ≥ 5% value ≤ 3, chroma ≤ 1 and the
	// rest value ≥ 4, chroma ≤ 1. Always "?".
	{
		fy := flags(func(_ int, l layer) bool {
			return isSandy(l.Tex) && l.Start <= s8MaxStart && l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1)
		})
		gc := false
		for i, l := range L {
			if i == 0 || !fy[i-1] || !l.Valid {
				continue
			}
			mDark := l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1)
			mLight := l.Matrix.ValueAtLeast(4) && l.Matrix.ChromaAtMost(1)
			rows := l.Redox
			if len(rows) == 0 {
				rows = []redoxRow{{}}
			}
			darkPct := 0.0
			for _, r := range rows {
				rDark := r.Color.ValueAtMost(3) && r.Color.ChromaAtMost(1)
				rLight := r.Color.ValueAtLeast(4) && r.Color.ChromaAtMost(1)
				fz := ((l.MatrixPct >= s8DarkPct && mDark) || (r.Pct >= s8DarkPct && rDark)) && (mLight || rLight)
				if fz {
					gc = true
				}
				if rDark && mLight {
					darkPct += r.Pct // GA
				}
			}
			if darkPct >= s8DarkPct {
				gc = true
			}
		}
		set("FX18", !p.interrupted(startedByFlag(fy)) && gc, "?")
	}

	// ---- S9 Thin Dark Surface (GF): ≥ 2 in. sandy value ≤ 3, chroma ≤ 1 starting
	// within 6 in., directly over value ≤ 4, chroma ≤ 1. Always "?".
	{
		gg := q(func(l layer) bool { return isSandy(l.Tex) && l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1) })
		gh := p.runMaxStart(gg, s9MinThick, s9MaxStart, false)
		gi := flags(func(i int, l layer) bool {
			return i > 0 && gh[i-1] >= s9MinThick && gg[i-1] > 0 && l.Valid && l.Matrix.ValueAtMost(4) && l.Matrix.ChromaAtMost(1)
		})
		set("GF18", anyTrue(gi), "?")
	}

	// ---- S11 High Chroma Sands (GJ): ≥ 2 in. sandy, chroma ≤ 4 with ≥ 2%
	// distinct/prominent redox, starting within 4 in. Always "?".
	{
		gk := q(func(l layer) bool { return isSandy(l.Tex) && l.Matrix.ChromaAtMost(4) && l.Redox2 })
		gl := p.runMaxStart(gk, s11MinThick, s11MaxStart, false)
		set("GJ18", last(gl) >= s11MinThick, "?")
	}

	// ---- F1 Loamy Mucky Mineral (GM): ≥ 4 in. mucky loam/clay starting within 6 in.
	gn := q(func(l layer) bool { return l.Tex == TexMuckyLoamClay })
	gO := p.runMaxStart(gn, f1MinThick, f1MaxStart, false)
	f1Int := p.interrupted(startedByTotal(gO))
	b.gq = f1Int
	set("GM18", !f1Int && last(gO) >= f1MinThick, "X")
	b.calc["F1"], b.rt["F1"] = gn, gO

	// ---- F2 Loamy Gleyed Matrix (GR): loamy, gleyed matrix ≥ 60%, starting within 12 in.
	{
		gs := flags(func(_ int, l layer) bool {
			return l.hasMatrix() && l.Valid && isLoamy(l.Tex) && l.gleyed() && l.MatrixPct >= 60 && l.Start <= f2MaxStart
		})
		set("GR18", !p.interrupted(startedByFlag(gs)) && anyTrue(gs), "X")
	}

	// ---- F3 Depleted Matrix (GV/GW): loamy, depleted matrix ≥ 60% (or a
	// redox-capable matrix with ≥ 2% distinct/prominent redox); ≥ 2 in. within
	// 6 in., or ≥ 6 in. starting within 10 in.
	gx := q(func(l layer) bool {
		return l.hasMatrix() && isLoamy(l.Tex) && l.MatrixPct >= 60 && (l.depleted() || (l.redoxMatrix() && l.Redox2))
	})
	gy := p.runCapped(gx, f3aMinThick, f3aMaxDepth, true)
	gz := p.runMaxStart(gx, f3bMinThick, f3bMaxStart, false)
	f3Int := p.interrupted(startedByTotal(gz))
	set("GV18", !f3Int && (last(gy) >= f3aMinThick || last(gz) >= f3bMinThick), "X")
	b.calc["F3"], b.rt["F3a"], b.rt["F3b"] = gx, gy, gz

	// ---- F6 Redox Dark Surface (HC): ≥ 4 in. loamy within 12 in., value ≤ 3,
	// chroma ≤ 1 with ≥ 2% or chroma ≤ 2 with ≥ 5% distinct/prominent redox.
	hd := q(func(l layer) bool {
		return isLoamy(l.Tex) && ((l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1) && l.Redox2) ||
			(l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(2) && l.Redox5))
	})
	he := p.runCapped(hd, f6MinThick, f6MaxDepth, true)
	f6Int := p.interrupted(startedByTotal(he))
	set("HC18", !f6Int && last(he) >= f6MinThick, "X")
	b.calc["F6"], b.rt["F6"] = hd, he

	// ---- F7 Depleted Dark Surface (HH): ≥ 4 in. loamy within 12 in., value ≤ 3,
	// chroma ≤ 1 with ≥ 10% depletions, or chroma ≤ 2 with ≥ 20% depletions
	// (depletions: value ≥ 5, chroma ≤ 2).
	hp := q(func(l layer) bool {
		depl := 0.0
		for _, r := range l.Redox {
			if r.isDepletion() && r.Color.ValueAtLeast(5) && r.Color.ChromaAtMost(2) {
				depl += r.Pct
			}
		}
		return isLoamy(l.Tex) && ((l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(1) && depl >= f7Depl10) ||
			(l.Matrix.ValueAtMost(3) && l.Matrix.ChromaAtMost(2) && depl >= f7Depl20))
	})
	hq := p.runCapped(hp, f7MinThick, f7MaxDepth, true)
	f7Int := p.interrupted(startedByTotal(hq))
	set("HH18", !f7Int && last(hq) >= f7MinThick, "X")
	b.calc["F7"], b.rt["F7"] = hp, hq

	// ---- F8 Redox Depressions (HT): ≥ 2 in. loamy with ≥ 5% distinct/prominent
	// redox within 6 in. Always "?" (depressions only).
	{
		hu := q(func(l layer) bool { return isLoamy(l.Tex) && l.Redox5 })
		hv := p.runCapped(hu, f8MinThick, f8MaxDepth, true)
		set("HT18", last(hv) >= f8MinThick, "?")
	}

	// ---- F10 Marl (HW): loamy, value ≥ 5, chroma ≤ 2, starting within 4 in.;
	// "X" when it is the surface layer and Marl Deposits (B15) is checked.
	{
		hx := flags(func(_ int, l layer) bool {
			return l.Valid && isLoamy(l.Tex) && l.Matrix.ValueAtLeast(5) && l.Matrix.ChromaAtMost(2) && l.Start <= f10MaxStart
		})
		res := ""
		if anyTrue(hx) {
			res = "?"
			if marlHydro && hx[0] {
				res = "X"
			}
		}
		b.cells["HW18"] = res
	}

	// ---- F12 Iron-Manganese Masses (HY): ≥ 4 in. loamy within 12 in., matrix
	// ≥ 40% chroma ≤ 2 with ≥ 2% distinct/prominent masses of value ≤ 3,
	// chroma ≤ 3 (thickness waived for the surface layer). Always "?".
	{
		masses := func(l layer) bool {
			total := 0.0
			for _, r := range l.Redox {
				if r.distinctOrProminent() && r.Color.ValueAtMost(3) && r.Color.ChromaAtMost(3) {
					if r.Pct >= f12RedoxPct {
						return true
					}
					total += r.Pct
				}
			}
			return total >= f12RedoxPct
		}
		id := q(func(l layer) bool {
			return isLoamy(l.Tex) && l.Matrix.ChromaAtMost(2) && l.MatrixPct >= 40 && masses(l)
		})
		ie := p.runCapped(id, f12MinThick, f12MaxDepth, true)
		set("HY18", (n > 0 && id[0] > 0) || last(ie) >= f12MinThick, "?")
	}

	// ---- F19 Piedmont Floodplain Soils (IG): ≥ 6 in. loamy, matrix ≥ 60%
	// chroma ≤ 3 with ≥ 20% distinct/prominent redox, starting within 10 in.
	{
		il := q(func(l layer) bool {
			return isLoamy(l.Tex) && l.Matrix.ChromaAtMost(3) && l.MatrixPct >= 60 && layerConcPct(l) >= f19RedoxPct
		})
		im := p.runMaxStart(il, f19MinThick, f19MaxStart, false)
		set("IG18", last(im) >= f19MinThick, "?")
	}

	// ---- F21 Red Parent Material (IN): ≥ 4 in. loamy, hue 7.5YR or redder,
	// value and chroma > 2 and ≤ 4, with ≥ 10% distinct/prominent concentrations
	// or depletions, starting within 10 in.
	{
		is := q(func(l layer) bool {
			h := l.Matrix.Hue
			red := h == "5R" || h == "7.5R" || h == "10R" || h == "2.5YR" || h == "5YR" || h == "7.5YR"
			m := l.Matrix
			return red && isLoamy(l.Tex) && m.ValueOK && m.Value > 2 && m.Value <= 4 && m.ChromaOK && m.Chroma > 2 && m.Chroma <= 4 &&
				f21RedoxPctOf(l) >= f21RedoxPct
		})
		it := p.runMaxStart(is, f21MinThick, f21MaxStart, false)
		set("IN18", last(it) >= f21MinThick, "X")
	}

	// ---- F22 Very Shallow Dark Surface (IU): over bedrock within 10 in., loamy
	// layers value ≤ 2.5, chroma ≤ 1: ≥ 6 in. starting within 4 in. (bedrock
	// 6-10 in.) or more than half the depth to bedrock (bedrock ≤ 6 in.);
	// every layer must be dark or chroma ≤ 2. Always "?".
	{
		bedrock := strings.Contains(strings.ToLower(p.restrictiveType), "bedrock") && p.restrictiveOK && p.restrictiveDepth <= 10
		iw := q(func(l layer) bool {
			return isLoamy(l.Tex) && bedrock && l.Matrix.ValueAtMost(2.5) && l.Matrix.ChromaAtMost(1)
		})
		ix := p.runMaxStart(iw, f22MinThick, f22MaxStart, false)
		half := p.restrictiveDepth / 2
		iy := make([]float64, n)
		for i, l := range L {
			switch {
			case i == 0:
				iy[0] = iw[0]
			case !l.Valid:
				iy[i] = iy[i-1]
			case iw[i] == 0 && iy[i-1] < half:
				iy[i] = 0
			default:
				iy[i] = iy[i-1] + iw[i]
			}
		}
		allOK := n > 0
		for i, l := range L {
			if !(iw[i] > 0 || (isLoamy(l.Tex) && l.Matrix.ChromaAtMost(2))) {
				allOK = false
			}
		}
		ok := allOK && p.restrictiveOK &&
			((p.restrictiveDepth > 6 && last(ix) >= f22MinThick) || (p.restrictiveDepth <= 6 && last(iy) > half))
		set("IU18", ok, "?")
	}

	// ---- C4 Presence of Reduced Iron (JA): a reduced matrix (RM) in a layer
	// starting within 12 in.
	for _, l := range L {
		for _, r := range l.Redox {
			if l.Start <= c4MaxStart && r.Type == "RM" {
				b.c4 = true
			}
		}
	}
	set("JA18", b.c4, "X")

	// ---- Combinations and final S5/S7/F1/F3/F6/F7 results.
	p.combine(b, subregion, map[string]bool{"S5": s5Int, "S7": s7Int, "F1": f1Int, "F3": f3Int, "F6": f6Int, "F7": f7Int})
	return b
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}

// layerConcPct: a distinct/prominent concentration's % (largest single feature,
// or the layer's total), as in the IH/II/IJ/IK helper columns.
func layerConcPct(l layer) float64 {
	total, best := 0.0, 0.0
	for _, r := range l.Redox {
		if r.distinctOrProminent() && r.Pct > 0 {
			total += r.Pct
			if r.Pct > best {
				best = r.Pct
			}
		}
	}
	if best > total {
		return best
	}
	return total
}

// f21RedoxPctOf: % of distinct/prominent concentrations plus qualifying
// depletions (value ≥ 1 higher and chroma ≥ 1 lower than the matrix, or
// value ≥ 4 and chroma ≤ 2), as in IO/IP/IQ/IR.
func f21RedoxPctOf(l layer) float64 {
	total := 0.0
	for _, r := range l.Redox {
		if r.Pct <= 0 {
			continue
		}
		qualifies := r.distinctOrProminent()
		if !qualifies && r.isDepletion() && r.Color.ValueOK {
			chromaLower := false
			if l.Matrix.ChromaOK && r.Color.ChromaOK {
				chromaLower = l.Matrix.Chroma-r.Color.Chroma >= 1
			} else {
				chromaLower = !r.Color.ChromaOK
			}
			if (l.Matrix.ValueOK && r.Color.Value-l.Matrix.Value >= 1 && chromaLower) ||
				(r.Color.Value >= 4 && r.Color.ChromaAtMost(2)) {
				qualifies = true
			}
		}
		if qualifies {
			total += r.Pct
		}
	}
	return total
}
