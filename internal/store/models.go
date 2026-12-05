package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
)

// MinDays is the number of calendar days the pictures must come from.
const MinDays = 2

const activeFile = "active"

// Tally counts evaluation decisions for one spot.
type Tally struct {
	DayCorrect   int `json:"day_correct"`
	DayDecided   int `json:"day_decided"`
	NightCorrect int `json:"night_correct"`
	NightDecided int `json:"night_decided"`
	Unknown      int `json:"unknown"`
	Total        int `json:"total"`
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// DayAccuracy is the share of correct decisions on day pictures.
func (t Tally) DayAccuracy() float64 { return ratio(t.DayCorrect, t.DayDecided) }

// NightAccuracy is the share of correct decisions on night pictures.
func (t Tally) NightAccuracy() float64 { return ratio(t.NightCorrect, t.NightDecided) }

// UnknownRate is the share of unknown results.
func (t Tally) UnknownRate() float64 { return ratio(t.Unknown, t.Total) }

// Metrics describes an evaluation. Cases are indexed by bit 0 = vehicle 1
// occupied, bit 1 = vehicle 2 occupied.
type Metrics struct {
	Pictures int      `json:"pictures"` // both spots marked occupied or empty
	Days     int      `json:"days"`
	Cases    [4]bool  `json:"cases"`
	Spots    [2]Tally `json:"spots"`
}

// Gates are the activation targets.
type Gates struct {
	MinPictures int
	MinAccuracy float64
	MaxUnknown  float64
}

// GatesFrom takes the targets in force from the configuration.
func GatesFrom(c *config.Config) Gates {
	return Gates{c.EvalMinPictures, c.EvalMinAccuracy, c.EvalMaxUnknown}
}

// Check returns one message per missed target; none means qualified. Targets
// apply to each spot on its own, never to pooled figures.
func (g Gates) Check(m Metrics, names [2]string) []string {
	var out []string
	if m.Pictures < g.MinPictures {
		out = append(out, fmt.Sprintf("only %d pictures with both spots marked, need %d", m.Pictures, g.MinPictures))
	}
	if m.Days < MinDays {
		out = append(out, fmt.Sprintf("pictures from %d day(s), need %d", m.Days, MinDays))
	}
	caseNames := [4]string{"both spots empty", "only " + names[0], "only " + names[1], "both vehicles"}
	for i, seen := range m.Cases {
		if !seen {
			out = append(out, "no picture with "+caseNames[i])
		}
	}
	for i, t := range m.Spots {
		check := func(period string, correct, decided int) {
			switch {
			case decided == 0:
				out = append(out, fmt.Sprintf("%s: no decided %s pictures", names[i], period))
			case ratio(correct, decided) < g.MinAccuracy:
				out = append(out, fmt.Sprintf("%s: %s accuracy %.2f%% below %.2f%%", names[i], period, 100*ratio(correct, decided), 100*g.MinAccuracy))
			}
		}
		check("day", t.DayCorrect, t.DayDecided)
		check("night", t.NightCorrect, t.NightDecided)
		if t.UnknownRate() > g.MaxUnknown {
			out = append(out, fmt.Sprintf("%s: unknown rate %.2f%% above %.2f%%", names[i], 100*t.UnknownRate(), 100*g.MaxUnknown))
		}
	}
	return out
}

// Model is a trained model (data-model.md Model). Whether it is qualified is not
// stored: it is computed from Metrics against the gates in force.
type Model struct {
	ID         string            `json:"id"`
	Spots      [2]*detect.LogReg `json:"spots"`
	BackboneID string            `json:"backbone_id"`
	SpotHash   string            `json:"spot_hash"`
	Metrics    Metrics           `json:"metrics"`
}

// Usable returns why a model cannot be active, or nil.
func (m *Model) Usable(backboneID, spotHash string, g Gates, names [2]string) error {
	if m.BackboneID != backboneID {
		return errors.New("model was trained with another backbone")
	}
	if m.SpotHash != spotHash {
		return errors.New("model was trained for other parking spots")
	}
	for _, s := range m.Spots {
		if !s.Valid(detect.FeatureLen) {
			return errors.New("model file is incomplete")
		}
	}
	if failures := g.Check(m.Metrics, names); len(failures) > 0 {
		return fmt.Errorf("model misses targets: %s", strings.Join(failures, "; "))
	}
	return nil
}

// SpotHash identifies the configured vehicles' spots.
func SpotHash(v [2]config.Vehicle) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s %v|%s %v", v[0].Name, v[0].Spot, v[1].Name, v[1].Spot))
	return hex.EncodeToString(sum[:8])
}

func (s *Store) modelPath(id string) string {
	return filepath.Join(s.dir, modelsDir, id+".json")
}

// SaveModel stores a model.
func (s *Store) SaveModel(m *Model) error {
	if !ValidID(m.ID) {
		return fmt.Errorf("invalid model id %q", m.ID)
	}
	return writeJSON(s.modelPath(m.ID), m)
}

// Model loads a model.
func (s *Store) Model(id string) (*Model, error) {
	if !ValidID(id) {
		return nil, ErrNotFound
	}
	m := &Model{}
	if err := readJSON(s.modelPath(id), m); err != nil {
		return nil, err
	}
	return m, nil
}

// Models lists all models, newest first.
func (s *Store) Models() ([]*Model, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, modelsDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Model
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			if m, err := s.Model(id); err == nil {
				out = append(out, m)
			}
		}
	}
	slices.SortFunc(out, func(a, b *Model) int { return strings.Compare(b.ID, a.ID) })
	return out, nil
}

// SetActive points models/active at a model.
func (s *Store) SetActive(id string) error {
	if _, err := s.Model(id); err != nil {
		return err
	}
	return WriteAtomic(filepath.Join(s.dir, modelsDir, activeFile), []byte(id))
}

// ActiveID returns the id of the active model, or "".
func (s *Store) ActiveID() string {
	data, err := os.ReadFile(filepath.Join(s.dir, modelsDir, activeFile))
	id := strings.TrimSpace(string(data))
	if err != nil || !ValidID(id) {
		return ""
	}
	return id
}
