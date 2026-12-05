package web

import (
	"image"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
	"vehicledetector/internal/store"
	"vehicledetector/internal/train"
)

type service struct{ lost bool }

func (s *service) Status() Status {
	return Status{Vehicles: [2]VehicleStatus{{Name: "car1", State: detect.Present}, {Name: "car2", State: detect.Unknown, Reason: detect.NoModel}}}
}

func (s *service) Frame() *image.RGBA {
	if s.lost {
		return nil
	}
	return image.NewRGBA(image.Rect(0, 0, 64, 48))
}

var vehicles = [2]config.Vehicle{
	{Index: 1, Name: "car1", Spot: config.Rect{W: 0.5, H: 1}},
	{Index: 2, Name: "car2", Spot: config.Rect{X: 0.5, W: 0.5, H: 1}},
}

func newServer(t *testing.T, password string) *Server {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Server{
		Service: &service{}, Store: st, Vehicles: vehicles,
		Job: &train.Job{Store: st, Vehicles: vehicles, Log: log, NewExtractor: func() (detect.Extractor, error) {
			return nil, io.ErrUnexpectedEOF
		}},
		Gates: store.Gates{MinPictures: 200, MinAccuracy: 0.99, MaxUnknown: 0.05}, BackboneID: "b",
		Username: "admin", Password: password, Log: log,
		HeartbeatAge: func() time.Duration { return 0 },
	}
}

func do(h http.Handler, method, path, password string, form url.Values, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if password != "" {
		r.SetBasicAuth("admin", password)
	}
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestWithoutPasswordOnlyHealthIsServed(t *testing.T) {
	h := newServer(t, "").Handler()
	for _, path := range []string{"/", "/pictures", "/training", "/snapshot.jpg", "/static/mark.js"} {
		if w := do(h, "GET", path, "anything", nil); w.Code != http.StatusNotFound {
			t.Fatal(path, w.Code)
		}
	}
	if w := do(h, "GET", "/healthz", "", nil); w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
}

func TestLoginAndCrossOrigin(t *testing.T) {
	s := newServer(t, "pw")
	h := s.Handler()
	for _, password := range []string{"", "wrong"} {
		if w := do(h, "GET", "/", password, nil); w.Code != http.StatusUnauthorized {
			t.Fatal(w.Code)
		}
	}
	if w := do(h, "POST", "/pictures", "pw", nil, "Sec-Fetch-Site", "cross-site"); w.Code != http.StatusForbidden {
		t.Fatal("cross-site request accepted", w.Code)
	}
	if got, _ := s.Store.Pictures(false); len(got) != 0 {
		t.Fatal("picture saved by cross-site request")
	}
}

func TestPagesAndMarking(t *testing.T) {
	s := newServer(t, "pw")
	h := s.Handler()
	page := do(h, "GET", "/", "pw", nil)
	if page.Code != 200 || !strings.Contains(page.Body.String(), "car2") || !strings.Contains(page.Body.String(), "no_model") {
		t.Fatal(page.Code, page.Body)
	}
	if w := do(h, "GET", "/snapshot.jpg", "pw", nil); w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatal(w.Code)
	}
	saved := do(h, "POST", "/pictures", "pw", nil)
	location := saved.Header().Get("Location")
	if saved.Code != http.StatusSeeOther || !strings.HasPrefix(location, "/pictures/") {
		t.Fatal(saved.Code, location)
	}
	if w := do(h, "GET", location, "pw", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "car1") || !strings.Contains(w.Body.String(), `data-key="q"`) {
		t.Fatal(w.Code, w.Body)
	}
	if w := do(h, "GET", location+"/image", "pw", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := do(h, "GET", "/pictures", "pw", nil); !strings.Contains(w.Body.String(), location) {
		t.Fatal("not listed")
	}
	if w := do(h, "POST", location+"/marks", "pw", url.Values{"mark1": {"bogus"}}); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := do(h, "POST", location+"/marks", "pw", url.Values{"mark1": {"occupied"}, "mark2": {"empty"}}); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body)
	}
	marked, _ := s.Store.Pictures(true)
	if len(marked) != 1 || marked[0].Marks != [2]store.Mark{store.Occupied, store.Empty} {
		t.Fatal(marked)
	}
	if w := do(h, "GET", "/training", "pw", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "1 marked") {
		t.Fatal(w.Code, w.Body)
	}
	if w := do(h, "POST", location+"/delete", "pw", nil); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	for _, path := range []string{location, "/pictures/..%2f..%2fetc", "/pictures/nonsense/image"} {
		if w := do(h, "GET", path, "pw", nil); w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	s.Service.(*service).lost = true
	if w := do(h, "GET", "/snapshot.jpg", "pw", nil); w.Code != http.StatusServiceUnavailable {
		t.Fatal(w.Code)
	}
}

func TestActivationIsRefusedForUnqualifiedModels(t *testing.T) {
	s := newServer(t, "pw")
	h := s.Handler()
	n := detect.FeatureLen
	lr := &detect.LogReg{Mean: make([]float64, n), Scale: make([]float64, n), Weights: make([]float64, n)}
	good := store.Tally{DayCorrect: 99, DayDecided: 99, NightCorrect: 99, NightDecided: 99, Total: 198}
	m := &store.Model{
		ID: store.NewID(time.Now()), Spots: [2]*detect.LogReg{lr, lr}, BackboneID: "b", SpotHash: store.SpotHash(vehicles),
		Metrics: store.Metrics{Pictures: 10, Days: 2, Cases: [4]bool{true, true, true, true}, Spots: [2]store.Tally{good, good}},
	}
	if err := s.Store.SaveModel(m); err != nil {
		t.Fatal(err)
	}
	w := do(h, "POST", "/models/"+m.ID+"/activate", "pw", nil)
	if w.Code != http.StatusConflict || s.Store.ActiveID() != "" || !strings.Contains(w.Body.String(), "10 pictures") {
		t.Fatal(w.Code, w.Body)
	}
	if page := do(h, "GET", "/training", "pw", nil); !strings.Contains(page.Body.String(), "Cannot be activated") {
		t.Fatal(page.Body)
	}
	m.Metrics.Pictures = 200
	if err := s.Store.SaveModel(m); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "POST", "/models/"+m.ID+"/activate", "pw", nil); w.Code != http.StatusSeeOther || s.Store.ActiveID() != m.ID {
		t.Fatal(w.Code, w.Body)
	}
}
