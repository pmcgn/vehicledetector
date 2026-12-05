package app

import (
	"sync/atomic"
	"time"
)

// heartbeat records when the main loop last made progress. The health endpoint
// reads it from another goroutine.
type heartbeat struct{ last atomic.Pointer[time.Time] }

func (h *heartbeat) beat() {
	now := time.Now() // keeps the monotonic reading: clock changes do not matter
	h.last.Store(&now)
}

func (h *heartbeat) age() time.Duration {
	last := h.last.Load()
	if last == nil {
		return 0
	}
	return time.Since(*last)
}
