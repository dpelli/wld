package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"wetland/internal/model"
)

// Color is a parsed Munsell notation, split the way the workbook does
// (Page 3 BR/BS/BT for the matrix, BV/BW/BX for redox): hue is the text before
// the first space, value is between the space and "/", chroma is after "/".
// A missing chroma (e.g. "N 4/") is blank, which the indicator tests treat as
// qualifying for "chroma ≤ 1" and "chroma ≤ 2".
type Color struct {
	Code     string
	Hue      string
	Value    float64
	ValueOK  bool
	Chroma   float64
	ChromaOK bool
}

// Blank reports an empty color cell.
func (c Color) Blank() bool { return c.Code == "" }

// ParseMunsell parses "10YR 4/2", "N 4/", "5GY 6/1". Invalid parts are left
// blank (ok=false) rather than failing, mirroring the workbook's IFERROR.
func ParseMunsell(code string) Color {
	code = strings.TrimSpace(code)
	c := Color{Code: code}
	if code == "" {
		return c
	}
	sp := strings.IndexByte(code, ' ')
	if sp < 0 {
		return c
	}
	c.Hue = strings.ToUpper(code[:sp])
	rest := strings.TrimSpace(code[sp+1:])
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return c
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(rest[:slash]), 64); err == nil {
		c.Value, c.ValueOK = v, true
	}
	if ch, err := strconv.ParseFloat(strings.TrimSpace(rest[slash+1:]), 64); err == nil {
		c.Chroma, c.ChromaOK = ch, true
	}
	return c
}

// ChromaAtMost reports chroma ≤ n, counting a blank chroma as qualifying
// (the workbook's OR($BT6=2,$BT6=1,$BT6="") pattern).
func (c Color) ChromaAtMost(n float64) bool { return !c.ChromaOK || c.Chroma <= n }

// ChromaOver reports a known chroma > n ($BT6>2,$BT6<>"").
func (c Color) ChromaOver(n float64) bool { return c.ChromaOK && c.Chroma > n }

// ValueAtMost reports a known value ≤ n ($BS6<>"",$BS6<=n).
func (c Color) ValueAtMost(n float64) bool { return c.ValueOK && c.Value <= n }

// ValueAtLeast reports a known value ≥ n.
func (c Color) ValueAtLeast(n float64) bool { return c.ValueOK && c.Value >= n }

func normColor(code string) string {
	return strings.Join(strings.Fields(strings.ToUpper(code)), " ")
}

// MasterColor looks a color up in the Master Soil List (VLOOKUP on BO59:BR494).
func (e *Engine) MasterColor(code string) (model.MunsellColor, bool) {
	c, ok := e.colors[normColor(code)]
	return c, ok
}

// Contrast categories.
const (
	Faint     = "Faint"
	Distinct  = "Distinct"
	Prominent = "Prominent"
)

// Contrast returns the contrast between a matrix and a redox color
// (Page 3 helper column CA; spec §2.4 "Redox contrast"):
//   - Faint if both colors have value ≤ 3 and chroma ≤ 2;
//   - for neutral (N) hues, the table is read with a hue difference of 1 (one N)
//     or 0 (both N);
//   - Prominent if the hue difference is ≥ 3 steps of the CC59:CD78 table;
//   - otherwise the Contrast Determination Table (CF59:CJ442) is used.
//
// It returns "" when either color is blank or not found in the tables.
//
// Note: the workbook's Faint test checks the redox chroma twice and never the
// matrix chroma; this follows the spec ("both colors") instead.
func (e *Engine) Contrast(matrix, redox Color) string {
	if matrix.Blank() || redox.Blank() || !matrix.ValueOK || !redox.ValueOK {
		return ""
	}
	if matrix.Value <= 3 && matrix.ChromaAtMost(2) && redox.Value <= 3 && redox.ChromaAtMost(2) {
		return Faint
	}
	dv := math.Abs(redox.Value - matrix.Value)
	dc := math.Abs(chromaOrZero(redox) - chromaOrZero(matrix))
	var dh int
	switch {
	case matrix.Hue == "N" && redox.Hue == "N":
		dh = 0
	case matrix.Hue == "N" || redox.Hue == "N":
		dh = 1
	default:
		hm, ok1 := e.hueIndex[matrix.Hue]
		hr, ok2 := e.hueIndex[redox.Hue]
		if !ok1 || !ok2 {
			return ""
		}
		dh = hm - hr
		if dh < 0 {
			dh = -dh
		}
		if dh >= 3 {
			return Prominent
		}
	}
	key := fmt.Sprintf("%d-%.1f-%d", dh, roundHalf(dv), int(math.Round(dc)))
	return e.contrast[key]
}

func chromaOrZero(c Color) float64 {
	if c.ChromaOK {
		return c.Chroma
	}
	return 0
}

// roundHalf rounds to the nearest 0.5 (the table's value-difference step);
// Excel's TEXT(x,"0.0") is applied to differences that are already in 0.5 steps.
func roundHalf(x float64) float64 { return math.Round(x*2) / 2 }

// IsDistinctOrProminent reports a contrast that counts toward the 2%/5% redox tests.
func IsDistinctOrProminent(contrast string) bool {
	return contrast == Distinct || contrast == Prominent
}

// ---------------------------------------------------------------------------
// Approximate display color (for UI swatches only; not used by any rule).

// hue family centres in CIELAB hue angle (degrees), indexed by Munsell family.
var familyAngle = map[string]float64{
	"R": 25, "YR": 60, "Y": 90, "GY": 120, "G": 160,
	"BG": 195, "B": 235, "PB": 275, "P": 315, "RP": 350,
}
var familyOrder = []string{"R", "YR", "Y", "GY", "G", "BG", "B", "PB", "P", "RP"}

// ApproxHex converts a Munsell notation to an approximate sRGB hex color using
// a simple HVC -> CIELCh mapping. It is good enough for a swatch, nothing more.
func ApproxHex(code string) string {
	c := ParseMunsell(code)
	if !c.ValueOK {
		return "#808080"
	}
	L := c.Value * 10.2
	C := 0.0
	h := 0.0
	if c.Hue != "N" && c.ChromaOK {
		step, fam := splitHue(c.Hue)
		fi := indexOf(familyOrder, fam)
		if fi >= 0 {
			// step 5 = family centre; 0/10 = boundary with neighbours
			a0 := familyAngle[fam]
			var a1 float64
			if step >= 5 {
				a1 = familyAngle[familyOrder[(fi+1)%len(familyOrder)]]
				if a1 < a0 {
					a1 += 360
				}
				h = a0 + (a1-a0)*(step-5)/10
			} else {
				a1 = familyAngle[familyOrder[(fi+len(familyOrder)-1)%len(familyOrder)]]
				if a1 > a0 {
					a1 -= 360
				}
				h = a0 + (a0-a1)*(step-5)/10
			}
			C = c.Chroma * 5.2
		}
	}
	a := C * math.Cos(h*math.Pi/180)
	b := C * math.Sin(h*math.Pi/180)
	r, g, bl := labToSRGB(L, a, b)
	return fmt.Sprintf("#%02x%02x%02x", r, g, bl)
}

func splitHue(h string) (float64, string) {
	i := 0
	for i < len(h) && (h[i] == '.' || (h[i] >= '0' && h[i] <= '9')) {
		i++
	}
	step, err := strconv.ParseFloat(h[:i], 64)
	if err != nil {
		step = 5
	}
	return step, h[i:]
}

func indexOf(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

func labToSRGB(L, a, b float64) (uint8, uint8, uint8) {
	fy := (L + 16) / 116
	fx := fy + a/500
	fz := fy - b/200
	inv := func(t float64) float64 {
		if t3 := t * t * t; t3 > 0.008856 {
			return t3
		}
		return (t - 16.0/116) / 7.787
	}
	X, Y, Z := 0.95047*inv(fx), 1.0*inv(fy), 1.08883*inv(fz)
	rl := 3.2406*X - 1.5372*Y - 0.4986*Z
	gl := -0.9689*X + 1.8758*Y + 0.0415*Z
	bl := 0.0557*X - 0.2040*Y + 1.0570*Z
	enc := func(v float64) uint8 {
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255))
	}
	return enc(rl), enc(gl), enc(bl)
}
