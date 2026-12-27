package glyph

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"time"
)

// DecodePCM decodes any ffmpeg-readable file to mono float32 at 44.1kHz.
// FFmpegTimeout bounds every ffmpeg run so a bad file can't pin a worker.
var FFmpegTimeout = 90 * time.Second

func run(args ...string) *exec.Cmd {
	ctx, cancel := context.WithTimeout(context.Background(), FFmpegTimeout)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Cancel = func() error { cancel(); return cmd.Process.Kill() }
	cmd.WaitDelay = time.Second
	return cmd
}

func DecodePCM(path string) ([]float32, int, error) {
	out, err := run("-v", "error", "-protocol_whitelist", "file", "-i", path, "-t", "660", "-f", "f32le", "-ac", "1", "-ar", "44100", "-").Output()
	if err != nil {
		return nil, 0, fmt.Errorf("decode: %w", err)
	}
	pcm := make([]float32, len(out)/4)
	r := bytes.NewReader(out)
	for i := range pcm {
		var u uint32
		binary.Read(r, binary.LittleEndian, &u)
		pcm[i] = math.Float32frombits(u)
	}
	return pcm, 44100, nil
}

// Peaks reduces PCM to n absolute-peak bins for waveform drawing.
func Peaks(pcm []float32, n int) []float32 {
	out := make([]float32, n)
	if len(pcm) == 0 {
		return out
	}
	for i := range out {
		lo, hi := i*len(pcm)/n, (i+1)*len(pcm)/n
		for _, v := range pcm[lo:hi] {
			if a := float32(math.Abs(float64(v))); a > out[i] {
				out[i] = a
			}
		}
	}
	return out
}

// Export cuts/joins keep ranges, applies fades and writes an Ogg Vorbis file with the
// Glyph tags (see Tags). fades are in ms.
func Export(src, dst string, keep []Range, fadeInMs, fadeOutMs int, tags [][2]string) error {
	if len(keep) == 0 {
		return fmt.Errorf("nothing to export")
	}
	var f strings.Builder
	total := 0
	for i, r := range keep {
		if r.EndMs <= r.StartMs {
			return fmt.Errorf("bad range %v", r)
		}
		fmt.Fprintf(&f, "[0:a]atrim=start=%.3f:end=%.3f,asetpts=PTS-STARTPTS[a%d];", float64(r.StartMs)/1000, float64(r.EndMs)/1000, i)
		total += r.EndMs - r.StartMs
	}
	for i := range keep {
		fmt.Fprintf(&f, "[a%d]", i)
	}
	fmt.Fprintf(&f, "concat=n=%d:v=0:a=1,afade=t=in:d=%.3f,afade=t=out:st=%.3f:d=%.3f",
		len(keep), float64(fadeInMs)/1000, math.Max(0, float64(total-fadeOutMs)/1000), float64(fadeOutMs)/1000)
	// Glyph Composer only imports Opus audio in an Ogg container.
	args := []string{"-v", "error", "-y", "-protocol_whitelist", "file", "-i", src, "-filter_complex", f.String(), "-c:a", "libopus", "-b:a", "128k", "-ac", "2", "-ar", "48000", "-f", "ogg"}
	for _, kv := range tags {
		args = append(args, "-metadata", kv[0]+"="+kv[1])
	}
	out, err := run(append(args, dst)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %v: %s", err, out)
	}
	return nil
}
