package detect

import (
	"fmt"
	"image"
	"log/slog"

	"vehicledetector/internal/config"
)

// Models gives the analyzer the active model. Load must reject a model that does
// not fit the backbone, the spots or the targets in force.
type Models interface {
	ActiveID() string
	Load(id string) ([2]*LogReg, error)
}

// Analyzer turns the newest picture into one observation per spot.
type Analyzer struct {
	Spots         [2]config.Rect
	MinConfidence float64
	Extractor     Extractor
	Models        Models
	Log           *slog.Logger

	checked bool
	id      string
	model   *[2]*LogReg
}

// Ready reports whether a usable model is active, (re)loading it if the active
// model changed, so activation needs no restart.
func (a *Analyzer) Ready() bool {
	id := a.Models.ActiveID()
	if a.checked && id == a.id {
		return a.model != nil
	}
	a.checked, a.id, a.model = true, id, nil
	if id == "" {
		a.Log.Warn("no active model: states are unknown")
		return false
	}
	m, err := a.Models.Load(id)
	if err != nil {
		a.Log.Error("active model cannot be used: states are unknown", "model", id, "err", err)
		return false
	}
	a.model = &m
	a.Log.Info("model loaded", "model", id)
	return true
}

// Analyze observes both spots.
func (a *Analyzer) Analyze(img *image.RGBA) [2]Observation {
	var out [2]Observation
	if !a.Ready() {
		return [2]Observation{UnknownBecause(NoModel), UnknownBecause(NoModel)}
	}
	for i, spot := range a.Spots {
		out[i] = a.analyzeSpot(img, spot, a.model[i])
	}
	return out
}

// analyzeSpot never lets a failure escape: a bad frame must not stop the service.
func (a *Analyzer) analyzeSpot(img *image.RGBA, spot config.Rect, model *LogReg) (obs Observation) {
	defer func() {
		if r := recover(); r != nil {
			a.Log.Error("analysis crashed", "err", fmt.Sprint(r))
			obs = UnknownBecause(Failed)
		}
	}()
	crop := Crop(img, spot)
	if TooDark(crop) {
		return UnknownBecause(Dark)
	}
	features, err := a.Extractor.Features(crop)
	if err != nil {
		a.Log.Error("analysis failed", "err", err)
		return UnknownBecause(Failed)
	}
	return Decide(model.Probability(features), a.MinConfidence)
}
