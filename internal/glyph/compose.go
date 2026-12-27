package glyph

import (
	"math"
	"sort"
)

// minGapMs only merges double detections of one hit. The flash-rate cap is per strip (see the end of Compose):
// a kick and a clap a 16th apart are two events that may sit on two strips.
var minGapMs = map[string]int{"bass": 100, "mid": 100, "high": 100}

// minStrength: the weakest hit (0..1) that still gets a light at density 1. Mids are higher because
// a voice or a pad is nearly continuous: only the clearer phrases should flash.
// slotsPerBar: how many 16th slots of the bar a strip's groove may use at density 1 (human tones: ~2-3 flashes a bar per strip).
var slotsPerBar = map[string]float64{"bass": 2.5, "mid": 2, "high": 2.5}

var minStrength = map[string]float64{"bass": 0.12, "mid": 0.42, "high": 0.18}

type move struct {
	kind  string // fade | sweep | hold | gauge
	level int
}

// Compose plays the part of the lighting musician: pick few, meaningful events per strip,
// shape each as a move (flash, sweep, hold, gauge), and put an accent on every section change.
func Compose(f Features, d Device, p Params) []Block {
	dens := p.Density
	if dens <= 0 {
		dens = 1
	}
	gainOf := func(band string) float64 {
		if g, ok := p.Gains[band]; ok {
			return g
		}
		return 1
	}
	secs := f.Sections
	if len(secs) == 0 {
		secs = []Section{{0, f.DurationMs, 0.5, 0}}
	}
	nearest := func(frames []int, t int) int { // distance in ms to the closest frame in a sorted list
		i := sort.SearchInts(frames, t*FPS/1000)
		best := 1 << 30
		for _, k := range []int{i - 1, i} {
			if k >= 0 && k < len(frames) {
				best = min(best, abs(ms(frames[k])-t))
			}
		}
		return best
	}
	byBand := map[string][]int{} // group indexes per band, siblings take turns
	for i, g := range d.Groups {
		byBand[g.Band] = append(byBand[g.Band], i)
	}
	var out []Block
	strips := make([][]Block, len(d.Groups))
	// accents first: they claim the strip around a section change
	snap := func(t int) int { // a section change belongs on the bar line
		if i := nearestIdx(f.Downbeats, t); i >= 0 && abs(ms(f.Downbeats[i])-t) <= 800 {
			return ms(f.Downbeats[i])
		}
		return t
	}
	for si, s := range secs {
		if si == 0 {
			continue
		}
		s.StartMs = snap(s.StartMs)
		for gi, g := range d.Groups {
			if gain := gainOf(g.Band); gain > 0 {
				strips[gi] = append(strips[gi], Block{Zone: g.Start, Span: g.Count, StartMs: s.StartMs, EndMs: s.StartMs + 700, Level: 4, Curve: "fade"})
			}
		}
	}
	taken := func(gi, t int) bool { // inside an accent or its lead-in
		for _, b := range strips[gi] {
			if b.Level == 4 && b.EndMs-b.StartMs == 700 && t > b.StartMs-100 && t < b.EndMs {
				return true
			}
		}
		return false
	}
	sectionOf := func(t int) Section {
		for _, s := range secs {
			if t >= s.StartMs && t < s.EndMs {
				return s
			}
		}
		return secs[len(secs)-1]
	}
	G := len(d.Groups)
	sn := append([]Note(nil), f.Notes...) // callers need not sort
	sort.SliceStable(sn, func(i, j int) bool { return sn[i].StartMs < sn[j].StartMs })
	wholeKit := func(t int) bool { // bass, mid and high all hit together: a real drum hit, groove or not
		seen := map[string]bool{}
		for i := sort.Search(len(sn), func(i int) bool { return sn[i].StartMs >= t-60 }); i < len(sn) && sn[i].StartMs <= t+60; i++ {
			if n := sn[i]; n.Strength >= 0.3*1.5/dens && len(byBand[n.Band]) > 0 && gainOf(n.Band) > 0 {
				seen[n.Band] = true
			}
		}
		return len(seen) >= 3
	}
	live := func(gi int) bool { return gainOf(d.Groups[gi].Band) > 0 }
	type hit struct {
		band string
		n    Note
		i    int
		gis  []int
		gain float64
	}
	var hits []hit
	grid := newBars(f.Downbeats)
	for _, band := range []string{"bass", "mid", "high"} {
		gis := byBand[band]
		gain := gainOf(band)
		if len(gis) == 0 || gain <= 0 {
			continue
		}
		floor := minStrength[band] / dens // density lowers the bar a hit must clear to get a light
		var cand []Note
		for _, n := range sn {
			if n.Band == band && n.Strength >= floor {
				cand = append(cand, n)
			}
		}
		local := map[int][16]bool{} // the few 16th slots that recur bar after bar, judged over the 7 bars around each bar
		grooveAt := func(bar int) [16]bool {
			if g, ok := local[bar]; ok {
				return g
			}
			var win []Note
			for _, n := range cand {
				if b, _ := grid.pos(n.StartMs); b >= bar-3 && b <= bar+3 {
					win = append(win, n)
				}
			}
			g := grid.groove(win, 0.4/dens, int(math.Ceil(slotsPerBar[band]*dens)))
			local[bar] = g
			return g
		}
		var keep []Note
		for _, n := range cand {
			if grid != nil { // a human lights the groove, not every onset: its recurring slots, or a very loud fill
				bar, slot := grid.pos(n.StartMs)
				if g := grooveAt(bar); !g[slot] && n.Strength < 0.9/dens && !(n.EndMs-n.StartMs >= 500 && n.Strength >= 0.4) && !wholeKit(n.StartMs) { // a held note, or the whole kit at once, is an event too
					continue
				}
			}
			// flashes stay under the rate cap; a clearly stronger hit wins a clash
			if l := len(keep) - 1; l >= 0 && n.StartMs-keep[l].StartMs < minGapMs[band] {
				if n.Strength > keep[l].Strength*1.25 {
					keep[l] = n
				}
				continue
			}
			keep = append(keep, n)
		}
		for i, n := range keep {
			hits = append(hits, hit{band, n, i, gis, gain})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].n.StartMs < hits[j].n.StartMs })
	loudAt := func(t int) float64 {
		if i := t * FPS / 1000; i >= 0 && i < len(f.Loud) {
			return f.Loud[i]
		}
		return 0.5
	}
	sounding := func(t int) map[string]float64 { // the bands that are playing together at t, with their strength
		m := map[string]float64{}
		for i := sort.Search(len(sn), func(i int) bool { return sn[i].StartMs >= t-60 }); i < len(sn) && sn[i].StartMs <= t+60; i++ {
			if n := sn[i]; n.Strength >= 0.25 && len(byBand[n.Band]) > 0 && gainOf(n.Band) > 0 {
				m[n.Band] = math.Max(m[n.Band], n.Strength)
			}
		}
		return m
	}
	// hits of different bands that land together are one event; how many bands sound and how loudly decides what it looks like
	type event struct {
		hs   []hit
		lead hit
		pres map[string]float64
		w    float64
		room float64 // 1: plenty of space around this hit, 0: packed
	}
	var evs []*event
	for _, h := range hits {
		if l := len(evs) - 1; l >= 0 && h.n.StartMs-evs[l].hs[0].n.StartMs < 60 {
			evs[l].hs = append(evs[l].hs, h)
			continue
		}
		evs = append(evs, &event{hs: []hit{h}})
	}
	var ws []float64
	for _, e := range evs {
		e.lead = e.hs[0]
		for _, h := range e.hs {
			if h.n.Strength > e.lead.n.Strength {
				e.lead = h
			}
		}
		e.pres = sounding(e.lead.n.StartMs)
		e.pres[e.lead.band] = math.Max(e.pres[e.lead.band], e.lead.n.Strength)
		for _, v := range e.pres {
			e.w += v
		}
		e.w *= 0.5 + loudAt(e.lead.n.StartMs) // the same hit means more in the loud part of the song
		ws = append(ws, e.w)
	}
	// busy stretches flicker and chase, spacious ones give each hit the whole glyph: scale weight by how crowded the second around it is
	for i, e := range evs {
		n := 0
		for j := i; j >= 0 && e.lead.n.StartMs-evs[j].lead.n.StartMs <= 1200; j-- {
			n++
		}
		for j := i + 1; j < len(evs) && evs[j].lead.n.StartMs-e.lead.n.StartMs <= 1200; j++ {
			n++
		}
		e.room = math.Min(1, math.Max(0, 1-(float64(n)/2.4-1.5)/3)) // <=1.5 events/s: roomy, >=4.5/s: packed
		e.w *= 0.6 + 0.8*e.room
		ws[i] = e.w
	}
	sort.Float64s(ws)
	wq := func(q float64) float64 {
		if len(ws) == 0 {
			return 0
		}
		return ws[int(q*float64(len(ws)-1))]
	}
	w70, w65, w60, w50, w40, w25 := wq(0.7), wq(0.65), wq(0.6), wq(0.5), wq(0.4), wq(0.25)
	lastStart := make([]int, G)
	for i := range lastStart {
		lastStart[i] = -1 << 30
	}
	type phase struct{ run, bar int }
	ph := map[string]*phase{}
	for ei, e := range evs {
		lead := e.lead
		n := lead.n
		bar, slot := grid.pos(n.StartMs)
		st := ph[lead.band]
		if st == nil {
			st = &phase{0, -1 << 30}
			ph[lead.band] = st
		}
		if grid != nil && bar != st.bar || grid == nil && n.StartMs-evs[max(ei-1, 0)].lead.n.StartMs > 700 {
			st.run = 0 // each bar (or phrase, without a grid) starts again at the home strip
		}
		st.bar = bar
		down := nearest(f.Downbeats, n.StartMs) < 80
		sec := sectionOf(n.StartMs)
		var bands []string // sounding bands, loudest first
		for b := range e.pres {
			bands = append(bands, b)
		}
		sort.Slice(bands, func(i, j int) bool {
			if e.pres[bands[i]] != e.pres[bands[j]] {
				return e.pres[bands[i]] > e.pres[bands[j]]
			}
			return bands[i] < bands[j]
		})
		home := func(band string) int { gis := byBand[band]; return gis[ei%len(gis)] }
		accent := grid != nil && slot == 0 && bar%4 == 0 && e.w >= w50 // a phrase opens: every strip, together
		var targets []int
		stagger := 0
		switch {
		case accent:
			for gi := range d.Groups {
				if live(gi) {
					targets = append(targets, gi)
				}
			}
		case len(bands) >= 3 && e.w >= w65 && G >= 3 && e.room >= 0.35: // (not in a packed passage: there it chases instead) // lots of sound: a quick one-two-three, led by the loudest band
			s1, s2 := home(bands[0]), home(bands[1])
			dir := 1
			if (s2-s1+G)%G != 1 {
				dir = -1
			}
			for k := 0; k < 3; k++ {
				if gi := ((s1+dir*k)%G + G) % G; live(gi) {
					targets = append(targets, gi)
				}
			}
			stagger = 55
		case len(bands) >= 2 && e.w >= w40: // two bands: their two strips on the same frame
			targets = []int{home(bands[0])}
			if s2 := home(bands[1]); s2 != targets[0] {
				targets = append(targets, s2)
			}
		default: // one strip: its band's own, rotating through the phrase except on the loudest hits
			step := 0
			if grid != nil {
				step = barStep(bar, st.run)
			} else {
				step = pathStep(sec, (n.StartMs-sec.StartMs)/2000, st.run)
			}
			if e.w > w70 {
				step = 0
			}
			base := (home(lead.band) + step) % G
			pickG, rest := base, n.StartMs-lastStart[base]
			for k := 1; k < G && rest < 220; k++ { // a strip that just fired hands the next hit to its neighbour: back-to-back hits hop along the glyph
				if gi := (base + k) % G; live(gi) && n.StartMs-lastStart[gi] > rest {
					pickG, rest = gi, n.StartMs-lastStart[gi]
				}
			}
			targets = []int{pickG}
		}
		st.run++
		tier := 2 // brightness follows how big the event is: accents pop, small ones sit back
		if e.w > w60 || accent {
			tier = 4
		} else if e.w >= w25 {
			tier = 3
		}
		for rank, gi := range targets {
			if !live(gi) {
				continue
			}
			g := d.Groups[gi]
			nn := n // the note of this strip's own band if it was hit, else the leader's
			for _, h := range e.hs {
				if h.band == g.Band {
					nn = h.n
				}
			}
			nn.StartMs, nn.EndMs = nn.StartMs+rank*stagger, nn.EndMs+rank*stagger
			if taken(gi, nn.StartMs) {
				continue
			}
			ndur := nn.EndMs - nn.StartMs
			m := pick(nn.Band, g, nn, ndur, down)
			m.level = max(1, int(math.Ceil(float64(tier)*math.Min(1, gainOf(g.Band)))))
			b := block(g, nn.Band, nn, ndur, m)
			if b.Curve == "fade" || b.Curve == "sweep" { // in a crowded passage each flash is a blink, so the hits stay distinct
				b.EndMs = b.StartMs + max(90, int(float64(b.EndMs-b.StartMs)*(0.7+0.3*e.room)))
			}
			strips[gi] = append(strips[gi], b)
			lastStart[gi] = nn.StartMs
		}
	}
	id := 1
	for gi := range strips {
		bs := strips[gi]
		sort.Slice(bs, func(i, j int) bool { return bs[i].StartMs < bs[j].StartMs })
		var kept []Block // chases can stack flashes on one strip: keep the brighter of two that are too close
		for _, b := range bs {
			if l := len(kept) - 1; l >= 0 && b.StartMs-kept[l].StartMs < 150 && b.EndMs-b.StartMs < 600 {
				if b.Level > kept[l].Level {
					kept[l] = b
				}
				continue
			}
			kept = append(kept, b)
		}
		bs = kept
		for i := range bs {
			if i+1 < len(bs) && bs[i].EndMs > bs[i+1].StartMs {
				bs[i].EndMs = bs[i+1].StartMs
			}
			if bs[i].EndMs-bs[i].StartMs < 50 {
				continue
			}
			bs[i].ID = id
			id++
			out = append(out, bs[i])
		}
	}
	return out
}

func pick(band string, g Group, n Note, dur int, down bool) move {
	switch band {
	case "bass":
		if down && n.Strength > 0.7 && g.Count > 1 {
			return move{kind: "sweep"}
		}
	case "mid":
		if dur >= 400 {
			if g.Count > 1 {
				return move{kind: "gauge"}
			}
			return move{kind: "hold"}
		}
		if down && g.Count > 1 {
			return move{kind: "sweep"}
		}
	}
	return move{kind: "fade"}
}

func block(g Group, band string, n Note, dur int, m move) Block {
	b := Block{Zone: g.Start, Span: g.Count, StartMs: n.StartMs, Level: m.level}
	switch m.kind {
	case "hold":
		b.EndMs, b.Level = n.StartMs+min(dur, 1200), 4
	case "gauge":
		b.EndMs, b.Level, b.Curve = n.StartMs+min(dur, 1500), 4, "gauge"
	case "sweep":
		b.EndMs, b.Curve = n.StartMs+380, "sweep"
	default:
		b.EndMs, b.Curve = n.StartMs+map[string]int{"bass": 350, "mid": 300, "high": 250}[band], "fade"
		if band == "bass" && dur >= 500 { // an 808 or a held bass note: the light decays with the sound
			b.EndMs = n.StartMs + min(dur, 1500)
		}
	}
	return b
}

// nearestIdx is the index of the frame in a sorted list closest to t ms, or -1.
func nearestIdx(frames []int, t int) int {
	if len(frames) == 0 {
		return -1
	}
	i := sort.SearchInts(frames, t*FPS/1000)
	if i == len(frames) || (i > 0 && abs(ms(frames[i-1])-t) <= abs(ms(frames[i])-t)) {
		i--
	}
	return i
}

// pathStep is how far the primary strip has travelled from home at the run-th hit of a phrase.
// Quiet sections stay home; louder ones chase (C,A,B,C..), bounce (C,A,B,A,C..) or move in pairs.
// The pattern is fixed by (section repeat, 2 s window) so a repeated chorus replays its choreography.
func pathStep(s Section, window, run int) int {
	if s.Energy < 0.3 {
		return 0
	}
	h := (s.Repeat*31 + window*17) % 3
	switch h {
	case 0:
		return run
	case 1:
		p := run % 4 // 0 1 2 1
		if p == 3 {
			p = 1
		}
		return p
	}
	return run / 2
}

// bars maps a time to (bar, 16th slot) from the downbeat list; nil when there is no bar grid.
type bars []int

func newBars(downbeats []int) bars {
	if len(downbeats) < 2 {
		return nil
	}
	b := make(bars, len(downbeats))
	for i, f := range downbeats {
		b[i] = ms(f)
	}
	return b
}

func (b bars) pos(t int) (bar, slot int) {
	if b == nil {
		return 0, 0
	}
	n := len(b)
	j := sort.Search(n, func(i int) bool { return b[i] > t+60 }) - 1 // a hit just ahead of the bar line is its slot 0
	start, l := 0, b[1]-b[0]
	switch {
	case j < 0:
		start = b[0] - l
	case j+1 < n:
		start, l = b[j], b[j+1]-b[j]
	default:
		start, l = b[j], b[j]-b[j-1]
	}
	slot = int(math.Round(float64(t-start) / float64(max(l, 1)) * 16))
	if slot >= 16 { // past the last bar line the song can run on for many bars
		slot, j = slot%16, j+slot/16
	}
	return j, max(slot, 0) // bar 0 starts at the first downbeat
}

// groove returns the (at most k) slots of the bar this band hits in at least minRate of the bars it plays in,
// strongest first by how often and how hard it hits there.
func (b bars) groove(ns []Note, minRate float64, k int) (g [16]bool) {
	minHits := 1.0 // a pattern needs to repeat; one stray note is not a groove (unless the whole clip is a bar or two)
	if len(b) >= 5 {
		minHits = 2
	}
	if b == nil {
		return
	}
	seen := map[int]bool{}
	hit := map[[2]int]float64{}
	for _, n := range ns {
		bar, slot := b.pos(n.StartMs)
		seen[bar] = true
		hit[[2]int{bar, slot}] = max(hit[[2]int{bar, slot}], n.Strength)
	}
	var cnt, sum [16]float64
	for key, st := range hit {
		cnt[key[1]]++
		sum[key[1]] += st
	}
	type cs struct {
		slot int
		v    float64
	}
	var all []cs
	for s := range g {
		if r := cnt[s] / float64(max(len(seen), 1)); r >= minRate && cnt[s] >= minHits {
			all = append(all, cs{s, r * sum[s] / cnt[s]})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].v > all[j].v })
	for i := 0; i < len(all) && i < k; i++ {
		g[all[i].slot] = true
	}
	return
}

// barStep is how far the primary strip has moved from home: a phrase's bar 1 stays home, bar 2 moves in pairs,
// bar 3 chases (C,A,B..), bar 4 bounces between neighbours.
func barStep(bar, run int) int {
	switch ((bar % 4) + 4) % 4 {
	case 1:
		return run / 2
	case 2:
		return run
	case 3:
		return run % 2
	}
	return 0
}
