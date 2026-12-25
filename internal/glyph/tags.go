package glyph

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"strconv"
	"strings"
)

// zb64 = base64 (unpadded) of zlib best-compression: the encoding Nothing's AUTHOR and CUSTOM1 tags use.
func zb64(b []byte) string {
	var buf bytes.Buffer
	w, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	w.Write(b)
	w.Close()
	return base64.RawStdEncoding.EncodeToString(buf.Bytes())
}

func unzb64(s string) ([]byte, error) {
	s = strings.Join(strings.Fields(s), "") // tolerate wrapped lines
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil, err
	}
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

// EncodeFrames is the AUTHOR tag: one CSV row per 60fps frame, each value followed by a comma,
// CRLF line endings including after the last row.
func EncodeFrames(f [][]int) string {
	var sb strings.Builder
	for _, row := range f {
		for _, v := range row {
			sb.WriteString(strconv.Itoa(v))
			sb.WriteByte(',')
		}
		sb.WriteString("\r\n")
	}
	return zb64([]byte(sb.String()))
}

func DecodeFrames(s string) ([][]int, error) {
	txt, err := unzb64(s)
	if err != nil {
		return nil, err
	}
	var out [][]int
	for _, line := range strings.Split(string(txt), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		var row []int
		for _, c := range strings.Split(strings.TrimRight(line, ","), ",") {
			v, err := strconv.Atoi(c)
			if err != nil {
				return nil, err
			}
			row = append(row, v)
		}
		out = append(out, row)
	}
	return out, nil
}

// TimelineDots is the CUSTOM1 tag: "ms-id," each time a strip switches on, so Glyph Composer
// can show dots on its timeline.
func TimelineDots(f [][]int, d Device) string {
	var sb strings.Builder
	on := make([]bool, len(d.Groups))
	for t, row := range f {
		for gi, g := range d.Groups {
			lit := false
			for z := g.Start; z < g.Start+g.Count && z < len(row); z++ {
				if row[z] > 0 {
					lit = true
					break
				}
			}
			if lit && !on[gi] {
				sb.WriteString(strconv.Itoa((t*1000 + FPS/2) / FPS))
				sb.WriteByte('-')
				sb.WriteString(strconv.Itoa(g.CustomID))
				sb.WriteByte(',')
			}
			on[gi] = lit
		}
	}
	return zb64([]byte(sb.String()))
}

// Tags returns every tag Glyph Composer requires to import a file, in a stable order.
func Tags(d Device, title string, f [][]int) [][2]string {
	return [][2]string{
		{"TITLE", title},
		{"ALBUM", "Glyph Themer"},
		{"AUTHOR", EncodeFrames(f)},
		{"COMPOSER", d.Composer},
		{"CUSTOM1", TimelineDots(f, d)},
		{"CUSTOM2", d.Cols},
	}
}
