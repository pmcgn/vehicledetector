package train

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
	"vehicledetector/internal/store"
)

// ErrBusy means a training is already running.
var ErrBusy = errors.New("a training is already running")

// Job states (data-model.md Training job).
const (
	Idle      = "idle"
	Running   = "running"
	Succeeded = "succeeded"
	Failed    = "failed"
)

// Status describes the single training job.
type Status struct {
	State   string
	Message string
	ModelID string
}

type cached struct {
	features [2][]float32
	dark     [2]bool
}

// Job runs one training at a time.
type Job struct {
	Store         *store.Store
	Vehicles      [2]config.Vehicle
	MinConfidence float64
	// NewExtractor gives training its own inference session, so detection keeps running.
	NewExtractor func() (detect.Extractor, error)
	Log          *slog.Logger

	mu     sync.Mutex
	status Status
	cache  map[string]cached // by picture id and backbone
}

// Status returns the state of the latest job.
func (j *Job) Status() Status {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.status
	if s.State == "" {
		s.State = Idle
	}
	return s
}

func (j *Job) set(s Status) {
	j.mu.Lock()
	j.status = s
	j.mu.Unlock()
}

func (j *Job) begin() (release func(), err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.status.State == Running {
		return nil, ErrBusy
	}
	// The file lock also covers the train command run beside the service.
	release, err = lockFile(filepath.Join(j.Store.Dir(), "models", "train.lock"))
	if err != nil {
		return nil, err
	}
	j.status = Status{State: Running, Message: "starting"}
	return release, nil
}

// Start trains in the background.
func (j *Job) Start(ctx context.Context) error {
	release, err := j.begin()
	if err != nil {
		return err
	}
	go func() {
		defer release()
		_, _ = j.train(ctx)
	}()
	return nil
}

// Run trains and waits for the result.
func (j *Job) Run(ctx context.Context) (*store.Model, error) {
	release, err := j.begin()
	if err != nil {
		return nil, err
	}
	defer release()
	return j.train(ctx)
}

func (j *Job) train(ctx context.Context) (model *store.Model, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("training crashed: %v", r)
		}
		if err != nil {
			j.set(Status{State: Failed, Message: err.Error()})
			j.Log.Error("training failed", "err", err)
		}
	}()

	ex, err := j.NewExtractor()
	if err != nil {
		return nil, err
	}
	defer ex.Close()
	samples, err := j.Samples(ctx, ex)
	if err != nil {
		return nil, err
	}
	j.set(Status{State: Running, Message: fmt.Sprintf("fitting and evaluating on %d pictures", len(samples))})
	names := [2]string{j.Vehicles[0].Name, j.Vehicles[1].Name}
	spots, metrics, err := Build(samples, names, j.MinConfidence)
	if err != nil {
		return nil, err
	}
	model = &store.Model{
		ID: store.NewID(time.Now()), Spots: spots, Metrics: metrics,
		BackboneID: ex.ID(), SpotHash: store.SpotHash(j.Vehicles),
	}
	if err := j.Store.SaveModel(model); err != nil {
		return nil, err
	}
	j.set(Status{State: Succeeded, ModelID: model.ID, Message: fmt.Sprintf("trained on %d pictures", len(samples))})
	j.Log.Info("training succeeded", "model", model.ID, "pictures", len(samples))
	return model, nil
}

// Samples extracts features from all marked pictures, one picture at a time to
// bound memory. Features are cached between runs.
func (j *Job) Samples(ctx context.Context, ex detect.Extractor) ([]Sample, error) {
	pictures, err := j.Store.Pictures(true)
	if err != nil {
		return nil, err
	}
	spotHash := store.SpotHash(j.Vehicles)
	fresh := map[string]cached{}
	var out []Sample
	for n, p := range pictures {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if n%20 == 0 {
			j.mu.Lock()
			if j.status.State == Running {
				j.status.Message = fmt.Sprintf("reading picture %d of %d", n+1, len(pictures))
			}
			j.mu.Unlock()
		}
		taken, err := store.IDTime(p.ID)
		if err != nil {
			continue
		}
		key := p.ID + "/" + ex.ID() + "/" + spotHash
		j.mu.Lock()
		c, ok := j.cache[key]
		j.mu.Unlock()
		if !ok {
			img, err := j.Store.Image(p.ID)
			if err != nil {
				j.Log.Warn("skipping unreadable picture", "id", p.ID, "err", err)
				continue
			}
			for i, v := range j.Vehicles {
				crop := detect.Crop(img, v.Spot)
				c.dark[i] = detect.TooDark(crop)
				if c.features[i], err = ex.Features(crop); err != nil {
					return nil, fmt.Errorf("picture %s: %w", p.ID, err)
				}
			}
		}
		fresh[key] = c
		out = append(out, Sample{
			Day: taken.Format("2006-01-02"), Night: p.Night, Marks: p.Marks,
			Features: c.features, Dark: c.dark,
		})
	}
	j.mu.Lock()
	j.cache = fresh
	j.mu.Unlock()
	return out, nil
}
