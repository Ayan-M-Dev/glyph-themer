package server

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"glyphthemer/internal/glyph"
)

const (
	maxUpload     = 30 << 20
	maxSourceMs   = 10 * 60 * 1000
	maxExportMs   = 5 * 60 * 1000
	maxRanges     = 64
	maxBlocks     = 20000
	suggestWindow = 15000
)

var idRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Options configures the optional stem/beat analyzer (analyzer/analyze.py).
type Options struct {
	Analyzer string        // command prefix, e.g. "analyzer/.venv/bin/python analyzer/analyze.py"; empty = built-in analysis only
	Timeout  time.Duration // per song (default 10m)
}

type srv struct {
	dir   string
	sem   chan struct{} // bounds concurrent ffmpeg jobs
	mu    sync.Mutex
	cache map[string]glyph.Analysis

	analyzer []string
	extTime  time.Duration
	extSem   chan struct{} // the analyzer is heavy: one song at a time
	jobMu    sync.Mutex
	jobs     map[string]string // id -> running | failed
}

// New returns the HTTP handler. webDir (optional) is the built frontend to serve at /.
func New(dataDir, webDir string) http.Handler { return NewWith(dataDir, webDir, Options{}) }

func NewWith(dataDir, webDir string, o Options) http.Handler {
	os.MkdirAll(dataDir, 0o755)
	s := &srv{dir: dataDir, sem: make(chan struct{}, 2), cache: map[string]glyph.Analysis{},
		analyzer: strings.Fields(o.Analyzer), extTime: o.Timeout, extSem: make(chan struct{}, 1), jobs: map[string]string{}}
	if s.extTime <= 0 {
		s.extTime = 10 * time.Minute
	}
	slow := newLimiter(10, 6*time.Second)         // uploads: heavy
	edit := newLimiter(40, 1500*time.Millisecond) // regenerate/export
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/devices", func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(glyph.Devices) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.Handle("POST /api/analyze", slow.wrap(s.analyze))
	mux.Handle("POST /api/generate", edit.wrap(s.generate))
	mux.Handle("GET /api/analysis/{id}", edit.wrap(s.analysisStatus))
	mux.Handle("POST /api/export", edit.wrap(s.export))
	mux.HandleFunc("GET /api/audio/{id}", s.audio)
	if webDir != "" {
		files := http.FileServer(http.Dir(webDir))
		mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
		}))
	}
	return secure(logged(mux))
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; media-src 'self' blob:; img-src 'self' data:; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

type statusRec struct {
	http.ResponseWriter
	code int
}

func (s *statusRec) WriteHeader(c int) { s.code = c; s.ResponseWriter.WriteHeader(c) }

func logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, rec := time.Now(), &statusRec{w, 200}
		defer func() { // a bug in one request must answer 500, not drop the connection
			if e := recover(); e != nil && e != http.ErrAbortHandler {
				log.Printf("panic in %s %s: %v\n%s", r.Method, r.URL.Path, e, debug.Stack())
				if rec.code == 200 {
					fail(rec, 500, "Something went wrong on our side. Please try again.")
				}
			}
		}()
		next.ServeHTTP(rec, r)
		if r.URL.Path != "/healthz" && strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.code, time.Since(start).Round(time.Millisecond))
		}
	})
}

// ---- rate limit: per-IP token bucket ----
type bucket struct {
	tokens float64
	at     time.Time
}
type limiter struct {
	mu    sync.Mutex
	b     map[string]*bucket
	burst float64
	every time.Duration
}

func newLimiter(burst int, every time.Duration) *limiter {
	return &limiter{b: map[string]*bucket{}, burst: float64(burst), every: every}
}

func (l *limiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.b) > 10000 { // ponytail: crude cap; swap for LRU if this ever fills
		l.b = map[string]*bucket{}
	}
	b := l.b[ip]
	if b == nil {
		b = &bucket{l.burst, now}
		l.b[ip] = b
	}
	b.tokens = min(l.burst, b.tokens+float64(now.Sub(b.at))/float64(l.every))
	b.at = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// TrustProxy makes rate limiting use the last X-Forwarded-For entry (the one your own reverse
// proxy appended). Leave false unless a proxy you control sits in front, or clients can spoof it.
var TrustProxy bool

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if parts := strings.Split(r.Header.Get("X-Forwarded-For"), ","); strings.TrimSpace(parts[len(parts)-1]) != "" {
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

// cleanTitle drops control characters (they could smuggle extra tags into ffmpeg metadata).
func cleanTitle(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s))
	if s == "" {
		return "Glyph Themer"
	}
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return s
}

func (l *limiter) wrap(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(clientIP(r, TrustProxy)) {
			w.Header().Set("Retry-After", "10")
			fail(w, 429, "Too many requests, slow down a little.")
			return
		}
		h(w, r)
	})
}

// ---- helpers ----
// pickDevice: empty id means the default phone (3a / 3a Pro); unknown ids return nil.
func pickDevice(id string) *glyph.Device {
	if id == "" {
		id = glyph.Phone3a.ID
	}
	return glyph.DeviceByID(id)
}

func (s *srv) path(id string) string                   { return filepath.Join(s.dir, id+".bin") }
func fail(w http.ResponseWriter, code int, msg string) { http.Error(w, msg, code) }

func (s *srv) acquire(w http.ResponseWriter) bool {
	select {
	case s.sem <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "5")
		fail(w, 503, "Server is busy processing other songs. Try again in a few seconds.")
		return false
	}
}
func (s *srv) release() { <-s.sem }

func audioMime(head []byte) string {
	switch ct := http.DetectContentType(head); {
	case strings.HasPrefix(ct, "audio/"):
		return ct
	case ct == "application/ogg":
		return "audio/ogg"
	case ct == "video/mp4":
		return "audio/mp4"
	}
	if len(head) > 4 && string(head[:4]) == "fLaC" {
		return "audio/flac"
	}
	return "audio/mpeg" // ffmpeg already validated it decodes; mp3 w/o ID3 sniffs as octet-stream
}

func (s *srv) analysis(id string) (glyph.Analysis, []float32, error) {
	pcm, rate, err := glyph.DecodePCM(s.path(id))
	if err != nil || len(pcm) == 0 {
		return glyph.Analysis{}, nil, errDecode
	}
	a := glyph.Analyze(pcm, rate)
	s.mu.Lock()
	if len(s.cache) > 32 {
		s.cache = map[string]glyph.Analysis{}
	}
	s.cache[id] = a
	s.mu.Unlock()
	return a, pcm, nil
}

type decodeErr struct{}

func (decodeErr) Error() string { return "could not decode audio" }

var errDecode error = decodeErr{}

// ---- handlers ----
func (s *srv) analyze(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+1<<20)
	f, _, err := r.FormFile("file")
	if err != nil {
		fail(w, 400, "Choose an audio file (max 30 MB).")
		return
	}
	defer f.Close()
	dev := pickDevice(r.FormValue("device"))
	if dev == nil {
		fail(w, 400, "Unknown phone.")
		return
	}
	if !s.acquire(w) {
		return
	}
	defer s.release()
	h := sha256.New()
	tmp, err := os.CreateTemp(s.dir, "up-*")
	if err != nil {
		fail(w, 500, "storage error")
		return
	}
	defer os.Remove(tmp.Name())
	n, err := ioCopy(tmp, f, h)
	tmp.Close()
	if err != nil || n > maxUpload {
		fail(w, 413, "File too large (max 30 MB).")
		return
	}
	id := hex.EncodeToString(h.Sum(nil))[:16]
	if err := os.Rename(tmp.Name(), s.path(id)); err != nil { // content-addressed: same file => same id
		fail(w, 500, "storage error")
		return
	}
	head := make([]byte, 512)
	hf, _ := os.Open(s.path(id))
	k, _ := hf.Read(head)
	hf.Close()
	os.WriteFile(filepath.Join(s.dir, id+".mime"), []byte(audioMime(head[:k])), 0o644)

	a, pcm, err := s.analysis(id)
	if err != nil {
		os.Remove(s.path(id))
		fail(w, 422, "We couldn't read that file as audio. Try an mp3, wav, m4a, ogg or flac.")
		return
	}
	if a.DurationMs > maxSourceMs {
		os.Remove(s.path(id))
		fail(w, 422, "That track is longer than 10 minutes. Trim it first.")
		return
	}
	start := glyph.BestWindow(a, suggestWindow)
	state := s.startExt(id, a.DurationMs)
	p := glyph.Params{Style: r.FormValue("style"), Sens: 0.5, Ext: s.loadExt(id), Density: defaultDensity}
	ft := glyph.Prepare(a, p)
	json.NewEncoder(w).Encode(map[string]any{
		"id": id, "durationMs": a.DurationMs, "bpm": ft.BPM, "external": state, "analyzer": ft.View().Analyzer,
		"beats": ft.View().Beats, "downbeats": ft.View().Downbeats, "sections": ft.Sections,
		"peaks": glyph.Peaks(pcm, 1200), "device": dev,
		"blocks":  glyph.GenerateFrom(a, ft, *dev, p),
		"suggest": glyph.Range{StartMs: start, EndMs: min(a.DurationMs, start+suggestWindow)},
	})
}

func (s *srv) generate(w http.ResponseWriter, r *http.Request) {
	var q struct {
		ID      string             `json:"id"`
		Device  string             `json:"device"`
		Gains   map[string]float64 `json:"gains"`
		Style   string             `json:"style"`
		Sens    float64            `json:"sens"`
		Density float64            `json:"density"`    // composer event budget, 0.3..2.5 (default 1)
		Tempo   float64            `json:"tempoScale"` // 0.5 or 2 fixes a half/double-time beat grid
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&q) != nil || !idRe.MatchString(q.ID) {
		fail(w, 400, "bad request")
		return
	}
	dev := pickDevice(q.Device)
	if dev == nil {
		fail(w, 400, "Unknown phone.")
		return
	}
	a, ok := s.cachedAnalysis(w, q.ID)
	if !ok {
		return
	}
	if q.Tempo != 0.5 && q.Tempo != 2 {
		q.Tempo = 1
	}
	p := glyph.Params{Style: q.Style, Sens: min(1, max(0, q.Sens)), Gains: q.Gains, Ext: s.loadExt(q.ID), TempoScale: q.Tempo, Density: min(2.5, max(0.3, cmp.Or(q.Density, defaultDensity)))}
	f := glyph.Prepare(a, p)
	v := f.View()
	json.NewEncoder(w).Encode(map[string]any{
		"blocks": glyph.GenerateFrom(a, f, *dev, p), "analyzer": v.Analyzer, "bpm": v.BPM,
		"beats": v.Beats, "downbeats": v.Downbeats, "sections": v.Sections,
	})
}

// cachedAnalysis returns the built-in analysis, recomputing it (and answering the error itself) if evicted.
func (s *srv) cachedAnalysis(w http.ResponseWriter, id string) (glyph.Analysis, bool) {
	s.mu.Lock()
	a, ok := s.cache[id]
	s.mu.Unlock()
	if ok {
		return a, true
	}
	if _, err := os.Stat(s.path(id)); err != nil {
		fail(w, 404, "That song expired. Upload it again.")
		return a, false
	}
	if !s.acquire(w) {
		return a, false
	}
	defer s.release()
	a, _, err := s.analysis(id)
	if err != nil {
		fail(w, 422, err.Error())
		return a, false
	}
	return a, true
}

// ---- background stem/beat analysis ----

const (
	maxExtMs  = 6 * 60 * 1000 // longer songs keep the built-in analysis
	maxQueued = 8             // songs waiting for the analyzer
)

func (s *srv) extPath(id string) string { return filepath.Join(s.dir, id+".ext.json") }

// loadExt returns the analyzer result for id if one was produced (and is valid), else nil.
func (s *srv) loadExt(id string) *glyph.External {
	b, err := os.ReadFile(s.extPath(id))
	if err != nil {
		return nil
	}
	e, err := glyph.ParseExternal(b)
	if err != nil {
		return nil
	}
	return e
}

// extState: off | running | done | failed.
func (s *srv) extState(id string) string {
	if s.loadExt(id) != nil {
		return "done"
	}
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	if st, ok := s.jobs[id]; ok {
		return st
	}
	return "off"
}

// startExt launches the analyzer for id if configured, not yet done and not already running.
func (s *srv) startExt(id string, durMs int) string {
	if len(s.analyzer) == 0 || durMs > maxExtMs {
		return "off"
	}
	if st := s.extState(id); st == "done" || st == "running" {
		return st
	}
	s.jobMu.Lock()
	queued := 0
	for _, st := range s.jobs {
		if st == "running" {
			queued++
		}
	}
	if queued >= maxQueued { // the analyzer does one song at a time; don't let a flood of uploads queue for hours
		s.jobMu.Unlock()
		return "off"
	}
	s.jobs[id] = "running" // a failed run is retried when the song is uploaded again
	s.jobMu.Unlock()
	go func() {
		s.extSem <- struct{}{}
		defer func() { <-s.extSem }()
		ctx, cancel := context.WithTimeout(context.Background(), s.extTime)
		defer cancel()
		tmp := s.extPath(id) + ".tmp"
		defer os.Remove(tmp)
		start := time.Now()
		cmd := exec.CommandContext(ctx, s.analyzer[0], append(append([]string{}, s.analyzer[1:]...), s.path(id), tmp)...)
		out, err := cmd.CombinedOutput()
		if err == nil {
			var b []byte
			if b, err = os.ReadFile(tmp); err == nil {
				if _, err = glyph.ParseExternal(b); err == nil {
					err = os.Rename(tmp, s.extPath(id))
				}
			}
		}
		s.jobMu.Lock()
		defer s.jobMu.Unlock()
		if err != nil {
			tail := string(out)
			if len(tail) > 600 {
				tail = tail[len(tail)-600:]
			}
			log.Printf("analyzer %s failed after %s: %v\n%s", id, time.Since(start).Round(time.Second), err, tail)
			s.jobs[id] = "failed"
			return
		}
		log.Printf("analyzer %s done in %s", id, time.Since(start).Round(time.Second))
		delete(s.jobs, id)
	}()
	return "running"
}

func (s *srv) analysisStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idRe.MatchString(id) {
		fail(w, 400, "bad id")
		return
	}
	st := s.extState(id)
	out := map[string]any{"state": st}
	if st == "done" {
		a, ok := s.cachedAnalysis(w, id)
		if !ok {
			return
		}
		f := glyph.Prepare(a, glyph.Params{Ext: s.loadExt(id)})
		v := f.View()
		out["analyzer"], out["bpm"], out["beats"], out["downbeats"], out["sections"] = v.Analyzer, v.BPM, v.Beats, v.Downbeats, v.Sections
	}
	json.NewEncoder(w).Encode(out)
}

func (s *srv) audio(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idRe.MatchString(id) {
		fail(w, 400, "bad id")
		return
	}
	mime, _ := os.ReadFile(filepath.Join(s.dir, id+".mime"))
	if len(mime) == 0 {
		mime = []byte("application/octet-stream")
	}
	w.Header().Set("Content-Type", string(mime))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(w, r, s.path(id)) // handles Range requests for seeking
}

// defaultDensity matches the UI slider (150%): about what human-made tones do, one flash or so a beat per strip.
const defaultDensity = 1.5

type exportReq struct {
	ID        string        `json:"id"`
	Device    string        `json:"device"`
	Title     string        `json:"title"`
	Keep      []glyph.Range `json:"keep"`
	FadeInMs  int           `json:"fadeInMs"`
	FadeOutMs int           `json:"fadeOutMs"`
	LeadMs    int           `json:"leadMs"` // show the lights this much earlier than the audio (device/output latency), 0..250
	Blocks    []glyph.Block `json:"blocks"`
}

func (q *exportReq) valid() string {
	if !idRe.MatchString(q.ID) {
		return "bad id"
	}
	if len(q.Keep) == 0 || len(q.Keep) > maxRanges || len(q.Blocks) > maxBlocks {
		return "invalid edit list"
	}
	for _, b := range q.Blocks {
		if c := b.Curve; c != "" && c != "fade" && c != "sweep" && c != "gauge" {
			return "invalid block"
		}
	}
	total := 0
	for _, r := range q.Keep {
		if r.StartMs < 0 || r.EndMs <= r.StartMs || r.EndMs > maxSourceMs {
			return "invalid range"
		}
		total += r.EndMs - r.StartMs
	}
	if total > maxExportMs {
		return "ringtone too long (max 5 minutes)"
	}
	q.FadeInMs, q.FadeOutMs = max(0, min(q.FadeInMs, 10000)), max(0, min(q.FadeOutMs, 10000))
	q.LeadMs = max(0, min(q.LeadMs, 250))
	return ""
}

func (s *srv) export(w http.ResponseWriter, r *http.Request) {
	var q exportReq
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&q) != nil {
		fail(w, 400, "bad request")
		return
	}
	if msg := q.valid(); msg != "" {
		fail(w, 400, msg)
		return
	}
	dev := pickDevice(q.Device)
	if dev == nil {
		fail(w, 400, "Unknown phone.")
		return
	}
	if _, err := os.Stat(s.path(q.ID)); err != nil {
		fail(w, 404, "That song expired. Upload it again.")
		return
	}
	if !s.acquire(w) {
		return
	}
	defer s.release()
	out, err := os.CreateTemp(s.dir, "out-*.ogg")
	if err != nil {
		fail(w, 500, "storage error")
		return
	}
	out.Close()
	defer os.Remove(out.Name())
	frames := glyph.Render(q.Blocks, q.Keep, dev.Zones, q.LeadMs)
	title := cleanTitle(q.Title)
	if err := glyph.Export(s.path(q.ID), out.Name(), q.Keep, q.FadeInMs, q.FadeOutMs, glyph.Tags(*dev, title, frames)); err != nil {
		log.Printf("export: %v", err)
		fail(w, 422, "Export failed. Try a different selection.")
		return
	}
	w.Header().Set("Content-Type", "audio/ogg")
	w.Header().Set("Content-Disposition", `attachment; filename="glyph_ringtone.ogg"`)
	http.ServeFile(w, r, out.Name())
}

// Sweep deletes uploaded files older than maxAge (privacy + disk bound).
func Sweep(dir string, maxAge time.Duration) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > maxAge {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
