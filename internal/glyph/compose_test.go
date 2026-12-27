package glyph

import (
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// accented click train: every 4th click is loud, the rest half as loud
func accented(bpm, secs float64, firstLoud int) []float32 {
	out := make([]float32, int(secs*sr))
	step := int(60 / bpm * sr)
	for k, p := 0, 0; p < len(out); k, p = k+1, p+step {
		amp := 0.45
		if k%4 == firstLoud {
			amp = 0.9
		}
		for i := 0; i < 600 && p+i < len(out); i++ {
			out[p+i] = float32(amp * math.Sin(2*math.Pi*100*float64(i)/sr) * math.Exp(-float64(i)/150))
		}
	}
	return out
}

// quiet 440Hz then loud 440Hz: two sections
func quietThenLoud(each float64) []float32 {
	q, l := sine(440, each), sine(440, each)
	for i := range q {
		q[i] *= 0.08
	}
	return append(q, l...)
}

func TestBeatsOnClickTrack(t *testing.T) {
	f := Extract(Analyze(clicks(120, 12), sr))
	if len(f.Beats) < 20 || len(f.Beats) > 26 {
		t.Fatalf("want ~24 beats, got %d", len(f.Beats))
	}
	for i := 2; i < len(f.Beats); i++ {
		if g := f.Beats[i] - f.Beats[i-1]; g < 28 || g > 32 {
			t.Fatalf("beat gap %d frames at %d", g, i)
		}
	}
}

func TestDownbeatsFollowTheAccent(t *testing.T) {
	for _, first := range []int{0, 2} {
		f := Extract(Analyze(accented(120, 16, first), sr))
		if len(f.Downbeats) < 3 {
			t.Fatalf("downbeats: %v", f.Downbeats)
		}
		// every downbeat should sit within 3 frames of a loud click: loud clicks at (first+4k)*30 frames
		for _, d := range f.Downbeats {
			ph := (((d+3)/30)%4 - first + 4) % 4 // +3: the analysis window leads the click by a frame or two
			if ph != 0 {
				t.Fatalf("first=%d downbeat at frame %d is not on the accent", first, d)
			}
		}
	}
}

func TestSectionsSplitQuietFromLoud(t *testing.T) {
	f := Extract(Analyze(quietThenLoud(14), sr))
	if len(f.Sections) != 2 {
		t.Fatalf("want 2 sections, got %+v", f.Sections)
	}
	if b := f.Sections[0].EndMs; b < 11000 || b > 17000 {
		t.Fatalf("boundary at %dms", b)
	}
	if f.Sections[0].Energy >= f.Sections[1].Energy {
		t.Fatalf("energy should rise: %+v", f.Sections)
	}
}

func TestNotesTellHitsFromSustained(t *testing.T) {
	short := Extract(Analyze(clicks(120, 6), sr))
	for _, n := range short.Notes {
		if n.EndMs-n.StartMs > 500 {
			t.Fatalf("a click is not a sustained note: %+v", n)
		}
	}
	long := Extract(Analyze(sine(440, 4), sr))
	best := 0
	for _, n := range long.Notes {
		if n.Band == "mid" && n.EndMs-n.StartMs > best {
			best = n.EndMs - n.StartMs
		}
	}
	if best < 1500 {
		t.Fatalf("held mid note should be long, got %dms", best)
	}
}

func starts(bl []Block, g Group) []int {
	var s []int
	for _, b := range bl {
		if b.Zone == g.Start && b.Span == g.Count {
			s = append(s, b.StartMs)
		}
	}
	return s
}

func TestComposedIsSparseAndRateLimited(t *testing.T) {
	a := Analyze(accented(130, 20, 0), sr)
	bl := GenerateStyle(a, Phone3a, Params{})
	reactive := GenerateStyle(a, Phone3a, Params{Style: "flash"})
	if len(bl) == 0 || len(bl) >= len(reactive) {
		t.Fatalf("composed %d blocks vs reactive %d", len(bl), len(reactive))
	}
	for _, g := range Phone3a.Groups {
		s := starts(bl, g)
		for i := 1; i < len(s); i++ {
			if s[i]-s[i-1] < 150 {
				t.Fatalf("%s: events %dms apart (flash-rate cap)", g.Name, s[i]-s[i-1])
			}
		}
	}
	dark := 0
	f := Render(bl, []Range{{0, 20000}}, 36, 0)
	for _, r := range f {
		lit := false
		for _, v := range r {
			lit = lit || v > 0
		}
		if !lit {
			dark++
		}
	}
	if frac := float64(dark) / float64(len(f)); frac < 0.05 { // a kick every 460 ms is a worst case; real songs sit at 10-15% dark
		t.Fatalf("composed lights need rests, dark fraction %.2f", frac)
	}
}

func TestSustainedNoteBecomesAHold(t *testing.T) {
	bl := GenerateStyle(Analyze(sine(440, 4), sr), Phone3a, Params{})
	for _, b := range bl {
		if b.Zone == 20 && b.EndMs-b.StartMs >= 1000 && (b.Curve == "" || b.Curve == "gauge") {
			return
		}
	}
	t.Fatalf("expected a hold or gauge on the mid strip, got %+v", bl)
}

func TestSectionChangeGetsAnAccent(t *testing.T) {
	bl := GenerateStyle(Analyze(quietThenLoud(14), sr), Phone3a, Params{})
	for _, g := range Phone3a.Groups {
		ok := false
		for _, b := range bl {
			if b.Zone == g.Start && b.Span == g.Count && b.Level == 4 && b.StartMs > 11000 && b.StartMs < 17000 {
				ok = true
			}
		}
		if !ok {
			t.Fatalf("strip %s has no accent at the section change", g.Name)
		}
	}
}

func TestMutedBandStaysDark(t *testing.T) {
	a := Analyze(accented(130, 12, 0), sr)
	for _, b := range GenerateStyle(a, Phone3a, Params{Gains: map[string]float64{"bass": 0}}) {
		if b.Zone == 0 {
			t.Fatalf("bass is muted but %+v lights it", b)
		}
	}
}

func TestCurvesShapeTheLight(t *testing.T) {
	at := func(b Block, z, t int) float64 { return b.levelAt(z, t) }
	fade := Block{Zone: 0, Span: 1, StartMs: 0, EndMs: 400, Level: 4, Curve: "fade"}
	if !(at(fade, 0, 0) == 4 && at(fade, 0, 100) > at(fade, 0, 200) && at(fade, 0, 200) > at(fade, 0, 399)) {
		t.Fatal("fade must start at peak and fall smoothly")
	}
	sw := Block{Zone: 0, Span: 10, StartMs: 0, EndMs: 400, Level: 4, Curve: "sweep"}
	if at(sw, 0, 5) == 0 || at(sw, 9, 5) != 0 || at(sw, 9, 160) == 0 {
		t.Fatal("sweep must reach later zones later")
	}
	gg := Block{Zone: 0, Span: 8, StartMs: 0, EndMs: 800, Level: 4, Curve: "gauge"}
	count := func(t int) (n int) {
		for z := 0; z < 8; z++ {
			if at(gg, z, t) > 0 {
				n++
			}
		}
		return
	}
	if count(0) != 8 || count(799) >= count(400) || count(799) < 1 {
		t.Fatalf("gauge should step down but keep some lit: %d %d %d", count(0), count(400), count(799))
	}
	if got := Render([]Block{fade}, []Range{{0, 100}}, 1, 0)[0][0]; got != 4095 {
		t.Fatalf("peak frame %d", got)
	}
	if !reflect.DeepEqual(Render([]Block{{Zone: 0, Span: 1, StartMs: 0, EndMs: 100, Level: 2}}, []Range{{0, 17}}, 1, 0), [][]int{{2047}}) {
		t.Fatal("flat blocks keep their old values")
	}
}

// ---- tight sync: every hit lights, weak ones dimmer ----

func extWith(t *testing.T, notes string) *External {
	e, err := ParseExternal([]byte(`{"version":1,"analyzer":"t","durationMs":10000,"bpm":100,"beats":[0,600,1200],"downbeats":[0],"notes":[` + notes + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func lightAt(bl []Block, g Group, t int) (Block, bool) {
	for _, b := range bl {
		if b.Zone == g.Start && b.Span == g.Count && abs(b.StartMs-t) <= 30 {
			return b, true
		}
	}
	return Block{}, false
}

func TestEveryAudibleHitGetsALight(t *testing.T) {
	var ns []string
	for i := 0; i < 16; i++ { // a kick every 310 ms (eighth notes at ~97 BPM), alternating strong and medium
		s := "0.9"
		if i%2 == 1 {
			s = "0.5"
		}
		ns = append(ns, `{"startMs":`+itoa(1000+i*310)+`,"endMs":`+itoa(1100+i*310)+`,"band":"bass","strength":`+s+`}`)
	}
	bl := GenerateStyle(Analyze(sine(440, 10), sr), Phone3a, Params{Ext: extWith(t, join(ns))})
	for i := 0; i < 16; i++ {
		lit := false
		for _, g := range Phone3a.Groups {
			_, ok := lightAt(bl, g, 1000+i*310)
			lit = lit || ok
		}
		if !lit {
			t.Fatalf("kick %d at %dms got no light: %+v", i, 1000+i*310, bl)
		}
	}
}

func TestWeakHitsAreDimmerNotDropped(t *testing.T) {
	bl := GenerateStyle(Analyze(sine(440, 10), sr), Phone3a, Params{Ext: extWith(t, `{"startMs":1000,"endMs":1100,"band":"bass","strength":0.95},{"startMs":3000,"endMs":3100,"band":"bass","strength":0.3}`)})
	strong, ok1 := lightAt(bl, Phone3a.Groups[0], 1000)
	weak, ok2 := lightAt(bl, Phone3a.Groups[0], 3000)
	if !ok1 || !ok2 || weak.Level >= strong.Level || weak.Level < 1 {
		t.Fatalf("strong %+v weak %+v", strong, weak)
	}
}

func TestFlashRateStaysSafe(t *testing.T) {
	var ns []string
	for i := 0; i < 40; i++ { // a roll: a hit every 60 ms
		ns = append(ns, `{"startMs":`+itoa(1000+i*60)+`,"endMs":`+itoa(1050+i*60)+`,"band":"high","strength":0.9}`)
	}
	bl := GenerateStyle(Analyze(sine(440, 10), sr), Phone3a, Params{Ext: extWith(t, join(ns))})
	total := 0
	for _, g := range Phone3a.Groups {
		s := starts(bl, g)
		total += len(s)
		for i := 1; i < len(s); i++ {
			if s[i]-s[i-1] < 150 {
				t.Fatalf("flashes %dms apart: too fast", s[i]-s[i-1])
			}
		}
	}
	if total < 5 {
		t.Fatalf("a roll should still flicker: %d", total)
	}
}

func itoa(n int) string      { return strconv.Itoa(n) }
func join(s []string) string { return strings.Join(s, ",") }

func stripsLit(bl []Block, at int) (n int) {
	for _, g := range Phone3a.Groups {
		for _, b := range bl {
			if b.Zone == g.Start && b.Span == g.Count && b.StartMs >= at && b.StartMs <= at+140 {
				n++
				break
			}
		}
	}
	return
}

func TestStrongDownbeatHitFillsAllThreeStrips(t *testing.T) {
	e := extWith(t, `{"startMs":1000,"endMs":1100,"band":"bass","strength":0.95},{"startMs":1000,"endMs":1100,"band":"mid","strength":0.9},{"startMs":1000,"endMs":1100,"band":"high","strength":0.9}`)
	e.Downbeats = []int{1000}
	bl := GenerateStyle(Analyze(sine(440, 10), sr), Phone3a, Params{Ext: e})
	if n := stripsLit(bl, 1000); n != 3 {
		t.Fatalf("a hit with every band sounding should use every strip, lit %d: %+v", n, bl)
	}
	first := 1 << 30
	for _, b := range bl {
		first = min(first, b.StartMs)
	}
	if first != 1000 {
		t.Fatalf("the first strip must fire exactly on the hit, got %d", first)
	}
}

func TestSoftHitUsesOneStrip(t *testing.T) {
	bl := GenerateStyle(Analyze(sine(440, 10), sr), Phone3a, Params{Ext: extWith(t, `{"startMs":1000,"endMs":1100,"band":"bass","strength":0.3}`)})
	if n := stripsLit(bl, 1000); n != 1 {
		t.Fatalf("a soft hit should light one strip, lit %d: %+v", n, bl)
	}
}

func TestRunOfBassHitsTravelsAcrossStrips(t *testing.T) {
	var ns []string
	for i := 0; i < 12; i++ {
		ns = append(ns, `{"startMs":`+itoa(1000+i*260)+`,"endMs":`+itoa(1080+i*260)+`,"band":"bass","strength":0.6}`)
	}
	bl := GenerateStyle(Analyze(sine(440, 10), sr), Phone3a, Params{Ext: extWith(t, join(ns))})
	used := 0
	for _, g := range Phone3a.Groups {
		if len(starts(bl, g)) > 0 {
			used++
		}
	}
	if used != 3 {
		t.Fatalf("bass run should chase across all three strips, used %d: %+v", used, bl)
	}
}

// ---- v3: groove skeleton, turn-taking, bright flashes (from comparing with human-made tones) ----

// extBars is a 4/4 grid at 100 BPM: a beat every 600 ms, a bar every 2400 ms, 16th slot = 150 ms.
func extBars(t *testing.T, notes string) *External {
	var bt, db []string
	for i := 0; i < 32; i++ {
		bt = append(bt, itoa(i*600))
		if i%4 == 0 {
			db = append(db, itoa(i*600))
		}
	}
	e, err := ParseExternal([]byte(`{"version":1,"analyzer":"t","durationMs":19000,"bpm":100,"beats":[` + join(bt) + `],"downbeats":[` + join(db) + `],"notes":[` + notes + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func note(band string, at int, s string) string {
	return `{"startMs":` + itoa(at) + `,"endMs":` + itoa(at+90) + `,"band":"` + band + `","strength":` + s + `}`
}

func TestFlashStaysBrightLikeAHumanTone(t *testing.T) {
	b := Block{Zone: 0, Span: 1, StartMs: 0, EndMs: 400, Level: 4, Curve: "fade"}
	if b.levelAt(0, 100) < 3.6 || b.levelAt(0, 200) < 2.8 { // human tones: ~0.9 at 25% of the flash, ~0.75 at half
		t.Fatalf("flash dies too fast: %.2f %.2f", b.levelAt(0, 100), b.levelAt(0, 200))
	}
}

func TestGrooveSkeletonLightsAndOffGridNoiseDoesNot(t *testing.T) {
	var ns []string
	for bar := 0; bar < 8; bar++ { // a kick on slots 0 and 6 of every bar...
		ns = append(ns, note("bass", bar*2400, "0.6"), note("bass", bar*2400+900, "0.6"))
	}
	ns = append(ns, note("bass", 3*2400+1650, "0.3")) // ...and one faint stray hit off the pattern
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, join(ns))})
	for _, b := range bl {
		if b.StartMs == 3*2400+1650 {
			t.Fatalf("a one-off faint hit off the groove should not flash: %+v", b)
		}
	}
	hits := 0
	for bar := 0; bar < 8; bar++ {
		if stripsLit(bl, bar*2400+900) >= 1 {
			hits++
		}
	}
	if hits < 8 {
		t.Fatalf("the recurring groove hit must light every bar, got %d/8", hits)
	}
}

func TestMostEventsUseOneStripAndAllThreeIsRare(t *testing.T) {
	var ns []string
	for bar := 0; bar < 8; bar++ {
		o := bar * 2400
		ns = append(ns, note("bass", o, "0.9"), note("bass", o+900, "0.7"), note("bass", o+1500, "0.6"),
			note("high", o+600, "0.8"), note("high", o+1800, "0.8"), note("mid", o+300, "0.6"), note("mid", o+1200, "0.6"))
	}
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, join(ns))})
	sort.Slice(bl, func(i, j int) bool { return bl[i].StartMs < bl[j].StartMs })
	var ev []map[int]bool
	last := -1000
	for _, b := range bl {
		if b.StartMs-last > 60 {
			ev = append(ev, map[int]bool{})
		}
		last = b.StartMs
		ev[len(ev)-1][b.Zone] = true
	}
	one, three := 0, 0
	for _, e := range ev {
		switch len(e) {
		case 1:
			one++
		case 3:
			three++
		}
	}
	if float64(one) < 0.6*float64(len(ev)) || float64(three) > 0.2*float64(len(ev)) {
		t.Fatalf("of %d events %d use one strip and %d use all three", len(ev), one, three)
	}
}

func TestPhraseStartIsAnAllStripAccentTogether(t *testing.T) {
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, note("bass", 4*2400, "0.95"))}) // bar 4 = start of the 2nd phrase
	var zs []int
	for _, b := range bl {
		if b.StartMs == 4*2400 {
			zs = append(zs, b.Zone)
		}
	}
	if len(zs) != 3 {
		t.Fatalf("the phrase downbeat should fire all strips at the same instant: %+v", bl)
	}
}

func TestTwoLoudCoincidentHitsBothLight(t *testing.T) {
	var ns []string
	for bar := 1; bar < 4; bar++ { // kick and snare both at full force on the same instant
		at := bar*2400 + 900
		ns = append(ns, note("bass", at, "0.95"), note("high", at+10, "0.95"))
	}
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, join(ns))})
	for bar := 1; bar < 4; bar++ {
		if n := stripsLit(bl, bar*2400+900-10); n < 2 {
			t.Fatalf("bar %d: two equally loud hits should both light, got %d strips: %+v", bar, n, bl)
		}
	}
}

func TestTheLoudestHitStaysOnItsHomeStripWhileOthersRotate(t *testing.T) {
	bar := 3 * 2400 // bar 3 of a phrase bounces; the backbeat crack must still land on the high strip
	ns := join([]string{note("high", bar+300, "0.5"), note("high", bar+900, "1.0"), note("high", bar+1500, "0.5")})
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, ns)})
	for _, b := range bl {
		if b.StartMs == bar+900 && b.Zone != Phone3a.Groups[2].Start {
			t.Fatalf("the loudest high hit moved to zone %d", b.Zone)
		}
	}
}

func TestHeldBassNoteLightsEvenOffTheGroove(t *testing.T) {
	var ns []string
	for b := 0; b < 6; b++ {
		ns = append(ns, note("bass", b*2400, "0.8"))
	}
	ns = append(ns, `{"startMs":6100,"endMs":6900,"band":"bass","strength":0.5}`) // a held 808 off the pattern
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, join(ns))})
	for _, b := range bl {
		if b.StartMs == 6100 {
			return
		}
	}
	t.Fatalf("held note ignored: %+v", bl)
}

func TestLoudPairIncludesTheHomeStrip(t *testing.T) {
	bar := 3 * 2400 // bounce bar; a strong hit on the beat becomes a pair, and the pair must contain its home strip
	ns := join([]string{note("high", bar+300, "0.4"), note("high", bar+600, "1.0"), note("high", bar+1500, "0.4")})
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, ns)})
	home := false
	for _, b := range bl {
		home = home || b.StartMs == bar+600 && b.Zone == Phone3a.Groups[2].Start
	}
	if !home {
		t.Fatalf("pair left home: %+v", bl)
	}
}

func TestHeldNotesAreAsBrightAsFlashes(t *testing.T) {
	e := extWith(t, `{"startMs":1000,"endMs":2200,"band":"mid","strength":0.45}`)
	for _, b := range GenerateStyle(Analyze(sine(440, 10), sr), Phone3a, Params{Ext: e}) {
		if b.Zone == 20 && b.Level < 4 {
			t.Fatalf("a held note at level %d looks dim next to the flashes: %+v", b.Level, b)
		}
	}
}

// ---- v4: the bands that sound together decide how many strips light, and in which order ----

// scene: quiet single-band hits as background, plus a few chosen events
func scene(t *testing.T, extra ...string) []Block {
	var ns []string
	for bar := 1; bar < 8; bar++ {
		if bar%4 != 0 {
			ns = append(ns, note("bass", bar*2400+450, []string{"0.35", "0.4", "0.45", "0.5", "0.55", "0.6", "0.65"}[bar-1]))
		}
	}
	return GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, join(append(ns, extra...)))})
}

func startsNear(bl []Block, at int) (zones, starts []int) {
	for _, b := range bl {
		if b.StartMs >= at && b.StartMs <= at+140 {
			zones, starts = append(zones, b.Zone), append(starts, b.StartMs)
		}
	}
	return
}

func TestFullBandHitIsAOneTwoThreeWave(t *testing.T) {
	at := 2*2400 + 900
	bl := scene(t, note("bass", at, "0.9"), note("mid", at, "0.8"), note("high", at, "0.8"))
	z, s := startsNear(bl, at)
	if len(z) != 3 || s[0] != at {
		t.Fatalf("all three bands sounding: want 3 strips, first on the hit; got zones %v starts %v", z, s)
	}
	sort.Ints(s)
	if s[1] == s[0] || s[2] == s[1] || s[2]-s[0] > 130 {
		t.Fatalf("it should read as a quick one-two-three, not a slam: %v", s)
	}
}

func TestWaveStartsOnTheLoudestBand(t *testing.T) {
	at := 3*2400 + 900
	bl := scene(t, note("high", at, "0.95"), note("bass", at, "0.6"), note("mid", at, "0.6"))
	z, s := startsNear(bl, at)
	first := -1
	for i := range z {
		if s[i] == at {
			first = z[i]
		}
	}
	if len(z) != 3 || first != Phone3a.Groups[2].Start {
		t.Fatalf("the high band is loudest so the wave starts on strip B: zones %v starts %v", z, s)
	}
}

func TestTwoBandsLightTheirTwoStripsTogether(t *testing.T) {
	at := 2*2400 + 900
	bl := scene(t, note("bass", at, "0.9"), note("high", at, "0.85"))
	z, s := startsNear(bl, at)
	sort.Ints(z)
	if len(z) != 2 || z[0] != 0 || z[1] != Phone3a.Groups[2].Start || s[0] != s[1] {
		t.Fatalf("bass+high should light C and B on the same frame: zones %v starts %v", z, s)
	}
}

func TestOneBandHitLightsOneStrip(t *testing.T) {
	bl := scene(t)
	if n := stripsLit(bl, 2*2400+450); n != 1 {
		t.Fatalf("a lone bass hit should light one strip, lit %d: %+v", n, bl)
	}
}

func TestBigEventsAreBrighterThanSmallOnes(t *testing.T) {
	at := 2*2400 + 900
	bl := scene(t, note("bass", at, "0.9"), note("mid", at, "0.8"), note("high", at, "0.8"))
	big, small := 0, 5
	for _, b := range bl {
		if b.StartMs >= at && b.StartMs <= at+140 {
			big = max(big, b.Level)
		}
		if b.StartMs == 1*2400+450 {
			small = b.Level
		}
	}
	if big != 4 || small >= 4 {
		t.Fatalf("accents must pop: big %d small %d", big, small)
	}
}

func TestLoudnessCurveFollowsTheAudio(t *testing.T) {
	f := Extract(Analyze(quietThenLoud(10), sr))
	if len(f.Loud) < 1100 {
		t.Fatalf("one value per frame expected, got %d", len(f.Loud))
	}
	q, l := f.Loud[5*FPS], f.Loud[15*FPS]
	if !(q < 0.3 && l > 0.7) {
		t.Fatalf("quiet half %.2f, loud half %.2f", q, l)
	}
	for _, v := range f.Loud {
		if v < 0 || v > 1 || v != v {
			t.Fatalf("loudness must stay in 0..1, got %v", v)
		}
	}
}

func TestLoudPartsGetBiggerEventsThanQuietOnes(t *testing.T) {
	var ns []Note
	var db []int
	for b := 0; b < 8; b++ {
		db = append(db, b*144) // 2400 ms bars
	}
	at := []int{1900 + 900, 2400*2 + 900, 2400*3 + 900, 2400*4 + 900, 2400*5 + 900, 2400*6 + 900} // first three bars quiet, last three loud
	for _, a := range at {
		for _, b := range []string{"bass", "mid", "high"} {
			ns = append(ns, Note{StartMs: a, EndMs: a + 90, Band: b, Strength: 0.8})
		}
	}
	loud := make([]float64, 19*FPS)
	for i := range loud {
		loud[i] = 0.1
		if i > 4*2400*FPS/1000 {
			loud[i] = 0.95
		}
	}
	bl := Compose(Features{DurationMs: 19000, Downbeats: db, Notes: ns, Loud: loud}, Phone3a, Params{})
	count := func(a int) int { _, s := startsNear(bl, a); return len(s) }
	if count(at[0]) >= 3 || count(at[5]) != 3 {
		t.Fatalf("same notes: quiet part %d strips, loud part %d strips; the loud part should be the big one", count(at[0]), count(at[5]))
	}
}

func TestGrooveFollowsTheLocalPattern(t *testing.T) {
	var ns []string
	for bar := 0; bar < 6; bar++ { // one pattern for six bars...
		ns = append(ns, note("bass", bar*2400, "0.6"), note("bass", bar*2400+900, "0.6"))
	}
	for bar := 6; bar < 8; bar++ { // ...then the song changes its rhythm (slot 10) for the last two
		ns = append(ns, note("bass", bar*2400, "0.6"), note("bass", bar*2400+1500, "0.6"))
	}
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, join(ns))})
	for _, bar := range []int{6, 7} {
		if _, s := startsNear(bl, bar*2400+1500); len(s) == 0 {
			t.Fatalf("bar %d: the new rhythm should light, it is the groove of this part of the song: %+v", bar, bl)
		}
	}
}

func TestSpaciousHitsAreBiggerThanBusyOnes(t *testing.T) {
	var ns []Note
	var db []int
	for b := 0; b < 8; b++ {
		db = append(db, b*144)
	}
	full := func(at int) {
		for _, b := range []string{"bass", "mid", "high"} {
			ns = append(ns, Note{StartMs: at, EndMs: at + 90, Band: b, Strength: 0.95})
		}
	}
	alone := []int{2400 + 900, 2*2400 + 900, 5*2400 + 900, 6*2400 + 900} // one hit in a bar: lots of room
	for _, a := range alone {
		full(a)
	}
	var burst []int
	for k := 0; k < 6; k++ { // a roll: a hit every 250 ms
		burst = append(burst, 3*2400+300+k*250)
		full(burst[k])
	}
	bl := Compose(Features{DurationMs: 19000, Downbeats: db, Notes: ns}, Phone3a, Params{})
	three := func(at int) bool { _, s := startsNear(bl, at); return len(s) >= 3 }
	for _, a := range alone {
		if !three(a) {
			t.Fatalf("the lone hit at %d has room: it should fill the glyph: %+v", a, bl)
		}
	}
	n := 0
	for _, b := range burst {
		if three(b) {
			n++
		}
	}
	if n > 2 {
		t.Fatalf("%d of 6 hits in a roll used all three strips; a roll should flicker and chase, not slam", n)
	}
}

func TestClapOneSixteenthAfterTheKickIsNotDropped(t *testing.T) {
	k, c := 2400+1350, 2400+1350+150 // slot 9, then slot 10 (a 16th later)
	ns := []string{note("bass", k, "0.7"), note("mid", k, "0.5"), note("high", k, "0.5"), note("bass", c, "0.86"), note("mid", c, "0.5"), note("high", c, "0.6")}
	for bar := 2; bar < 7; bar++ { // the kick recurs so it is part of the groove
		ns = append(ns, note("bass", bar*2400+1350, "0.7"), note("mid", bar*2400+1350, "0.5"), note("high", bar*2400+1350, "0.5"))
	}
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Density: 1.5, Ext: extBars(t, join(ns))})
	for _, at := range []int{k, c} {
		if _, s := startsNear(bl, at-5); len(s) == 0 {
			t.Fatalf("the hit at %d got no light: %+v", at, bl)
		}
	}
}

func TestBackToBackHitsGoToDifferentStrips(t *testing.T) {
	var ns []string
	for bar := 1; bar < 4; bar++ { // bar 1 of a phrase keeps a lone strip at home; two hits 200 ms apart must not re-fire the same strip
		ns = append(ns, note("bass", bar*2400, "0.7"), note("bass", bar*2400+200, "0.7"))
	}
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, join(ns))})
	z1, _ := startsNear(bl, 2400-5)
	z2 := -1
	for _, b := range bl {
		if b.StartMs >= 2400+150 && b.StartMs <= 2400+250 {
			z2 = b.Zone
		}
	}
	if len(z1) == 0 || z2 < 0 || z1[0] == z2 {
		t.Fatalf("a 200 ms re-hit should hop to another strip: first %v second %d: %+v", z1, z2, bl)
	}
}

func TestFullKitHitLightsEvenOffTheGroove(t *testing.T) {
	var ns []string
	for bar := 0; bar < 8; bar++ { // a steady groove at slot 0
		ns = append(ns, note("bass", bar*2400, "0.7"))
	}
	kit := 3*2400 + 1650 // slot 11: nowhere near the groove
	ns = append(ns, note("bass", kit, "0.5"), note("mid", kit, "0.5"), note("high", kit, "0.5"))
	lone := 5*2400 + 1950 // another slot, one band only: stray noise
	ns = append(ns, note("mid", lone, "0.5"))
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Density: 1.5, Ext: extBars(t, join(ns))})
	if _, s := startsNear(bl, kit-5); len(s) == 0 {
		t.Fatalf("the whole kit hit at %d and got no light: %+v", kit, bl)
	}
	if _, s := startsNear(bl, lone-5); len(s) != 0 {
		t.Fatalf("a lone faint mid note off the groove should stay dark: %+v", bl)
	}
}

func TestAWaveLeavesRoomForTheHitRightAfterIt(t *testing.T) {
	at := 2*2400 + 900
	full := func(x int) []string {
		return []string{note("bass", x, "0.9"), note("mid", x, "0.8"), note("high", x, "0.8")}
	}
	bl := scene(t, append(full(at), full(at+150)...)...) // a kick and its clap a 16th later
	for _, x := range []int{at, at + 150} {
		if _, s := startsNear(bl, x-5); len(s) == 0 {
			t.Fatalf("the hit at %d got no light: %+v", x, bl)
		}
	}
}

func TestHitRightAfterAWaveTakesTheMostRestedStrip(t *testing.T) {
	var ns []string
	for bar := 1; bar < 8; bar++ { // a bass groove at slot 7, one 16th after slot 6
		if bar%4 != 0 {
			ns = append(ns, note("bass", bar*2400+1050, "0.6"))
		}
	}
	at := 2*2400 + 900 // a big full-band hit (a wave across all strips) 150 ms before bar 2's groove hit
	ns = append(ns, note("bass", at, "0.95"), note("mid", at, "0.9"), note("high", at, "0.9"))
	bl := GenerateStyle(Analyze(sine(440, 19), sr), Phone3a, Params{Ext: extBars(t, join(ns))})
	if _, s := startsNear(bl, 2*2400+1050-5); len(s) == 0 {
		t.Fatalf("the groove hit right after the wave was dropped: %+v", bl)
	}
}

func TestFlashesAreShorterInABusyPassage(t *testing.T) {
	var ns []Note
	var db []int
	for b := 0; b < 8; b++ {
		db = append(db, b*144)
	}
	add := func(at int) {
		for _, b := range []string{"bass", "mid", "high"} {
			ns = append(ns, Note{StartMs: at, EndMs: at + 90, Band: b, Strength: 0.95})
		}
	}
	add(2400 + 900)          // alone in its bar
	for k := 0; k < 8; k++ { // a roll in bar 3
		add(3*2400 + 300 + k*220)
	}
	bl := Compose(Features{DurationMs: 19000, Downbeats: db, Notes: ns}, Phone3a, Params{})
	alone, busy, triples := 0, 0, 0
	for _, b := range bl {
		d := b.EndMs - b.StartMs
		if b.StartMs >= 2400+895 && b.StartMs <= 2400+1100 && b.Zone == 0 {
			alone = d
		}
		if b.StartMs >= 3*2400+300+2*220-5 && b.StartMs < 3*2400+300+6*220 && b.Curve == "fade" { // the middle of the roll
			busy = max(busy, d)
		}
	}
	for k := 2; k < 6; k++ {
		if _, s := startsNear(bl, 3*2400+300+k*220-5); len(s) >= 3 {
			triples++
		}
	}
	if alone < 300 || busy > 300 || triples > 1 {
		t.Fatalf("alone %d ms; longest in the roll %d ms; %d of the 4 middle roll hits used all three strips: a roll should blink and chase", alone, busy, triples)
	}
}

// Music can keep going long after the last bar line the beat model found; the slot must stay inside the bar.
func TestPositionFarPastTheLastDownbeatStaysInsideTheBar(t *testing.T) {
	b := newBars([]int{0, 144, 288}) // frames at 60 fps: bars of 2400 ms
	for _, at := range []int{4800, 5000, 9000, 31000, 600000} {
		bar, slot := b.pos(at)
		if slot < 0 || slot > 15 || bar < 0 {
			t.Fatalf("pos(%d) = bar %d slot %d", at, bar, slot)
		}
	}
	_ = b.groove([]Note{{StartMs: 31000, Strength: 1, Band: "bass"}}, 0.4, 3) // used to panic
}
