package web

import (
	"image/jpeg"
	"net/http"
	"time"

	"vehicledetector/internal/detect"
	"vehicledetector/internal/store"
)

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	s.render(w, "status.html", map[string]any{
		"Status": s.Service.Status(),
		"Active": s.Store.ActiveID(),
	})
}

func (s *Server) snapshot(w http.ResponseWriter, _ *http.Request) {
	frame := s.Service.Frame()
	if frame == nil {
		http.Error(w, "the feed is lost", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_ = jpeg.Encode(w, detect.Outline(frame, s.Vehicles), &jpeg.Options{Quality: 85})
}

// pictureSave stores the current picture on the operator's request.
func (s *Server) pictureSave(w http.ResponseWriter, r *http.Request) {
	frame := s.Service.Frame()
	if frame == nil {
		http.Error(w, "the feed is lost", http.StatusServiceUnavailable)
		return
	}
	p, err := s.Store.SavePicture(frame, store.SourceManual, detect.IsNight(frame), store.SpotHash(s.Vehicles), time.Now())
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/pictures/"+p.ID, http.StatusSeeOther)
}
