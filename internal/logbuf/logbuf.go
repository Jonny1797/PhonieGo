// Package logbuf keeps the end of the log in memory, so that it can be
// downloaded from the web UI without writing to the box's storage.
package logbuf

import "sync"

// Buffer is an io.Writer that keeps the last Limit bytes written to it.
type Buffer struct {
	mu    sync.Mutex
	limit int
	buf   []byte
}

// New returns a buffer that keeps at most limit bytes.
func New(limit int) *Buffer { return &Buffer{limit: limit} }

// Write appends p and drops the oldest bytes beyond the limit.
func (b *Buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - b.limit; over > 0 {
		b.buf = append([]byte(nil), b.buf[over:]...)
	}
	return len(p), nil
}

// Bytes returns a copy of what is kept.
func (b *Buffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf...)
}
