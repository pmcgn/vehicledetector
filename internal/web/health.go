package web

import (
	"io"
	"net/http"
	"time"
)

// StaleAfter is how long the main loop may be silent before it counts as hung.
const StaleAfter = 30 * time.Second

// health reports only whether the main loop makes progress. Feed and broker
// outages do not matter: a restart would not help. Nothing else is revealed.
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if s.HeartbeatAge() > StaleAfter {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, "stalled")
		return
	}
	_, _ = io.WriteString(w, "ok")
}
