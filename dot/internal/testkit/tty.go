package testkit

import "bytes"

// TTYBuffer is an in-process bytes.Buffer that reports itself as an interactive TTY.
type TTYBuffer struct {
	bytes.Buffer
}

// IsTTY reports true to simulate an interactive terminal writer.
func (*TTYBuffer) IsTTY() bool { return true }
