package glyph

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
)

func makeWav(t *testing.T, secs string) string {
	p := filepath.Join(t.TempDir(), "in.wav")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=80:duration="+secs, "-ar", "44100", p).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return p
}

func TestDecodePCM(t *testing.T) {
	pcm, rate, err := DecodePCM(makeWav(t, "2"))
	if err != nil || rate != 44100 || len(pcm) < 88000 || len(pcm) > 88400 {
		t.Fatalf("len=%d rate=%d err=%v", len(pcm), rate, err)
	}
}

func TestExportOggCarriesFramesAndTrimsCuts(t *testing.T) {
	in := makeWav(t, "4")
	out := filepath.Join(t.TempDir(), "o.ogg")
	keep := []Range{{0, 1000}, {2000, 3000}}
	bl := []Block{{Zone: 0, StartMs: 2100, EndMs: 2200, Level: 1}}
	frames := Render(bl, keep, 36, 0)
	if err := Export(in, out, keep, 100, 100, Tags(Phone3a, "t", frames)); err != nil {
		t.Fatal(err)
	}
	b, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration:stream=codec_name:stream_tags=AUTHOR,COMPOSER,CUSTOM2", "-of", "json", out).Output()
	if err != nil {
		t.Fatal(err)
	}
	var pr struct {
		Streams []struct {
			Codec string            `json:"codec_name"`
			Tags  map[string]string `json:"tags"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	json.Unmarshal(b, &pr)
	tag := pr.Streams[0].Tags["AUTHOR"]
	if pr.Streams[0].Codec != "opus" {
		t.Fatalf("Glyph Composer needs Opus, got %s", pr.Streams[0].Codec)
	}
	if pr.Streams[0].Tags["COMPOSER"] != "v1-Asteroids Glyph Composer" || pr.Streams[0].Tags["CUSTOM2"] != "36cols" {
		t.Fatalf("tags %v", pr.Streams[0].Tags)
	}
	got, err := DecodeFrames(tag)
	if err != nil || len(got) != 120 || got[66][0] != 1023 || len(got[0]) != 36 {
		t.Fatalf("frames=%d err=%v tag len=%d", len(got), err, len(tag))
	}
	if pr.Format.Duration < "1.9" || pr.Format.Duration > "2.2" {
		t.Fatalf("duration %s want ~2s", pr.Format.Duration)
	}
}
