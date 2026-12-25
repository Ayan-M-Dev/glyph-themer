package glyph

import (
	"math"
	"sort"
)

// Params selects how lights are generated. Style "" / "composed" = composer, "flash" = per-hit reactive, "meter" = VU fill.
type Params struct {
	Style      string
	Sens       float64   // 0..1 hit sensitivity (default 0.5)
	Density    float64   // composer event budget multiplier (default 1)
	Ext        *External // analyzer output, nil = built-in analysis only
	TempoScale float64   // 0.5 / 2 fixes a half- or double-time beat grid
	Gains      map[string]float64
}

type Hit struct {
	Frame    int
	Strength float64 // 0..1
}

// DetectHits finds onsets in a band's flux: local peaks above an adaptive median threshold
// (same idea as the glyp auto-composer). env (0..1 loudness) gates out silence/noise.
func DetectHits(flux, env []float64, sens float64, minGap int) []Hit {
	// absolute floor: a band with no real onsets must not get its noise stretched to full scale
	d := math.Max(p95(flux), 0.5)
	n := len(flux)
	x := make([]float64, n)
	for i, v := range flux {
		x[i] = v / d
	}
	var hits []Hit
	last := -minGap
	win := make([]float64, 0, 31)
	for f := 0; f < n; f++ {
		if x[f] <= 0 || env[f] < 0.05 || f-last < minGap {
			continue
		}
		peak := true
		for k := max(0, f-3); k <= min(n-1, f+3); k++ {
			if x[k] > x[f] || (x[k] == x[f] && k < f) {
				peak = false
				break
			}
		}
		if !peak {
			continue
		}
		win = win[:0]
		for k := max(0, f-15); k <= min(n-1, f+15); k++ {
			win = append(win, x[k])
		}
		sort.Float64s(win)
		if x[f] > win[len(win)/2]*(2.2-1.1*sens)+(0.12-0.10*sens) {
			hits = append(hits, Hit{f, math.Min(1, x[f])})
			last = f
		}
	}
	return hits
}

// frames per decay step: bass rings longest, highs are quick sparks
var step = map[string]int{"bass": 4, "mid": 3, "high": 2}

// GenerateStyle builds blocks. Flash style: each hit lights a whole strip at once
// (one block per decay step, Span = strip size), then fades 4→1 until the next hit.
func GenerateStyle(a Analysis, d Device, p Params) []Block {
	return GenerateFrom(a, Prepare(a, p), d, p)
}

// Prepare builds the song structure for a: built-in features, overridden by the analyzer when present.
func Prepare(a Analysis, p Params) Features {
	f := Extract(a)
	if p.Ext != nil {
		f.UseExternal(p.Ext)
	}
	f.ScaleTempo(p.TempoScale)
	return f
}

// GenerateFrom is GenerateStyle with the features already prepared.
func GenerateFrom(a Analysis, f Features, d Device, p Params) []Block {
	switch p.Style {
	case "meter":
		return GenerateWith(a, d, p.Gains)
	case "flash":
	default:
		return Compose(f, d, p)
	}
	if p.Sens == 0 {
		p.Sens = 0.5
	}
	ref := math.Max(p95(a.Bass), math.Max(p95(a.Mid), p95(a.High)))
	env := map[string][]float64{"bass": norm(a.Bass, ref), "mid": norm(a.Mid, ref), "high": norm(a.High, ref)}
	flux := map[string][]float64{"bass": a.BassFlux, "mid": a.MidFlux, "high": a.HighFlux}
	byBand := map[string][]Group{}
	for _, g := range d.Groups {
		byBand[g.Band] = append(byBand[g.Band], g)
	}
	n := len(a.Bass)
	var out []Block
	id := 1
	for _, band := range []string{"bass", "mid", "high"} {
		gs := byBand[band]
		gain, ok := p.Gains[band]
		if !ok {
			gain = 1
		}
		if len(gs) == 0 || gain <= 0 {
			continue
		}
		gap := 6
		if band == "high" {
			gap = 4
		}
		hits := DetectHits(flux[band], env[band], p.Sens, gap)
		// sibling strips on one band take turns; each strip keeps its own hit list
		per := make([][]Hit, len(gs))
		for i, h := range hits {
			per[i%len(gs)] = append(per[i%len(gs)], h)
		}
		for gi, g := range gs {
			lvl := make([]int, n)
			for i, h := range per[gi] {
				end := n
				if i+1 < len(per[gi]) {
					end = per[gi][i+1].Frame
				}
				l0 := int(math.Ceil(4 * math.Min(1, (0.5+0.5*h.Strength)*gain)))
				for f := h.Frame; f < end; f++ {
					if l := l0 - (f-h.Frame)/step[band]; l >= 1 {
						lvl[f] = l
					} else {
						break
					}
				}
			}
			run, start := 0, 0
			flush := func(e int) {
				if run > 0 {
					out = append(out, Block{ID: id, Zone: g.Start, Span: g.Count, StartMs: start * 1000 / FPS, EndMs: e * 1000 / FPS, Level: run})
					id++
				}
			}
			for f, l := range lvl {
				if l != run {
					flush(f)
					run, start = l, f
				}
			}
			flush(n)
		}
	}
	return out
}
