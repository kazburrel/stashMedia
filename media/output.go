package media

import (
	"bytes"
	"errors"
	"strings"
)

type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errors.New("tool output exceeded its limit")
	}
	return b.Buffer.Write(p)
}

type progressWriter struct {
	pending string
	update  func(string) error
}

func newProgressWriter(update func(string) error) *progressWriter {
	return &progressWriter{update: update}
}
func (w *progressWriter) Write(p []byte) (int, error) {
	w.pending += strings.ReplaceAll(string(p), "\r", "\n")
	for {
		line, rest, found := strings.Cut(w.pending, "\n")
		if !found {
			break
		}
		w.pending = rest
		if err := w.update(strings.TrimSpace(line)); err != nil {
			return len(p), err
		}
	}
	if len(w.pending) > 8192 {
		w.pending = ""
	}
	return len(p), nil
}
