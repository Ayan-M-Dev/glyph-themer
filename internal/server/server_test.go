package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func wav(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "in.wav")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=80:duration=3", "-ar", "44100", p).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return p
}

func upload(t *testing.T, h http.Handler, path string) map[string]any {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "tune.wav")
	b, _ := os.ReadFile(path)
	fw.Write(b)
	mw.Close()
	req := httptest.NewRequest("POST", "/api/analyze", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("analyze %d %s", rec.Code, rec.Body)
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func TestAnalyzeThenAudioThenExport(t *testing.T) {
	h := New(t.TempDir(), "")
	res := upload(t, h, wav(t))
	id := res["id"].(string)
	if res["durationMs"].(float64) < 2900 || len(res["blocks"].([]any)) == 0 || len(res["peaks"].([]any)) == 0 {
		t.Fatalf("bad analysis %v", res["durationMs"])
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/audio/"+id, nil))
	if rec.Code != 200 || rec.Body.Len() < 1000 {
		t.Fatalf("audio %d", rec.Code)
	}

	body, _ := json.Marshal(map[string]any{"id": id, "keep": []map[string]int{{"startMs": 0, "endMs": 1500}}, "fadeInMs": 50, "fadeOutMs": 50, "blocks": res["blocks"]})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/export", bytes.NewReader(body)))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "audio/ogg" {
		t.Fatalf("export %d %s", rec.Code, rec.Body)
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("OggS")) {
		t.Fatal("not ogg")
	}
}

func TestRejectsBadID(t *testing.T) {
	h := New(t.TempDir(), "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/audio/..%2f..%2fetc%2fpasswd", nil))
	if rec.Code != 400 && rec.Code != 404 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestRejectsNonAudio(t *testing.T) {
	h := New(t.TempDir(), "")
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "x.txt")
	io.WriteString(fw, "not audio")
	mw.Close()
	req := httptest.NewRequest("POST", "/api/analyze", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 422 {
		t.Fatalf("got %d", rec.Code)
	}
}

func post(h http.Handler, path string, v any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(v)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", path, bytes.NewReader(b)))
	return rec
}

func TestExportRejectsAbuse(t *testing.T) {
	h := New(t.TempDir(), "")
	id := upload(t, h, wav(t))["id"].(string)
	many := make([]map[string]int, 100)
	for i := range many {
		many[i] = map[string]int{"startMs": i * 10, "endMs": i*10 + 5}
	}
	cases := map[string]map[string]any{
		"too many ranges": {"id": id, "keep": many},
		"too long":        {"id": id, "keep": []map[string]int{{"startMs": 0, "endMs": 400000}}},
		"inverted":        {"id": id, "keep": []map[string]int{{"startMs": 500, "endMs": 100}}},
		"negative":        {"id": id, "keep": []map[string]int{{"startMs": -5, "endMs": 100}}},
		"no ranges":       {"id": id, "keep": []map[string]int{}},
	}
	for name, c := range cases {
		if rec := post(h, "/api/export", c); rec.Code != 400 {
			t.Errorf("%s: got %d", name, rec.Code)
		}
	}
}

func TestGenerateWithMute(t *testing.T) {
	h := New(t.TempDir(), "")
	id := upload(t, h, wav(t))["id"].(string)
	rec := post(h, "/api/generate", map[string]any{"id": id, "gains": map[string]float64{"bass": 0, "mid": 0, "high": 0}})
	var out struct{ Blocks []any }
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || len(out.Blocks) != 0 {
		t.Fatalf("%d blocks=%d", rec.Code, len(out.Blocks))
	}
}

func TestSecurityHeadersAndAudioType(t *testing.T) {
	h := New(t.TempDir(), "")
	id := upload(t, h, wav(t))["id"].(string)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/audio/"+id, nil))
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("missing headers %v", rec.Header())
	}
	if ct := rec.Header().Get("Content-Type"); len(ct) < 6 || ct[:6] != "audio/" {
		t.Fatalf("content-type %q", ct)
	}
}

func TestRateLimitAnalyze(t *testing.T) {
	h := New(t.TempDir(), "")
	got429 := false
	for i := 0; i < 15; i++ {
		req := httptest.NewRequest("POST", "/api/analyze", nil)
		req.RemoteAddr = "1.2.3.4:5555"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == 429 {
			got429 = true
		}
	}
	if !got429 {
		t.Fatal("expected 429 after burst")
	}
}

func TestSweepRemovesOldFiles(t *testing.T) {
	dir := t.TempDir()
	old, fresh := filepath.Join(dir, "old.bin"), filepath.Join(dir, "new.bin")
	os.WriteFile(old, []byte("x"), 0o644)
	os.WriteFile(fresh, []byte("x"), 0o644)
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(old, past, past)
	Sweep(dir, 24*time.Hour)
	if _, err := os.Stat(old); err == nil {
		t.Fatal("old file kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("fresh file removed")
	}
}

func uploadWith(t *testing.T, h http.Handler, path, device string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if device != "" {
		mw.WriteField("device", device)
	}
	fw, _ := mw.CreateFormFile("file", "tune.wav")
	b, _ := os.ReadFile(path)
	fw.Write(b)
	mw.Close()
	req := httptest.NewRequest("POST", "/api/analyze", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDevicesEndpointListsPhones(t *testing.T) {
	h := New(t.TempDir(), "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/devices", nil))
	var d []map[string]any
	json.Unmarshal(rec.Body.Bytes(), &d)
	if rec.Code != 200 || len(d) < 5 || d[0]["id"] != "phone3a" {
		t.Fatalf("%d %v", rec.Code, d)
	}
}

func TestAnalyzeUsesChosenPhone(t *testing.T) {
	h := New(t.TempDir(), "")
	w := wav(t)
	for id, zones := range map[string]float64{"phone3a": 36, "phone2a": 26, "phone2": 33, "phone1": 5} {
		rec := uploadWith(t, h, w, id)
		var out struct {
			Device struct {
				ID    string
				Zones float64
			}
			Blocks []struct{ Zone float64 }
		}
		json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != 200 || out.Device.ID != id || out.Device.Zones != zones {
			t.Fatalf("%s: %d %+v", id, rec.Code, out.Device)
		}
		for _, b := range out.Blocks {
			if b.Zone >= zones {
				t.Fatalf("%s: zone %v beyond %v", id, b.Zone, zones)
			}
		}
	}
	if rec := uploadWith(t, h, w, "phone99"); rec.Code != 400 {
		t.Fatalf("unknown phone: %d", rec.Code)
	}
	// default is the 3a / 3a Pro
	rec := uploadWith(t, h, w, "")
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"id":"phone3a"`)) {
		t.Fatal("default phone should be phone3a")
	}
}

func TestExportForOtherPhoneUsesItsTags(t *testing.T) {
	h := New(t.TempDir(), "")
	var up struct {
		ID     string
		Blocks []any
	}
	json.Unmarshal(uploadWith(t, h, wav(t), "phone2a").Body.Bytes(), &up)
	rec := post(h, "/api/export", map[string]any{"id": up.ID, "device": "phone2a", "keep": []map[string]int{{"startMs": 0, "endMs": 1000}}, "blocks": up.Blocks})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("v1-Pacman Glyph Composer")) {
		t.Fatal("2a file must carry the Pacman composer tag")
	}
}

func TestExportClampsAbsurdLead(t *testing.T) {
	h := New(t.TempDir(), "")
	var up struct {
		ID     string
		Blocks []any
	}
	json.Unmarshal(uploadWith(t, h, wav(t), "phone3a").Body.Bytes(), &up)
	for _, lead := range []int{-500, 100000} {
		rec := post(h, "/api/export", map[string]any{"id": up.ID, "device": "phone3a", "leadMs": lead, "keep": []map[string]int{{"startMs": 0, "endMs": 1000}}, "blocks": up.Blocks})
		if rec.Code != 200 {
			t.Fatalf("lead %d: %d %s", lead, rec.Code, rec.Body)
		}
	}
}

func TestCleanTitleStripsControlChars(t *testing.T) {
	for in, want := range map[string]string{
		"Song\r\nINJECT=1": "SongINJECT=1", "  spaced  ": "spaced", "": "Glyph Themer", "\x00\x01": "Glyph Themer",
	} {
		if got := cleanTitle(in); got != want {
			t.Errorf("%q -> %q want %q", in, got, want)
		}
	}
	if got := cleanTitle(strings.Repeat("a", 200)); len(got) != 80 {
		t.Errorf("len %d", len(got))
	}
}

func TestClientIPHonoursProxyOnlyWhenTrusted(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if got := clientIP(r, false); got != "10.0.0.1" {
		t.Fatalf("untrusted: %s (a spoofed header must be ignored)", got)
	}
	if got := clientIP(r, true); got != "203.0.113.9" {
		t.Fatalf("trusted: %s (use the entry the proxy appended)", got)
	}
}

// ---- external analyzer (stems + beat model) ----

// fakeAnalyzer writes a fixed analyzer result to its second argument.
func fakeAnalyzer(t *testing.T, fail bool) string {
	p := filepath.Join(t.TempDir(), "fake.sh")
	body := `#!/bin/sh
sleep 0.2
cat > "$2" <<'JSON'
{"version":1,"analyzer":"fake","durationMs":3000,"bpm":90,"beats":[0,666,1333,2000,2666],"downbeats":[0,2666],
"notes":[{"startMs":500,"endMs":900,"band":"bass","strength":0.9}]}
JSON
`
	if fail {
		body = "#!/bin/sh\necho boom >&2\nexit 3\n"
	}
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func status(t *testing.T, h http.Handler, id string) map[string]any {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/analysis/"+id, nil))
	if rec.Code != 200 {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func waitState(t *testing.T, h http.Handler, id, want string) map[string]any {
	for i := 0; i < 100; i++ {
		if st := status(t, h, id); st["state"] == want {
			return st
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("never reached %s: %v", want, status(t, h, id))
	return nil
}

func TestExternalAnalyzerUpgradesAnalysisInBackground(t *testing.T) {
	h := NewWith(t.TempDir(), "", Options{Analyzer: fakeAnalyzer(t, false)})
	res := upload(t, h, wav(t))
	id := res["id"].(string)
	if res["external"] != "running" || res["analyzer"] != "builtin" {
		t.Fatalf("analyze should return at once with the built-in analysis: %v %v", res["external"], res["analyzer"])
	}
	st := waitState(t, h, id, "done")
	if st["analyzer"] != "fake" || st["bpm"].(float64) != 90 || len(st["beats"].([]any)) != 5 {
		t.Fatalf("%v", st)
	}
	rec := post(h, "/api/generate", map[string]any{"id": id, "device": "phone3a"})
	var g struct {
		Blocks   []map[string]any `json:"blocks"`
		Analyzer string           `json:"analyzer"`
		BPM      float64          `json:"bpm"`
	}
	json.Unmarshal(rec.Body.Bytes(), &g)
	if g.Analyzer != "fake" || g.BPM != 90 || len(g.Blocks) == 0 || g.Blocks[0]["startMs"].(float64) != 500 {
		t.Fatalf("generate should now use the analyzer's note: %s", rec.Body)
	}
	rec = post(h, "/api/generate", map[string]any{"id": id, "device": "phone3a", "tempoScale": 2})
	json.Unmarshal(rec.Body.Bytes(), &g)
	if g.BPM != 180 {
		t.Fatalf("tempo fix should double the bpm, got %v", g.BPM)
	}
}

func TestExternalAnalyzerFailureFallsBack(t *testing.T) {
	h := NewWith(t.TempDir(), "", Options{Analyzer: fakeAnalyzer(t, true)})
	id := upload(t, h, wav(t))["id"].(string)
	waitState(t, h, id, "failed")
	if rec := post(h, "/api/generate", map[string]any{"id": id, "device": "phone3a"}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"analyzer":"builtin"`) {
		t.Fatalf("generate should keep working on the built-in analysis: %d %s", rec.Code, rec.Body)
	}
}

func TestNoAnalyzerConfiguredMeansOff(t *testing.T) {
	h := New(t.TempDir(), "")
	res := upload(t, h, wav(t))
	if res["external"] != "off" {
		t.Fatalf("%v", res["external"])
	}
	if st := status(t, h, res["id"].(string)); st["state"] != "off" {
		t.Fatalf("%v", st)
	}
}

func TestStatusRejectsBadID(t *testing.T) {
	rec := httptest.NewRecorder()
	New(t.TempDir(), "").ServeHTTP(rec, httptest.NewRequest("GET", "/api/analysis/../etc", nil))
	if rec.Code == 200 {
		t.Fatal("bad id accepted")
	}
}

func TestAPanicInOneRequestAnswers500(t *testing.T) {
	h := logged(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/x", nil))
	if rec.Code != 500 {
		t.Fatalf("got %d", rec.Code)
	}
}
