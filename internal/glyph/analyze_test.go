package glyph

import (
	"math"
	"testing"
)

const sr = 44100

func sine(freq, secs float64) []float32 {
	n := int(secs * sr)
	out := make([]float32, n)
	for i := range out {
		out[i] = float32(0.8 * math.Sin(2*math.Pi*freq*float64(i)/sr))
	}
	// 100ms fades: an abrupt start is a broadband click that would pollute every band
	for i := 0; i < sr/10 && i < n; i++ {
		g := float32(i) / (sr / 10)
		out[i] *= g
		out[n-1-i] *= g
	}
	return out
}

func mean(x []float64) float64 {
	s := 0.0
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}

func TestBassToneLandsInBassBand(t *testing.T) {
	a := Analyze(sine(80, 1), sr)
	if mean(a.Bass) < 10*mean(a.High) {
		t.Fatalf("bass %v should dominate high %v", mean(a.Bass), mean(a.High))
	}
}

func TestHighToneLandsInHighBand(t *testing.T) {
	a := Analyze(sine(6000, 1), sr)
	if mean(a.High) < 10*mean(a.Bass) {
		t.Fatalf("high %v should dominate bass %v", mean(a.High), mean(a.Bass))
	}
}

func TestFrameRateIs60fps(t *testing.T) {
	a := Analyze(sine(80, 2), sr)
	if len(a.Bass) < 118 || len(a.Bass) > 121 {
		t.Fatalf("want ~120 frames for 2s, got %d", len(a.Bass))
	}
	if a.DurationMs < 1990 || a.DurationMs > 2010 {
		t.Fatalf("duration %d", a.DurationMs)
	}
}

func clicks(bpm float64, secs float64) []float32 {
	out := make([]float32, int(secs*sr))
	step := int(60 / bpm * sr)
	for p := 0; p < len(out); p += step {
		for i := 0; i < 600 && p+i < len(out); i++ {
			out[p+i] = float32(0.9 * math.Sin(2*math.Pi*100*float64(i)/sr) * math.Exp(-float64(i)/150))
		}
	}
	return out
}

func TestBPMOfClickTrack(t *testing.T) {
	for _, bpm := range []float64{100, 120, 140} {
		a := Analyze(clicks(bpm, 12), sr)
		if math.Abs(a.BPM-bpm) > 3 {
			t.Errorf("want %v got %v", bpm, a.BPM)
		}
	}
}
