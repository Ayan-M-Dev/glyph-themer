package glyph

import (
	"math"
	"math/cmplx"
)

const (
	FPS    = 60
	winLen = 2048
)

// Analysis holds per-frame (60fps) band energies, raw (unnormalised).
type Analysis struct {
	Bass, Mid, High, Flux       []float64
	BassFlux, MidFlux, HighFlux []float64 // per-band onset strength, for hit detection
	BPM                         float64
	DurationMs                  int
}

func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for l := 2; l <= n; l <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(l)))
		for i := 0; i < n; i += l {
			wn := complex(1, 0)
			for k := 0; k < l/2; k++ {
				u, v := x[i+k], x[i+k+l/2]*wn
				x[i+k], x[i+k+l/2] = u+v, u-v
				wn *= w
			}
		}
	}
}

// Analyze computes band energies at 60fps, spectral flux and BPM from mono PCM.
func Analyze(pcm []float32, sampleRate int) Analysis {
	hop := sampleRate / FPS
	n := len(pcm) / hop
	a := Analysis{
		Bass: make([]float64, n), Mid: make([]float64, n), High: make([]float64, n), Flux: make([]float64, n),
		BassFlux: make([]float64, n), MidFlux: make([]float64, n), HighFlux: make([]float64, n),
		DurationMs: len(pcm) * 1000 / sampleRate,
	}
	hann := make([]float64, winLen)
	for i := range hann {
		hann[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(winLen))
	}
	binHz := float64(sampleRate) / winLen
	bin := func(hz float64) int { return int(hz / binHz) }
	b1, b2, b3 := bin(150), bin(2000), bin(10000)
	buf := make([]complex128, winLen)
	var prev [3]float64
	bf := [3][]float64{a.BassFlux, a.MidFlux, a.HighFlux}
	for f := 0; f < n; f++ {
		start := f*hop - winLen/2
		for i := range buf {
			s := 0.0
			if p := start + i; p >= 0 && p < len(pcm) {
				s = float64(pcm[p])
			}
			buf[i] = complex(s*hann[i], 0)
		}
		fft(buf)
		var e [3]float64
		for k := 1; k < b3 && k < winLen/2; k++ {
			m := cmplx.Abs(buf[k])
			switch {
			case k < b1:
				e[0] += m
			case k < b2:
				e[1] += m
			default:
				e[2] += m
			}
		}
		a.Bass[f], a.Mid[f], a.High[f] = e[0], e[1], e[2]
		for i := range e {
			c := math.Log1p(e[i])
			if f > 0 && c > prev[i] {
				a.Flux[f] += c - prev[i]
				bf[i][f] = c - prev[i]
			}
			prev[i] = c
		}
	}
	a.BPM = tempo(a.Flux)
	return a
}

// tempo: autocorrelation of onset flux over 70-180 BPM, parabolic-interpolated.
func tempo(flux []float64) float64 {
	n := len(flux)
	minLag, maxLag := 20, 51
	if n < maxLag*3 {
		return 0
	}
	mu := mean0(flux)
	ac := make([]float64, maxLag+2)
	for lag := minLag - 1; lag <= maxLag+1; lag++ {
		s := 0.0
		for i := lag; i < n; i++ {
			s += (flux[i] - mu) * (flux[i-lag] - mu)
		}
		ac[lag] = s / float64(n-lag)
	}
	best := minLag
	for lag := minLag; lag <= maxLag; lag++ {
		if ac[lag] > ac[best] {
			best = lag
		}
	}
	l := float64(best)
	if d := ac[best-1] - 2*ac[best] + ac[best+1]; d != 0 {
		l += 0.5 * (ac[best-1] - ac[best+1]) / d
	}
	return 60 * FPS / l
}

func mean0(x []float64) float64 {
	s := 0.0
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}
