package glyph

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const goodExt = `{"version":1,"analyzer":"test","durationMs":8000,"bpm":100,
"beats":[0,600,1200,1800,2400,3000,3600,4200],"downbeats":[0,2400],
"notes":[{"startMs":600,"endMs":900,"band":"bass","strength":0.9},{"startMs":1200,"endMs":2900,"band":"mid","strength":0.8}]}`

func TestParseExternalValidates(t *testing.T) {
	e, err := ParseExternal([]byte(goodExt))
	if err != nil || e.BPM != 100 || len(e.Notes) != 2 {
		t.Fatalf("%v %+v", err, e)
	}
	bad := map[string]string{
		"not json":    `{`,
		"bad band":    strings.Replace(goodExt, `"band":"bass"`, `"band":"drums"`, 1),
		"bad version": strings.Replace(goodExt, `"version":1`, `"version":9`, 1),
		"inverted":    strings.Replace(goodExt, `"endMs":900`, `"endMs":100`, 1),
		"strength":    strings.Replace(goodExt, `"strength":0.9`, `"strength":7`, 1),
		"bpm":         strings.Replace(goodExt, `"bpm":100`, `"bpm":900`, 1),
	}
	for name, js := range bad {
		if _, err := ParseExternal([]byte(js)); err == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
}

func TestUseExternalReplacesBeatsAndNotes(t *testing.T) {
	f := Extract(Analyze(clicks(129, 8), sr))
	e, _ := ParseExternal([]byte(goodExt))
	f.UseExternal(e)
	if f.BPM != 100 || len(f.Notes) != 2 || f.Notes[0].StartMs != 600 {
		t.Fatalf("%+v", f)
	}
	if !reflect.DeepEqual(f.Beats[:3], []int{0, 36, 72}) || !reflect.DeepEqual(f.Downbeats, []int{0, 144}) {
		t.Fatalf("beats are frames at 60fps: %v %v", f.Beats, f.Downbeats)
	}
	if f.Analyzer != "test" {
		t.Fatal("analyzer name should be kept")
	}
}

func TestScaleTempo(t *testing.T) {
	e, _ := ParseExternal([]byte(goodExt))
	f := Features{}
	f.UseExternal(e)
	half := f
	half.ScaleTempo(0.5)
	if half.BPM != 50 || !reflect.DeepEqual(half.Beats, []int{0, 72, 144, 216}) {
		t.Fatalf("half: %v %v", half.BPM, half.Beats)
	}
	dbl := f
	dbl.ScaleTempo(2)
	if dbl.BPM != 200 || len(dbl.Beats) != 15 || dbl.Beats[1] != 18 {
		t.Fatalf("double: %v %v", dbl.BPM, dbl.Beats)
	}
	same := f
	same.ScaleTempo(1)
	if !reflect.DeepEqual(same.Beats, f.Beats) {
		t.Fatal("1x must be a no-op")
	}
}

func TestComposerUsesExternalNotes(t *testing.T) {
	e, _ := ParseExternal([]byte(goodExt))
	a := Analyze(sine(440, 8), sr)
	bl := GenerateStyle(a, Phone3a, Params{Ext: e})
	var bass, mid int
	for _, b := range bl {
		switch {
		case b.Zone == 0 && b.StartMs == 600:
			bass++
		case b.Zone == 20 && b.StartMs == 1200 && b.EndMs-b.StartMs >= 1000:
			mid++
		}
	}
	if bass != 1 || mid != 1 {
		t.Fatalf("expected the two external notes to become a bass flash and a mid hold/gauge, got %+v", bl)
	}
}

func TestAccentSnapsToDownbeat(t *testing.T) {
	e, _ := ParseExternal([]byte(goodExt))
	f := Features{DurationMs: 8000, Sections: []Section{{0, 2300, 0.3, 0}, {2300, 8000, 0.9, 1}}}
	f.UseExternal(e)
	for _, b := range Compose(f, Phone3a, Params{}) {
		if b.Level == 4 && b.EndMs-b.StartMs == 700 && b.StartMs != 2400 {
			t.Fatalf("accent at %d should snap to the downbeat at 2400", b.StartMs)
		}
	}
}

func TestLongBassNoteRingsForItsLength(t *testing.T) {
	e, _ := ParseExternal([]byte(`{"version":1,"analyzer":"t","durationMs":8000,"bpm":100,"beats":[0,600],"downbeats":[0],
"notes":[{"startMs":1000,"endMs":2400,"band":"bass","strength":0.9},{"startMs":4000,"endMs":4100,"band":"bass","strength":0.9}]}`))
	long, short := 0, 0
	for _, b := range GenerateStyle(Analyze(sine(440, 8), sr), Phone3a, Params{Ext: e}) {
		if b.Zone != 0 {
			continue
		}
		switch b.StartMs {
		case 1000:
			long = b.EndMs - b.StartMs
		case 4000:
			short = b.EndMs - b.StartMs
		}
	}
	if long < 1200 || short > 500 {
		t.Fatalf("an 808 that rings 1.4s should light for about that long (got %dms), a click stays short (got %dms)", long, short)
	}
}

func TestDensityLowersTheBarForWeakHits(t *testing.T) {
	var ns []string
	for i := 0; i < 20; i++ { // hits from faint (0.05) to loud (0.95)
		s := 0.05 + 0.05*float64(i)
		ns = append(ns, fmt.Sprintf(`{"startMs":%d,"endMs":%d,"band":"bass","strength":%.2f}`, 1000+i*400, 1100+i*400, s))
	}
	e, err := ParseExternal([]byte(`{"version":1,"analyzer":"t","durationMs":10000,"bpm":100,"beats":[0,600,1200],"downbeats":[0],"notes":[` + strings.Join(ns, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	a := Analyze(sine(440, 10), sr)
	few := len(GenerateStyle(a, Phone3a, Params{Density: 0.5, Ext: e}))
	many := len(GenerateStyle(a, Phone3a, Params{Density: 2, Ext: e}))
	if many <= few {
		t.Fatalf("density 2 gave %d blocks, density 0.5 gave %d", many, few)
	}
}
