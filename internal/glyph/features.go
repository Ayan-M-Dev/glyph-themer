package glyph

import (
	"math"
	"sort"
)

// Note is one musical event in a band: a hit (short) or a sustained note (long).
type Note struct {
	StartMs, EndMs int
	Band           string
	Strength       float64 // 0..1
}

type Section struct {
	StartMs int     `json:"startMs"`
	EndMs   int     `json:"endMs"`
	Energy  float64 `json:"energy"` // 0..1 relative loudness within the song
	Repeat  int     `json:"repeat"` // sections with the same id sound alike
}

// Features is everything the composer knows about a song; it never sees audio.
type Features struct {
	Analyzer   string
	BPM        float64
	Beats      []int // frames
	Downbeats  []int // frames
	Sections   []Section
	Notes      []Note
	Loud       []float64 // per frame, 0 (the quietest parts of this song) .. 1 (the loudest), smoothed over about a second
	DurationMs int
}

func ms(frame int) int { return frame * 1000 / FPS }

// Extract turns raw band analysis into musical structure.
func Extract(a Analysis) Features {
	f := Features{BPM: a.BPM, DurationMs: a.DurationMs}
	f.Beats = trackBeats(a.Flux, a.BPM)
	f.Downbeats = downbeats(a.Flux, f.Beats)
	f.Sections = sections(a)
	f.Notes = notes(a)
	f.Loud = loudness(a)
	return f
}

// loudness maps the overall level of each frame onto 0..1 between this song's own quiet (p10) and loud (p95).
func loudness(a Analysis) []float64 {
	n := len(a.Bass)
	if n == 0 || len(a.Mid) != n || len(a.High) != n {
		return nil
	}
	db := make([]float64, n)
	for i := range db {
		db[i] = 20 * math.Log10(a.Bass[i]+a.Mid[i]+a.High[i]+1e-6)
	}
	sm := make([]float64, n) // moving average over ~1 s
	for c := range sm {
		lo, hi := max(0, c-FPS/2), min(n, c+FPS/2+1)
		var t float64
		for k := lo; k < hi; k++ {
			t += db[k]
		}
		sm[c] = t / float64(hi-lo)
	}
	srt := append([]float64(nil), sm...)
	sort.Float64s(srt)
	lo, hi := srt[n/10], srt[min(n-1, n*95/100)]
	out := make([]float64, n)
	for i, v := range sm {
		out[i] = 0.5
		if hi-lo > 1 { // under 1 dB of range is not dynamics worth following
			out[i] = math.Min(1, math.Max(0, (v-lo)/(hi-lo)))
		}
	}
	return out
}

func sq(x float64) float64 { return x * x }

// trackBeats: Ellis (2007) dynamic programming. Beats maximise onset strength while staying near the tempo.
func trackBeats(flux []float64, bpm float64) []int {
	n := len(flux)
	if bpm <= 0 || n < 60 {
		return nil
	}
	T := 60 * float64(FPS) / bpm
	mu := mean0(flux)
	if mu <= 0 {
		return nil
	}
	score, prev := make([]float64, n), make([]int, n)
	for t := 0; t < n; t++ {
		best, bp := 0.0, -1
		for p := int(T / 2); p <= int(2*T) && p <= t; p++ {
			if p < 1 {
				continue
			}
			if s := score[t-p] - 40*sq(math.Log(float64(p)/T)); bp < 0 || s > best {
				best, bp = s, t-p
			}
		}
		score[t], prev[t] = flux[t]/mu, -1
		if bp >= 0 && best > 0 {
			score[t] += best
			prev[t] = bp
		}
	}
	end := n - 1
	for t := n - 1; t >= max(0, n-int(T)); t-- {
		if score[t] > score[end] {
			end = t
		}
	}
	var beats []int
	for t := end; t >= 0; t = prev[t] {
		beats = append(beats, t)
		if prev[t] < 0 {
			break
		}
	}
	sort.Ints(beats)
	return beats
}

// downbeats picks the beat phase (of 4) with the strongest onsets.
func downbeats(flux []float64, beats []int) []int {
	if len(beats) < 8 {
		return nil
	}
	var sum [4]float64
	for i, b := range beats {
		// the max over +-2 frames tolerates beat placement jitter
		m := 0.0
		for k := max(0, b-2); k <= min(len(flux)-1, b+2); k++ {
			m = math.Max(m, flux[k])
		}
		sum[i%4] += m
	}
	ph := 0
	for i := range sum {
		if sum[i] > sum[ph] {
			ph = i
		}
	}
	var out []int
	for i := ph; i < len(beats); i += 4 {
		out = append(out, beats[i])
	}
	return out
}

// sections: novelty between the 4s before and after each second, peaks become boundaries.
func sections(a Analysis) []Section {
	n := len(a.Bass) / FPS // whole seconds
	vec := make([][3]float64, n)
	for s := 0; s < n; s++ {
		for f := s * FPS; f < (s+1)*FPS; f++ {
			vec[s][0] += math.Log1p(a.Bass[f]) / FPS
			vec[s][1] += math.Log1p(a.Mid[f]) / FPS
			vec[s][2] += math.Log1p(a.High[f]) / FPS
		}
	}
	avg := func(lo, hi int) (m [3]float64) {
		lo, hi = max(lo, 0), min(hi, n)
		for s := lo; s < hi; s++ {
			for k := range m {
				m[k] += vec[s][k] / float64(hi-lo)
			}
		}
		return
	}
	dist := func(x, y [3]float64) float64 { return math.Sqrt(sq(x[0]-y[0]) + sq(x[1]-y[1]) + sq(x[2]-y[2])) }
	const W, minLen = 4, 6
	nov := make([]float64, n)
	for s := W; s <= n-W; s++ {
		nov[s] = dist(avg(s-W, s), avg(s, s+W))
	}
	mu, sd := 0.0, 0.0
	for _, v := range nov {
		mu += v / float64(max(n, 1))
	}
	for _, v := range nov {
		sd += sq(v-mu) / float64(max(n, 1))
	}
	thr := mu + math.Max(math.Sqrt(sd), 0.3)
	var cand []int
	for s := W; s <= n-W; s++ {
		peak := nov[s] > thr
		for k := max(0, s-3); k <= min(n-1, s+3); k++ {
			peak = peak && nov[k] <= nov[s]
		}
		if peak {
			cand = append(cand, s)
		}
	}
	sort.Slice(cand, func(i, j int) bool { return nov[cand[i]] > nov[cand[j]] })
	var cuts []int
	for _, c := range cand {
		ok := c >= minLen && n-c >= minLen
		for _, o := range cuts {
			ok = ok && abs(o-c) >= minLen
		}
		if ok {
			cuts = append(cuts, c)
		}
	}
	sort.Ints(cuts)
	edges := append(append([]int{0}, cuts...), n)
	var out []Section
	var mean3 [][3]float64
	lo, hi := math.Inf(1), math.Inf(-1)
	var loud []float64
	for i := 0; i+1 < len(edges); i++ {
		m := avg(edges[i], edges[i+1])
		mean3 = append(mean3, m)
		l := m[0] + m[1] + m[2]
		loud = append(loud, l)
		lo, hi = math.Min(lo, l), math.Max(hi, l)
		end := edges[i+1] * 1000
		if i+2 == len(edges) {
			end = max(end, a.DurationMs)
		}
		out = append(out, Section{StartMs: edges[i] * 1000, EndMs: end, Repeat: i})
	}
	for i := range out {
		out[i].Energy = 0.5
		if hi > lo {
			out[i].Energy = (loud[i] - lo) / (hi - lo)
		}
		for j := 0; j < i; j++ { // alike = same loudness class and similar spectrum
			if dist(mean3[i], mean3[j]) < 0.35 {
				out[i].Repeat = out[j].Repeat
				break
			}
		}
	}
	return out
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// notes finds onsets per band and measures how long each one rings.
func notes(a Analysis) []Note {
	ref := math.Max(p95(a.Bass), math.Max(p95(a.Mid), p95(a.High)))
	band := map[string]struct{ env, flux []float64 }{
		"bass": {norm(a.Bass, ref), a.BassFlux}, "mid": {norm(a.Mid, ref), a.MidFlux}, "high": {norm(a.High, ref), a.HighFlux},
	}
	var out []Note
	for _, name := range []string{"bass", "mid", "high"} {
		b := band[name]
		hits := DetectHits(b.flux, b.env, 0.5, 4)
		for i, h := range hits {
			limit := len(b.env)
			if i+1 < len(hits) {
				limit = hits[i+1].Frame
			}
			// the note rings (after its peak, within 250ms of the attack) while the band stays above half of the peak
			peak, pk := 0.0, h.Frame
			for k := h.Frame; k < min(limit, h.Frame+15); k++ {
				if b.env[k] > peak {
					peak, pk = b.env[k], k
				}
			}
			end := pk + 1
			for end < limit && end < h.Frame+3*FPS && b.env[end] >= 0.5*peak {
				end++
			}
			out = append(out, Note{ms(h.Frame), ms(end), name, h.Strength})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartMs < out[j].StartMs })
	return out
}
