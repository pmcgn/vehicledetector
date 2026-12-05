// Package web serves the health endpoint and the training frontend
// (specs/001-parking-vehicle-detection/contracts/http.md).
package web

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"fmt"
	"html/template"
	"image"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
	"vehicledetector/internal/store"
	"vehicledetector/internal/train"
)

//go:embed templates/*.html static/*
var files embed.FS

// VehicleStatus is what the status page shows per vehicle.
type VehicleStatus struct {
	Name   string
	State  detect.State
	Reason string // why the latest observation was unknown
}

// Status is the live state of the service.
type Status struct {
	Vehicles [2]VehicleStatus
	Feed     bool
	Broker   bool
}

// Service is what the pages need from the running application.
type Service interface {
	Status() Status
	// Frame returns the newest picture, or nil if the feed is lost.
	Frame() *image.RGBA
}

// Server builds the HTTP handler.
type Server struct {
	Service    Service
	Store      *store.Store
	Job        *train.Job
	Vehicles   [2]config.Vehicle
	Gates      store.Gates
	BackboneID string
	Username   string
	Password   string // empty disables the frontend
	// HeartbeatAge is the time since the main loop last made progress.
	HeartbeatAge func() time.Duration
	TrainContext context.Context
	Log          *slog.Logger

	pages *template.Template
}

var functions = template.FuncMap{
	"percent": func(correct, total int) string {
		if total == 0 {
			return "–"
		}
		return fmt.Sprintf("%.1f%% (%d/%d)", 100*float64(correct)/float64(total), correct, total)
	},
	"taken": func(id string) string {
		t, err := store.IDTime(id)
		if err != nil {
			return id
		}
		return t.Format("2006-01-02 15:04:05 UTC")
	},
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	s.pages = template.Must(template.New("").Funcs(functions).ParseFS(files, "templates/*.html"))
	if s.TrainContext == nil {
		s.TrainContext = context.Background()
	}

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", s.health)
	if s.Password == "" {
		return root // everything else is 404
	}

	ui := http.NewServeMux()
	ui.HandleFunc("GET /{$}", s.status)
	ui.HandleFunc("GET /snapshot.jpg", s.snapshot)
	ui.HandleFunc("GET /pictures", s.pictureList)
	ui.HandleFunc("POST /pictures", s.pictureSave)
	ui.HandleFunc("GET /pictures/{id}", s.picturePage)
	ui.HandleFunc("GET /pictures/{id}/image", s.pictureImage)
	ui.HandleFunc("POST /pictures/{id}/marks", s.pictureMarks)
	ui.HandleFunc("POST /pictures/{id}/delete", s.pictureDelete)
	ui.HandleFunc("GET /training", s.training)
	ui.HandleFunc("POST /training", s.trainingStart)
	ui.HandleFunc("POST /models/{id}/activate", s.activate)
	static, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	ui.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	root.Handle("/", s.secure(http.NewCrossOriginProtection().Handler(ui)))
	return root
}

func equal(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

// secure requires the login and sets protective headers.
func (s *Server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		userOK, passwordOK := equal(user, s.Username), equal(password, s.Password)
		if !ok || !userOK || !passwordOK {
			w.Header().Set("WWW-Authenticate", `Basic realm="vehicledetector", charset="UTF-8"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) render(w http.ResponseWriter, page string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.pages.ExecuteTemplate(w, page, data); err != nil {
		s.Log.Error("render page", "page", page, "err", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	if err == store.ErrNotFound {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	s.Log.Error("request failed", "err", err)
	http.Error(w, "request failed: "+err.Error(), http.StatusInternalServerError)
}
