// Package state decides which state is published for each vehicle
// (data-model.md Published state).
package state

import (
	"time"

	"vehicledetector/internal/detect"
)

// tolerance absorbs timer jitter: observations 5 s apart must confirm after 10 s.
const tolerance = 200 * time.Millisecond

type vehicle struct {
	published detect.State
	candidate detect.State // "" when no change is pending
	since     time.Time
}

// Machine confirms observations before they become published states.
type Machine struct {
	period   time.Duration
	vehicles [2]vehicle
}

// New returns a machine with both vehicles unknown.
func New(confirm time.Duration) *Machine {
	m := &Machine{period: confirm}
	for i := range m.vehicles {
		m.vehicles[i].published = detect.Unknown
	}
	return m
}

// State returns the published state of vehicle i (0 or 1).
func (m *Machine) State(i int) detect.State { return m.vehicles[i].published }

// Observe records one analysis result and reports whether the published state changed.
func (m *Machine) Observe(i int, obs detect.State, now time.Time) bool {
	v := &m.vehicles[i]
	switch {
	case obs == v.published:
		v.candidate = ""
	case obs != v.candidate:
		v.candidate, v.since = obs, now
	case now.Sub(v.since) >= m.period-tolerance:
		v.published, v.candidate = obs, ""
		return true
	}
	return false
}

// ForceUnknown sets both vehicles to unknown at once, for a lost feed, a missing
// model or shutdown. It reports which published states changed.
func (m *Machine) ForceUnknown() (changed [2]bool) {
	for i := range m.vehicles {
		changed[i] = m.vehicles[i].published != detect.Unknown
		m.vehicles[i] = vehicle{published: detect.Unknown}
	}
	return changed
}
