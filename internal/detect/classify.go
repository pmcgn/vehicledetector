package detect

import "math"

// State is the result for one spot, also used as the MQTT payload.
type State string

// The three states (data-model.md Observation and Published state).
const (
	Present State = "present"
	Absent  State = "absent"
	Unknown State = "unknown"
)

// Reasons for an unknown observation.
const (
	LowConfidence = "low_confidence"
	Dark          = "dark"
	NoModel       = "no_model"
	Failed        = "error"
	FeedLost      = "feed_lost"
)

// Observation is the result of one analysis of one spot.
type Observation struct {
	State       State
	Probability float64 // of the spot being occupied
	Reason      string  // set when State is Unknown
}

// UnknownBecause builds an unknown observation.
func UnknownBecause(reason string) Observation {
	return Observation{State: Unknown, Reason: reason}
}

// LogReg is a logistic regression on standardised features.
type LogReg struct {
	Mean    []float64 `json:"mean"`
	Scale   []float64 `json:"scale"`
	Weights []float64 `json:"weights"`
	Bias    float64   `json:"bias"`
}

// Valid reports whether the classifier fits the feature length.
func (m *LogReg) Valid(n int) bool {
	return m != nil && len(m.Mean) == n && len(m.Scale) == n && len(m.Weights) == n
}

// Probability returns the probability that the spot is occupied.
func (m *LogReg) Probability(features []float32) float64 {
	z := m.Bias
	for i, f := range features {
		z += m.Weights[i] * (float64(f) - m.Mean[i]) / m.Scale[i]
	}
	return 1 / (1 + math.Exp(-z))
}

// Decide applies the confidence threshold (research.md §3).
func Decide(p, minConfidence float64) Observation {
	switch {
	case p >= minConfidence:
		return Observation{State: Present, Probability: p}
	case p <= 1-minConfidence:
		return Observation{State: Absent, Probability: p}
	default:
		return Observation{State: Unknown, Probability: p, Reason: LowConfidence}
	}
}
