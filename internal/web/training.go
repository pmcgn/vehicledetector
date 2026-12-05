package web

import (
	"errors"
	"net/http"

	"vehicledetector/internal/store"
	"vehicledetector/internal/train"
)

type counts struct {
	Name  string
	Day   map[string]int // keyed by mark; templates index with strings
	Night map[string]int
}

type modelView struct {
	*store.Model
	Active  bool
	Problem string // why it cannot be activated; empty if it can
}

type spotMetrics struct {
	Name string
	store.Tally
}

func (v modelView) PerSpot(vehicles [2]string) []spotMetrics {
	return []spotMetrics{{vehicles[0], v.Metrics.Spots[0]}, {vehicles[1], v.Metrics.Spots[1]}}
}

func (s *Server) names() [2]string {
	return [2]string{s.Vehicles[0].Name, s.Vehicles[1].Name}
}

func (s *Server) training(w http.ResponseWriter, _ *http.Request) {
	pictures, err := s.Store.Pictures(true)
	if err != nil {
		s.fail(w, err)
		return
	}
	var spots [2]counts
	for i := range spots {
		spots[i] = counts{Name: s.Vehicles[i].Name, Day: map[string]int{}, Night: map[string]int{}}
		for _, p := range pictures {
			if p.Night {
				spots[i].Night[string(p.Marks[i])]++
			} else {
				spots[i].Day[string(p.Marks[i])]++
			}
		}
	}
	models, err := s.Store.Models()
	if err != nil {
		s.fail(w, err)
		return
	}
	active := s.Store.ActiveID()
	var views []modelView
	for _, m := range models {
		v := modelView{Model: m, Active: m.ID == active}
		if err := m.Usable(s.BackboneID, store.SpotHash(s.Vehicles), s.Gates, s.names()); err != nil {
			v.Problem = err.Error()
		}
		views = append(views, v)
	}
	s.render(w, "training.html", map[string]any{
		"Marked": len(pictures),
		"Spots":  spots,
		"Job":    s.Job.Status(),
		"Models": views,
		"Names":  s.names(),
		"Gates":  s.Gates,
	})
}

func (s *Server) trainingStart(w http.ResponseWriter, r *http.Request) {
	// The training outlives the request, so it uses the service's context.
	if err := s.Job.Start(s.TrainContext); err != nil {
		if errors.Is(err, train.ErrBusy) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/training", http.StatusSeeOther)
}

func (s *Server) activate(w http.ResponseWriter, r *http.Request) {
	m, err := s.Store.Model(r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := m.Usable(s.BackboneID, store.SpotHash(s.Vehicles), s.Gates, s.names()); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err := s.Store.SetActive(m.ID); err != nil {
		s.fail(w, err)
		return
	}
	s.Log.Info("model activated", "model", m.ID)
	http.Redirect(w, r, "/training", http.StatusSeeOther)
}
