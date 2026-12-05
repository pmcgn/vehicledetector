package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	age := time.Second
	s := newServer(t, "pw")
	s.HeartbeatAge = func() time.Duration { return age }
	h := s.Handler()
	get := func() (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
		return w.Code, w.Body.String()
	}
	// A lost feed and broker do not matter, and no login is needed.
	s.Service.(*service).lost = true
	if code, body := get(); code != http.StatusOK || body != "ok" {
		t.Fatal(code, body)
	}
	age = 31 * time.Second // stalled main loop: visible well within 60 s
	if code, body := get(); code != http.StatusServiceUnavailable || body != "stalled" {
		t.Fatal(code, body)
	}
}
