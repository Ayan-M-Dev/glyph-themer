package glyph

import (
	"encoding/json"
	"errors"
	"sort"
)

// External is what the stem/beat analyzer (analyzer/analyze.py) hands us: a better source of
// beats, downbeats and per-instrument notes than the built-in FFT bands.
type External struct {
	Version    int       `json:"version"`
	Analyzer   string    `json:"analyzer"`
	DurationMs int       `json:"durationMs"`
	BPM        float64   `json:"bpm"`
	Beats      []int     `json:"beats"`     // ms
	Downbeats  []int     `json:"downbeats"` // ms
	Notes      []ExtNote `json:"notes"`
}

type ExtNote struct {
	StartMs  int     `json:"startMs"`
	EndMs    int     `json:"endMs"`
	Band     string  `json:"band"`
	Strength float64 `json:"strength"`
}

// ParseExternal validates analyzer output; it is a trust boundary (a file written by another process).
func ParseExternal(b []byte) (*External, error) {
	var e External
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	if e.Version != 1 || e.BPM < 20 || e.BPM > 400 || len(e.Beats) > 20000 || len(e.Downbeats) > 20000 || len(e.Notes) > 60000 {
		return nil, errors.New("unsupported analyzer output")
	}
	for _, n := range e.Notes {
		if (n.Band != "bass" && n.Band != "mid" && n.Band != "high") || n.StartMs < 0 || n.EndMs <= n.StartMs || n.Strength < 0 || n.Strength > 1 {
			return nil, errors.New("invalid note")
		}
	}
	sort.Ints(e.Beats)
	sort.Ints(e.Downbeats)
	sort.Slice(e.Notes, func(i, j int) bool { return e.Notes[i].StartMs < e.Notes[j].StartMs })
	return &e, nil
}

func msToFrames(ms []int) []int {
	out := make([]int, len(ms))
	for i, v := range ms {
		out[i] = v * FPS / 1000
	}
	return out
}

// UseExternal swaps in the analyzer's tempo, beats and notes. Sections stay ours.
func (f *Features) UseExternal(e *External) {
	f.Analyzer, f.BPM = e.Analyzer, e.BPM
	f.Beats, f.Downbeats = msToFrames(e.Beats), msToFrames(e.Downbeats)
	f.Notes = make([]Note, len(e.Notes))
	for i, n := range e.Notes {
		f.Notes[i] = Note{n.StartMs, n.EndMs, n.Band, n.Strength}
	}
}

// ScaleTempo corrects an octave error: 0.5 keeps every other beat (aligned to the first downbeat), 2 adds the midpoints.
func (f *Features) ScaleTempo(k float64) {
	switch k {
	case 0.5:
		i0 := 0
		if len(f.Downbeats) > 0 {
			for i, b := range f.Beats {
				if abs(b-f.Downbeats[0]) < abs(f.Beats[i0]-f.Downbeats[0]) {
					i0 = i
				}
			}
		}
		var out []int
		for i, b := range f.Beats {
			if (i-i0)%2 == 0 {
				out = append(out, b)
			}
		}
		f.Beats = out
	case 2:
		var out []int
		for i, b := range f.Beats {
			out = append(out, b)
			if i+1 < len(f.Beats) {
				out = append(out, (b+f.Beats[i+1])/2)
			}
		}
		f.Beats = out
	default:
		return
	}
	f.BPM *= k
}

// View is the song structure as the UI draws it.
type View struct {
	Analyzer  string    `json:"analyzer"`
	BPM       float64   `json:"bpm"`
	Beats     []int     `json:"beats"`     // ms
	Downbeats []int     `json:"downbeats"` // ms
	Sections  []Section `json:"sections"`
}

func (f Features) View() View {
	toMs := func(fr []int) []int {
		out := make([]int, len(fr))
		for i, v := range fr {
			out[i] = ms(v)
		}
		return out
	}
	an := f.Analyzer
	if an == "" {
		an = "builtin"
	}
	return View{an, f.BPM, toMs(f.Beats), toMs(f.Downbeats), f.Sections}
}
