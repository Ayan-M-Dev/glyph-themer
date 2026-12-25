package glyph

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"reflect"
	"sort"
	"testing"
)

func TestEveryDeviceGroupsTileItsZonesExactly(t *testing.T) {
	if len(Devices) < 5 {
		t.Fatalf("want at least 5 phones, got %d", len(Devices))
	}
	for _, d := range Devices {
		seen := make([]int, d.Zones)
		for _, g := range d.Groups {
			for z := g.Start; z < g.Start+g.Count; z++ {
				if z < 0 || z >= d.Zones {
					t.Fatalf("%s: group %s zone %d out of range", d.ID, g.Name, z)
				}
				seen[z]++
			}
		}
		for z, n := range seen {
			if n != 1 {
				t.Errorf("%s: zone %d covered %d times", d.ID, z, n)
			}
		}
		if d.Composer == "" || d.Cols != fmt.Sprintf("%dcols", d.ColsN()) {
			t.Errorf("%s: bad composer/cols %q %q", d.ID, d.Composer, d.Cols)
		}
	}
}

func TestPhone3aMatchesNothingsSDK(t *testing.T) {
	d := Phone3a
	if d.Zones != 36 || d.Cols != "36cols" || d.Composer != "v1-Asteroids Glyph Composer" {
		t.Fatalf("%+v", d)
	}
	// SDK: C1-C20 = 0-19, A1-A11 = 20-30, B1-B5 = 31-35
	want := map[string][2]int{"C": {0, 20}, "A": {20, 11}, "B": {31, 5}}
	for _, g := range d.Groups {
		if w := want[g.Label]; g.Start != w[0] || g.Count != w[1] {
			t.Errorf("strip %s = %d+%d, want %v", g.Label, g.Start, g.Count, w)
		}
	}
	if DeviceByID("nope") != nil || DeviceByID("phone3a") == nil {
		t.Fatal("lookup")
	}
}

func TestBassOnlyLightsBassGroup(t *testing.T) {
	a := Analyze(sine(70, 2), sr)
	bl := Generate(a, Phone3a)
	if len(bl) == 0 {
		t.Fatal("no blocks")
	}
	bass := Phone3a.Groups[0]
	for _, b := range bl {
		if b.Zone < bass.Start || b.Zone >= bass.Start+bass.Count {
			t.Fatalf("zone %d outside bass group", b.Zone)
		}
		if b.EndMs <= b.StartMs || b.Level < 1 || b.Level > 4 {
			t.Fatalf("bad block %+v", b)
		}
	}
}

func TestRenderFullRange(t *testing.T) {
	bl := []Block{{Zone: 2, StartMs: 0, EndMs: 500, Level: 4}}
	f := Render(bl, []Range{{0, 1000}}, 26, 0)
	if len(f) != 60 {
		t.Fatalf("frames %d", len(f))
	}
	if f[0][2] != 4095 || f[29][2] != 4095 || f[30][2] != 0 || f[0][3] != 0 {
		t.Fatalf("bad render %v %v %v", f[0][2], f[29][2], f[30][2])
	}
}

func TestRenderCutsRipple(t *testing.T) {
	bl := []Block{{Zone: 0, StartMs: 2100, EndMs: 2200, Level: 1}}
	f := Render(bl, []Range{{0, 1000}, {2000, 3000}}, 26, 0)
	if len(f) != 120 {
		t.Fatalf("frames %d", len(f))
	}
	if f[66][0] != 1023 || f[59][0] != 0 || f[80][0] != 0 {
		t.Fatalf("ripple wrong: %v %v %v", f[66][0], f[59][0], f[80][0])
	}
}

func inflateTag(t *testing.T, tag string) string {
	raw, err := base64.RawStdEncoding.DecodeString(tag) // unpadded, per community format
	if err != nil {
		t.Fatal(err)
	}
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	return string(b)
}

func TestFramesTagMatchesNothingsFormat(t *testing.T) {
	// one CSV row per 60fps frame, every value followed by a comma, CRLF line ends, trailing CRLF
	got := inflateTag(t, EncodeFrames([][]int{{0, 4095}, {1, 2}}))
	if got != "0,4095,\r\n1,2,\r\n" {
		t.Fatalf("%q", got)
	}
}

func TestTimelineDots(t *testing.T) {
	// 3a: strip C (id 0) lights at frame 6 (=100ms); strip B (id 2) at frame 12 (=200ms)
	f := make([][]int, 20)
	for i := range f {
		f[i] = make([]int, 36)
	}
	for i := 6; i < 10; i++ {
		f[i][3] = 4095
	}
	for i := 12; i < 15; i++ {
		f[i][33] = 100
	}
	if got := inflateTag(t, TimelineDots(f, Phone3a)); got != "100-0,200-2," {
		t.Fatalf("%q", got)
	}
}

func TestTagsAreCompleteForTheComposer(t *testing.T) {
	tags := Tags(Phone3a, "My Song", [][]int{make([]int, 36)})
	m := map[string]string{}
	for _, kv := range tags {
		m[kv[0]] = kv[1]
	}
	for _, k := range []string{"TITLE", "ALBUM", "AUTHOR", "COMPOSER", "CUSTOM1", "CUSTOM2"} {
		if m[k] == "" {
			t.Errorf("missing tag %s", k)
		}
	}
	if m["COMPOSER"] != "v1-Asteroids Glyph Composer" || m["CUSTOM2"] != "36cols" || m["TITLE"] != "My Song" {
		t.Fatalf("%v", m)
	}
}

func TestFramesTagRoundTrip(t *testing.T) {
	f := [][]int{{0, 4095, 7}, {1, 2, 3}}
	got, err := DecodeFrames(EncodeFrames(f))
	if err != nil || !reflect.DeepEqual(got, f) {
		t.Fatalf("%v %v", got, err)
	}
}

func TestMuteBassStripRemovesItsBlocks(t *testing.T) {
	a := Analyze(sine(70, 2), sr)
	if len(GenerateWith(a, Phone3a, map[string]float64{"bass": 0})) != 0 {
		t.Fatal("muted bass strip should leave no blocks for a bass-only tone")
	}
}

func TestGainScalesBrightness(t *testing.T) {
	a := Analyze(sine(70, 2), sr)
	lit := func(g float64) int {
		n := 0
		for _, b := range GenerateWith(a, Phone3a, map[string]float64{"bass": g}) {
			n += (b.EndMs - b.StartMs) * b.Level
		}
		return n
	}
	if lit(0.4) >= lit(1) {
		t.Fatalf("lower gain should light less: %d vs %d", lit(0.4), lit(1))
	}
}

func TestBestWindowPicksLoudPart(t *testing.T) {
	quiet := make([]float32, 5*sr)
	pcm := append(quiet, sine(80, 5)...)
	a := Analyze(pcm, sr)
	s := BestWindow(a, 3000)
	if s < 4500 {
		t.Fatalf("window should start in loud half, got %d", s)
	}
}

// ---- flash style: whole-strip hits that fade, like Composer's pads ----

func TestDetectHitsFindsEveryBeatOfAClickTrack(t *testing.T) {
	a := Analyze(clicks(120, 6), sr)
	env := make([]float64, len(a.BassFlux))
	for i := range env {
		env[i] = 1
	}
	hits := DetectHits(a.BassFlux, env, 0.5, 8)
	if len(hits) < 10 || len(hits) > 13 {
		t.Fatalf("120 BPM over 6s is ~12 beats, got %d", len(hits))
	}
	for i := 1; i < len(hits); i++ {
		if gap := hits[i].Frame - hits[i-1].Frame; gap < 26 || gap > 34 {
			t.Fatalf("beats should be ~30 frames apart, got %d", gap)
		}
	}
}

func TestSteadyToneIsNotAHitTrain(t *testing.T) {
	a := Analyze(sine(70, 4), sr)
	blocks := GenerateStyle(a, Phone3a, Params{Style: "flash", Sens: 0.5})
	starts := map[int]bool{}
	for _, b := range blocks {
		starts[b.StartMs] = true
	}
	if len(starts) > 8 { // only the fade-in may register; a held note must not strobe
		t.Fatalf("steady tone produced %d block starts", len(starts))
	}
}

func TestFlashLightsTheWholeStripAtOnce(t *testing.T) {
	a := Analyze(clicks(120, 6), sr)
	bass := Phone3a.Groups[0]
	n := 0
	for _, b := range GenerateStyle(a, Phone3a, Params{Style: "flash", Sens: 0.5}) {
		if b.Zone != bass.Start || b.Span != bass.Count {
			continue // other strips may react to the click's broadband edge; only check bass blocks
		}
		n++
		if b.Level < 1 || b.Level > 4 || b.EndMs <= b.StartMs {
			t.Fatalf("bad block %+v", b)
		}
	}
	if n < 20 {
		t.Fatalf("expected whole-strip bass flashes on every beat, got %d blocks", n)
	}
}

func TestFlashDecaysStepByStep(t *testing.T) {
	// one click => one hit => descending levels, back to back (look at the first hit only)
	a := Analyze(clicks(60, 20), sr)
	bass := Phone3a.Groups[0]
	var seq []Block
	for _, b := range GenerateStyle(a, Phone3a, Params{Style: "flash", Sens: 0.5}) {
		if b.Zone == bass.Start && b.Span == bass.Count && b.StartMs > 900 && b.StartMs < 1500 {
			seq = append(seq, b)
		}
	}
	if len(seq) < 2 {
		t.Fatalf("a hit should fade over several steps, got %d", len(seq))
	}
	sort.Slice(seq, func(i, j int) bool { return seq[i].StartMs < seq[j].StartMs })
	for i := 1; i < len(seq); i++ {
		if seq[i].Level >= seq[i-1].Level || seq[i].StartMs != seq[i-1].EndMs {
			t.Fatalf("not a clean fade: %+v then %+v", seq[i-1], seq[i])
		}
	}
}

func TestMuteAndGainApplyToFlashToo(t *testing.T) {
	a := Analyze(clicks(120, 6), sr)
	if n := len(GenerateStyle(a, Phone3a, Params{Style: "flash", Sens: 0.5, Gains: map[string]float64{"bass": 0, "mid": 0, "high": 0}})); n != 0 {
		t.Fatalf("all muted should be dark, got %d blocks", n)
	}
	peak := func(g float64) int {
		m := 0
		for _, b := range GenerateStyle(a, Phone3a, Params{Style: "flash", Sens: 0.5, Gains: map[string]float64{"bass": g}}) {
			if b.Zone == 0 && b.Level > m {
				m = b.Level
			}
		}
		return m
	}
	if peak(0.3) >= peak(1) {
		t.Fatalf("lower gain should flash dimmer: %d vs %d", peak(0.3), peak(1))
	}
}

func TestSiblingGlyphsTakeTurns(t *testing.T) {
	// Phone (1): camera and USB line both follow the mids; hits alternate so it isn't one blob
	a := Analyze(clicks(120, 6), sr)
	lit := map[int]bool{}
	for _, b := range GenerateStyle(a, Phone1, Params{Style: "flash", Sens: 0.8}) {
		if b.Zone == 0 || b.Zone == 3 {
			lit[b.Zone] = true
		}
	}
	if len(lit) < 2 {
		t.Fatalf("expected the camera and the USB line to each get hits, got %v", lit)
	}
}

func TestRenderHonoursBlockSpan(t *testing.T) {
	f := Render([]Block{{Zone: 2, Span: 3, StartMs: 0, EndMs: 100, Level: 4}}, []Range{{0, 100}}, 8, 0)
	want := []int{0, 0, 4095, 4095, 4095, 0, 0, 0}
	if !reflect.DeepEqual(f[0], want) {
		t.Fatalf("%v", f[0])
	}
}

func firstLit(fr [][]int) int {
	for i, r := range fr {
		if r[0] > 0 {
			return i
		}
	}
	return -1
}

func TestRenderLightsTheFrameWhereTheHitLands(t *testing.T) {
	// a hit 8 ms into frame 0 must light frame 0, not wait for frame 1 (16 ms late)
	if i := firstLit(Render([]Block{{Zone: 0, Span: 1, StartMs: 8, EndMs: 300, Level: 4}}, []Range{{0, 200}}, 1, 0)); i != 0 {
		t.Fatalf("first lit frame %d", i)
	}
}

func TestRenderLeadShowsLightsEarlier(t *testing.T) {
	b := []Block{{Zone: 0, Span: 1, StartMs: 500, EndMs: 800, Level: 4}}
	k := []Range{{0, 1000}}
	if a, l := firstLit(Render(b, k, 1, 0)), firstLit(Render(b, k, 1, 40)); a != 29 && a != 30 || l != 27 {
		t.Fatalf("no lead %d, 40 ms lead %d", a, l)
	}
}

func TestRenderCutsDoNotLoseFrames(t *testing.T) {
	// two 1010 ms pieces = 2020 ms of audio = 121 frames, not 60+60
	if n := len(Render(nil, []Range{{0, 1010}, {5000, 6010}}, 1, 0)); n != 121 {
		t.Fatalf("%d frames", n)
	}
}
