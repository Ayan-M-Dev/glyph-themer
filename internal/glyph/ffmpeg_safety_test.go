package glyph

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// An upload is untrusted: a text playlist must not make ffmpeg fetch URLs or read other local files (SSRF / LFI).
func TestFFmpegIgnoresNetworkReferencesInUploads(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer ts.Close()
	p := filepath.Join(t.TempDir(), "evil.bin")
	os.WriteFile(p, []byte("#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\n"+ts.URL+"/a.ts\n#EXT-X-ENDLIST\n"), 0o644)
	DecodePCM(p)
	if hits.Load() != 0 {
		t.Fatalf("ffmpeg fetched %d URL(s) named inside an uploaded file", hits.Load())
	}
}

// A small compressed file can hold hours of audio; decoding must stop near the 10 minute product limit.
func TestDecodeStopsAfterTheLengthLimit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "long.wav")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=8000:cl=mono", "-t", "700", "-c:a", "pcm_u8", p).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	pcm, rate, err := DecodePCM(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(pcm) / rate; got > 661 || got < 601 { // still long enough for the server to see "over 10 min" and reject
		t.Fatalf("decoded %d s of a 700 s file", got)
	}
}
