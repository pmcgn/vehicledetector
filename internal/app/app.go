// Package app wires the parts together and runs the service.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
	"vehicledetector/internal/feed"
	"vehicledetector/internal/publish"
	"vehicledetector/internal/state"
	"vehicledetector/internal/store"
	"vehicledetector/internal/train"
	"vehicledetector/internal/web"
)

const tick = time.Second

// Names returns the vehicle names.
func Names(c *config.Config) [2]string {
	return [2]string{c.Vehicles[0].Name, c.Vehicles[1].Name}
}

// activeModels adapts the store to the analyzer and applies all checks on load.
type activeModels struct {
	store    *store.Store
	backbone string
	spotHash string
	gates    store.Gates
	names    [2]string
}

func (a activeModels) ActiveID() string { return a.store.ActiveID() }

func (a activeModels) Load(id string) ([2]*detect.LogReg, error) {
	m, err := a.store.Model(id)
	if err != nil {
		return [2]*detect.LogReg{}, err
	}
	if err := m.Usable(a.backbone, a.spotHash, a.gates, a.names); err != nil {
		return [2]*detect.LogReg{}, err
	}
	return m.Spots, nil
}

// NewExtractor loads the backbone from its place in the image.
func NewExtractor() (detect.Extractor, error) {
	return detect.NewExtractor(detect.DefaultLibrary, detect.DefaultBackbone)
}

// NewJob prepares a training job.
func NewJob(c *config.Config, st *store.Store, log *slog.Logger) *train.Job {
	return &train.Job{Store: st, Vehicles: c.Vehicles, MinConfidence: c.MinConfidence, NewExtractor: NewExtractor, Log: log}
}

// Run runs the service until ctx ends.
func Run(ctx context.Context, c *config.Config, log *slog.Logger) error {
	for _, w := range publish.Warnings(c.MQTT) {
		log.Warn(w)
	}
	if loose := c.LooseGates(); len(loose) > 0 {
		log.Warn("activation targets are looser than the defaults", "settings", loose)
	}
	st, err := store.Open(c.DataDir)
	if err != nil {
		log.Error("data directory problem; pictures and training are not available", "err", err)
	}
	extractor, err := NewExtractor()
	if err != nil {
		return fmt.Errorf("load backbone: %w", err)
	}
	defer extractor.Close()
	dial, err := publish.NewDialer(c.MQTT)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(c.HTTPPort))
	if err != nil {
		return fmt.Errorf("VD_HTTP_PORT: %w", err)
	}

	reader := &feed.Reader{URL: c.RTSPURL, HWAccel: c.HWAccel, Timeout: c.FeedTimeout, Log: log}
	publisher := publish.New(c.MQTT.TopicPrefix, Names(c), dial, log)
	gates := store.GatesFrom(c)
	spotHash := store.SpotHash(c.Vehicles)
	l := &loop{
		vehicles:    c.Vehicles,
		interval:    c.AnalyzeInterval,
		feedTimeout: c.FeedTimeout,
		frames:      &reader.Holder,
		analyzer: &detect.Analyzer{
			Spots:         [2]config.Rect{c.Vehicles[0].Spot, c.Vehicles[1].Spot},
			MinConfidence: c.MinConfidence,
			Extractor:     extractor,
			Models:        activeModels{st, extractor.ID(), spotHash, gates, Names(c)},
			Log:           log,
		},
		machine:   state.New(c.ConfirmPeriod),
		publisher: publisher,
		capturer: &store.Capturer{
			Store: st, Enabled: c.CaptureEnabled, Interval: c.CaptureInterval,
			MaxBytes: c.CaptureMaxBytes, SpotHash: spotHash, Log: log,
		},
		log:     log,
		states:  [2]detect.State{detect.Unknown, detect.Unknown},
		reasons: [2]string{detect.FeedLost, detect.FeedLost},
	}

	var beat heartbeat
	beat.beat()

	// The publisher and feed have their own contexts so that shutdown can stop
	// them in order.
	publishCtx, stopPublisher := context.WithCancel(context.Background())
	feedCtx, stopFeed := context.WithCancel(context.Background())
	defer stopPublisher()
	defer stopFeed()

	server := &http.Server{
		Handler: (&web.Server{
			Service: l, Store: st, Job: NewJob(c, st, log), Vehicles: c.Vehicles, Gates: gates,
			BackboneID: extractor.ID(), Username: c.UIUsername, Password: c.UIPassword,
			HeartbeatAge: beat.age, TrainContext: ctx, Log: log,
		}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
	}
	serveErr := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	published, fed := make(chan struct{}), make(chan struct{})
	go func() { defer close(published); publisher.Run(publishCtx) }()
	go func() { defer close(fed); reader.Run(feedCtx) }()

	log.Info("started", "http_port", c.HTTPPort, "frontend", c.UIPassword != "")
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdown(stopPublisher, stopFeed, published, fed, server, log)
			return nil
		case err := <-serveErr:
			shutdown(stopPublisher, stopFeed, published, fed, server, log)
			return fmt.Errorf("HTTP server: %w", err)
		case now := <-ticker.C:
			// A step that hangs stops the heartbeat, which the health endpoint shows.
			safeStep(l, now, log)
			beat.beat()
		}
	}
}

// safeStep keeps the service alive when processing a frame fails.
func safeStep(l *loop, now time.Time, log *slog.Logger) {
	defer func() {
		if r := recover(); r != nil {
			log.Error("processing failed", "err", fmt.Sprint(r))
		}
	}()
	l.step(now)
}
