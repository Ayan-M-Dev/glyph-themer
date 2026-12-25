package server

import (
	"hash"
	"io"
)

func ioCopy(dst io.Writer, src io.Reader, h hash.Hash) (int64, error) {
	return io.Copy(io.MultiWriter(dst, h), src)
}
