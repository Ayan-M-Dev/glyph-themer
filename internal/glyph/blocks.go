package glyph

import (
	"math"
	"sort"
)

type Block struct {
	ID      int    `json:"id"`
	Zone    int    `json:"zone"`
	StartMs int    `json:"startMs"`
	EndMs   int    `json:"endMs"`
	Level   int    `json:"level"`           // 1..4
	Span    int    `json:"span,omitempty"`  // zones Zone..Zone+Span-1 light together (0 = 1)
	Curve   string `json:"curve,omitempty"` // "" flat | fade | sweep | gauge
}

type Range struct {
	StartMs int `json:"startMs"`
	EndMs   int `json:"endMs"`
}

func p95(x []float64) float64 {
	s := append([]float64(nil), x...)
	sort.Float64s(s)
	if len(s) == 0 {
		return 0
	}
	return s[int(float64(len(s)-1)*0.95)]
}

// norm scales to 0..1 by the band's p95, but never below 25% of the loudest band's p95,
// so a quiet band (leakage/noise) stays dark instead of being stretched to full.
func norm(x []float64, ref float64) []float64 {
	d := math.Max(p95(x), 0.25*ref)
	out := make([]float64, len(x))
	if d <= 0 {
		return out
	}
	for i, v := range x {
		// 5% gate: leakage/noise stays dark
		out[i] = math.Min(1, math.Max(0, (v/d-0.05)/0.95))
	}
	return out
}

// release: instant attack, exponential decay, so lights feel punchy but not flickery.
func smooth(x []float64) []float64 {
	out := make([]float64, len(x))
	cur := 0.0
	for i, v := range x {
		cur = math.Max(v, cur*0.85)
		out[i] = cur
	}
	return out
}

// Generate maps each group's band to a VU-meter fill, quantised to 4 levels, as editable blocks.
func Generate(a Analysis, d Device) []Block { return GenerateWith(a, d, nil) }

// GenerateWith applies a per-band gain (default 1; 0 mutes that strip).
func GenerateWith(a Analysis, d Device, gain map[string]float64) []Block {
	ref := math.Max(p95(a.Bass), math.Max(p95(a.Mid), p95(a.High)))
	bands := map[string][]float64{"bass": smooth(norm(a.Bass, ref)), "mid": smooth(norm(a.Mid, ref)), "high": smooth(norm(a.High, ref))}
	var out []Block
	id := 1
	for _, g := range d.Groups {
		env := bands[g.Band]
		if gv, ok := gain[g.Band]; ok {
			env = scale(env, gv)
		}
		for j := 0; j < g.Count; j++ {
			run, start := 0, 0
			flush := func(end int) {
				// ponytail: drop <3-frame blips; make configurable if users want strobes
				if run > 0 && end-start >= 3 {
					out = append(out, Block{ID: id, Zone: g.Start + j, StartMs: start * 1000 / FPS, EndMs: end * 1000 / FPS, Level: run})
					id++
				}
				run = 0
			}
			for f, v := range env {
				frac := v*float64(g.Count) - float64(j)
				lvl := int(math.Ceil(math.Max(0, math.Min(1, frac)) * 4))
				if lvl != run {
					flush(f)
					run, start = lvl, f
				}
			}
			flush(len(env))
		}
	}
	return out
}

// Render produces frames (60fps) for the kept ranges, concatenated (cuts ripple).
func Render(blocks []Block, keep []Range, zones, leadMs int) [][]int {
	total := 0
	for _, r := range keep {
		total += r.EndMs - r.StartMs
	}
	const fr = 1000.0 / FPS
	n := int(math.Round(float64(total) / fr)) // frames follow the audio's exact length, cuts included
	frames := make([][]int, 0, n)
	ri, off := 0, 0 // current kept range and where it starts on the output timeline
	for j := 0; j < n; j++ {
		fs := float64(j) * fr
		for ri < len(keep)-1 && fs >= float64(off+keep[ri].EndMs-keep[ri].StartMs) {
			off += keep[ri].EndMs - keep[ri].StartMs
			ri++
		}
		r := keep[ri]
		lo := fs - float64(off) + float64(r.StartMs) + float64(leadMs) // the span of source time this frame shows
		hi := lo + fr
		row := make([]int, zones)
		for _, b := range blocks {
			if hi <= float64(b.StartMs) || lo >= float64(b.EndMs) {
				continue
			}
			t := int(math.Max(lo, float64(b.StartMs))) // a hit that lands inside a frame lights that frame at its peak
			for z := max(b.Zone, 0); z < min(b.Zone+max(b.Span, 1), zones); z++ {
				if v := int(b.levelAt(z, t)*1024 - 1); v > row[z] {
					row[z] = v
				}
			}
		}
		frames = append(frames, row)
	}
	return frames
}

func scale(x []float64, g float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = math.Min(1, math.Max(0, v*g))
	}
	return out
}

// BestWindow returns the start (ms) of the windowMs-long span with the most total energy.
func BestWindow(a Analysis, windowMs int) int {
	n := len(a.Bass)
	w := windowMs * FPS / 1000
	if w >= n {
		return 0
	}
	e := make([]float64, n)
	for i := range e {
		e[i] = math.Log1p(a.Bass[i] + a.Mid[i] + a.High[i])
	}
	sum, best, bestAt := 0.0, -1.0, 0
	for i := 0; i < n; i++ {
		sum += e[i]
		if i >= w {
			sum -= e[i-w]
		}
		if i >= w-1 && sum > best {
			best, bestAt = sum, i-w+1
		}
	}
	return bestAt * 1000 / FPS
}

// levelAt is the light level (0..4, fractional) of zone z at time t (ms) for this block.
// Keep in sync with levelAt in web/src/grid.ts.
func (b Block) levelAt(z, t int) float64 {
	span, i := max(b.Span, 1), z-b.Zone
	if i < 0 || i >= span || t < b.StartMs || t >= b.EndMs {
		return 0
	}
	u := float64(t-b.StartMs) / float64(b.EndMs-b.StartMs)
	l := float64(b.Level)
	switch b.Curve {
	case "fade":
		return l * (1 - u*u) // stays bright, then drops: the shape human-made tones use
	case "sweep": // zones light in index order over the first 35%, each then fades
		r := 0.0
		if span > 1 {
			r = 0.35 * float64(i) / float64(span-1)
		}
		if u < r {
			return 0
		}
		return l * math.Pow(1-(u-r)/(1-r), 2.5)
	case "gauge": // lit zones step down toward the end of the strip, never below 1
		n := int(math.Ceil(float64(span) * (1 - 0.75*u)))
		if i >= span-n {
			return l
		}
		return 0
	}
	return l
}
