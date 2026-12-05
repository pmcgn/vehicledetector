package train

import (
	"fmt"
	"slices"

	"vehicledetector/internal/detect"
	"vehicledetector/internal/store"
)

const maxFolds = 5

// Sample is one marked picture reduced to features.
type Sample struct {
	Day      string // calendar day, UTC
	Night    bool
	Marks    [2]store.Mark
	Features [2][]float32
	Dark     [2]bool // the crop fails the darkness check
}

func usable(m store.Mark) bool { return m == store.Occupied || m == store.Empty }

// Describe counts pictures, days and presence cases. Only pictures with both
// spots marked occupied or empty count.
func Describe(samples []Sample) store.Metrics {
	var m store.Metrics
	days := map[string]bool{}
	for _, s := range samples {
		if !usable(s.Marks[0]) || !usable(s.Marks[1]) {
			continue
		}
		m.Pictures++
		days[s.Day] = true
		c := 0
		if s.Marks[0] == store.Occupied {
			c |= 1
		}
		if s.Marks[1] == store.Occupied {
			c |= 2
		}
		m.Cases[c] = true
	}
	m.Days = len(days)
	return m
}

// score adds the result of one classifier on one sample to a tally.
func score(t *store.Tally, model *detect.LogReg, s Sample, spot int, minConfidence float64) {
	if !usable(s.Marks[spot]) {
		return
	}
	t.Total++
	obs := detect.UnknownBecause(detect.Dark)
	if !s.Dark[spot] {
		obs = detect.Decide(model.Probability(s.Features[spot]), minConfidence)
	}
	if obs.State == detect.Unknown {
		t.Unknown++
		return
	}
	correct := 0
	if (obs.State == detect.Present) == (s.Marks[spot] == store.Occupied) {
		correct = 1
	}
	if s.Night {
		t.NightDecided++
		t.NightCorrect += correct
	} else {
		t.DayDecided++
		t.DayCorrect += correct
	}
}

// fitSpot trains on the samples accepted by keep; dark crops are never used.
func fitSpot(samples []Sample, spot int, keep func(Sample) bool) (*detect.LogReg, error) {
	var x [][]float32
	var y []bool
	var occupied, empty int
	for _, s := range samples {
		if !usable(s.Marks[spot]) || s.Dark[spot] || !keep(s) {
			continue
		}
		x = append(x, s.Features[spot])
		y = append(y, s.Marks[spot] == store.Occupied)
		if s.Marks[spot] == store.Occupied {
			occupied++
		} else {
			empty++
		}
	}
	if occupied == 0 {
		return nil, fmt.Errorf("no occupied examples")
	}
	if empty == 0 {
		return nil, fmt.Errorf("no empty examples")
	}
	return Fit(x, y)
}

func daysOf(samples []Sample) []string {
	var days []string
	for _, s := range samples {
		if usable(s.Marks[0]) || usable(s.Marks[1]) {
			days = append(days, s.Day)
		}
	}
	slices.Sort(days)
	return slices.Compact(days)
}

// CrossValidate evaluates with whole days held out, so that nearly identical
// pictures never appear on both sides (research.md §5).
func CrossValidate(samples []Sample, names [2]string, minConfidence float64) (store.Metrics, error) {
	m := Describe(samples)
	days := daysOf(samples)
	if len(days) < store.MinDays {
		return m, fmt.Errorf("marked pictures from at least %d days are needed, have %d", store.MinDays, len(days))
	}
	k := min(maxFolds, len(days))
	fold := map[string]int{}
	for i, d := range days {
		fold[d] = i % k
	}
	for f := range k {
		var held []string
		for _, d := range days {
			if fold[d] == f {
				held = append(held, d)
			}
		}
		for spot := range 2 {
			model, err := fitSpot(samples, spot, func(s Sample) bool { return fold[s.Day] != f })
			if err != nil {
				return m, fmt.Errorf("%s: %w when holding out %v", names[spot], err, held)
			}
			for _, s := range samples {
				if fold[s.Day] == f {
					score(&m.Spots[spot], model, s, spot, minConfidence)
				}
			}
		}
	}
	return m, nil
}

// Build cross-validates and then fits the final classifiers on all samples.
func Build(samples []Sample, names [2]string, minConfidence float64) ([2]*detect.LogReg, store.Metrics, error) {
	var models [2]*detect.LogReg
	metrics, err := CrossValidate(samples, names, minConfidence)
	if err != nil {
		return models, metrics, err
	}
	for spot := range 2 {
		models[spot], err = fitSpot(samples, spot, func(Sample) bool { return true })
		if err != nil {
			return models, metrics, fmt.Errorf("%s: %w", names[spot], err)
		}
	}
	return models, metrics, nil
}

// Regression evaluates existing classifiers on all samples, including ones they
// were fitted on.
func Regression(samples []Sample, models [2]*detect.LogReg, minConfidence float64) store.Metrics {
	m := Describe(samples)
	for spot := range 2 {
		for _, s := range samples {
			score(&m.Spots[spot], models[spot], s, spot, minConfidence)
		}
	}
	return m
}
