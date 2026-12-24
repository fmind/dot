package testkit

import (
	"bytes"
	"strings"
)

// TTYBuffer is an in-process bytes.Buffer that reports itself as an interactive TTY.
type TTYBuffer struct {
	bytes.Buffer
}

// IsTTY reports true to simulate an interactive terminal writer.
func (*TTYBuffer) IsTTY() bool { return true }

// TTYReader is an in-process strings.Reader that reports itself as an interactive TTY.
type TTYReader struct {
	*strings.Reader
}

// NewTTYReader returns a TTYReader backed by s.
func NewTTYReader(s string) TTYReader {
	return TTYReader{strings.NewReader(s)}
}

// IsTTY reports true to simulate an interactive terminal reader.
func (TTYReader) IsTTY() bool { return true }
