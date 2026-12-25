package glyph

import (
	"math/rand"
	"testing"
)

// Whatever audio arrives, every generated block must be drawable and exportable.
func TestGenerateSurvivesDegenerateAudio(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	noise := make([]float32, 8*sr)
	for i := range noise {
		noise[i] = float32(rng.Float64()*2 - 1)
	}
	dc := make([]float32, 5*sr)
	for i := range dc {
		dc[i] = 0.5
	}
	cases := map[string][]float32{
		"empty": nil, "one sample": {0.3}, "50ms": sine(440, 0.05), "300ms": sine(440, 0.3), "1s": sine(440, 1),
		"silence": make([]float32, 6*sr), "noise": noise, "dc": dc, "clicks 40bpm": clicks(40, 20), "clicks 300bpm": clicks(300, 10),
	}
	for name, pcm := range cases {
		for _, style := range []string{"", "flash", "meter"} {
			for _, d := range Devices {
				a := Analyze(pcm, sr)
				for _, b := range GenerateStyle(a, d, Params{Style: style}) {
					bad := b.EndMs <= b.StartMs || b.StartMs < 0 || b.Level < 1 || b.Level > 4 || b.Zone < 0 || b.Zone+max(b.Span, 1) > d.Zones
					if bad || b.EndMs > a.DurationMs+2000 {
						t.Fatalf("%s/%q/%s: bad block %+v (duration %dms)", name, style, d.ID, b, a.DurationMs)
					}
				}
			}
		}
	}
}

func TestExtractNeverReturnsNaNOrUnsorted(t *testing.T) {
	f := Extract(Analyze(clicks(100, 30), sr))
	for i := 1; i < len(f.Sections); i++ {
		if f.Sections[i].StartMs != f.Sections[i-1].EndMs && f.Sections[i].StartMs < f.Sections[i-1].EndMs {
			t.Fatalf("overlapping sections %+v", f.Sections)
		}
	}
	for _, s := range f.Sections {
		if s.Energy != s.Energy || s.Energy < 0 || s.Energy > 1 {
			t.Fatalf("energy %v", s.Energy)
		}
	}
}
