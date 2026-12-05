package app

import (
	"image"
	"log/slog"
	"sync"
	"time"

	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
	"vehicledetector/internal/feed"
	"vehicledetector/internal/state"
	"vehicledetector/internal/store"
	"vehicledetector/internal/web"
)

// sink receives published states.
type sink interface {
	SetState(i int, s detect.State)
	Connected() bool
}

// loop holds everything the main loop works on. step is called once per tick;
// Status and Frame may be called from other goroutines.
type loop struct {
	vehicles    [2]config.Vehicle
	interval    time.Duration
	feedTimeout time.Duration
	frames      *feed.Holder
	analyzer    *detect.Analyzer
	machine     *state.Machine
	publisher   sink
	capturer    *store.Capturer
	log         *slog.Logger

	nextAnalysis time.Time
	analysed     time.Time // arrival of the newest frame already analysed

	mu      sync.Mutex
	states  [2]detect.State
	reasons [2]string
}

func (l *loop) setReasons(a, b string) {
	l.mu.Lock()
	l.reasons = [2]string{a, b}
	l.mu.Unlock()
}

func (l *loop) publish(i int, why string) {
	s := l.machine.State(i)
	l.mu.Lock()
	l.states[i] = s
	l.mu.Unlock()
	l.publisher.SetState(i, s)
	l.log.Info("state changed", "vehicle", l.vehicles[i].Name, "state", string(s), "reason", why)
}

// forceUnknown applies when there is nothing to judge: no feed or no model.
func (l *loop) forceUnknown(reason string) {
	l.setReasons(reason, reason)
	for i, changed := range l.machine.ForceUnknown() {
		if changed {
			l.publish(i, reason)
		}
	}
	l.nextAnalysis = time.Time{} // analyse as soon as possible again
}

func (l *loop) step(now time.Time) {
	frame := l.frames.Fresh(now, l.feedTimeout)
	if frame == nil {
		l.forceUnknown(detect.FeedLost)
		return
	}
	ready := l.analyzer.Ready()
	if !ready {
		l.forceUnknown(detect.NoModel)
	}
	// Each picture counts once: one stuck picture must never confirm a change.
	analyse := ready && !now.Before(l.nextAnalysis) && frame.Arrived.After(l.analysed)
	capture := l.capturer.Due(now)
	if !analyse && !capture {
		return
	}
	img := frame.Image()
	if analyse {
		l.analysed = frame.Arrived
		// The margin keeps a 1 s ticker from stretching the interval by a tick.
		l.nextAnalysis = now.Add(l.interval - 200*time.Millisecond)
		l.observe(img, now)
	}
	if capture {
		l.capturer.Save(img, store.SourceInterval, detect.IsNight(img), now)
	}
}

func (l *loop) observe(img *image.RGBA, now time.Time) {
	observations := l.analyzer.Analyze(img)
	l.setReasons(observations[0].Reason, observations[1].Reason)
	var changed bool
	for i, o := range observations {
		l.log.Debug("observation", "vehicle", l.vehicles[i].Name, "state", string(o.State), "probability", o.Probability, "reason", o.Reason)
		if l.machine.Observe(i, o.State, now) {
			l.publish(i, o.Reason)
			changed = true
		}
	}
	if changed {
		l.capturer.Save(img, store.SourceStateChange, detect.IsNight(img), now)
	}
}

// Status implements web.Service.
func (l *loop) Status() web.Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	var s web.Status
	for i, v := range l.vehicles {
		s.Vehicles[i] = web.VehicleStatus{Name: v.Name, State: l.states[i], Reason: l.reasons[i]}
	}
	s.Feed = l.frames.Fresh(time.Now(), l.feedTimeout) != nil
	s.Broker = l.publisher.Connected()
	return s
}

// Frame implements web.Service.
func (l *loop) Frame() *image.RGBA {
	f := l.frames.Fresh(time.Now(), l.feedTimeout)
	if f == nil {
		return nil
	}
	return f.Image()
}
