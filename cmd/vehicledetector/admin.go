package main

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"log/slog"
	"path/filepath"
	"time"

	"vehicledetector/internal/app"
	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
	"vehicledetector/internal/feed"
	"vehicledetector/internal/store"
	"vehicledetector/internal/train"
)

func report(log *slog.Logger, c *config.Config, m store.Metrics) []string {
	names := app.Names(c)
	for i, t := range m.Spots {
		log.Info("accuracy", "vehicle", names[i], "day", t.DayAccuracy(), "night", t.NightAccuracy(),
			"unknown_rate", t.UnknownRate(), "pictures", t.Total)
	}
	return store.GatesFrom(c).Check(m, names)
}

// trainCommand trains and evaluates a model; activation stays a separate step.
func trainCommand(ctx context.Context, c *config.Config, log *slog.Logger) error {
	st, err := store.Open(c.DataDir)
	if err != nil {
		return err
	}
	model, err := app.NewJob(c, st, log).Run(ctx)
	if err != nil {
		return err
	}
	if failures := report(log, c, model.Metrics); len(failures) > 0 {
		log.Warn("model cannot be activated", "model", model.ID, "missed", failures)
	} else {
		log.Info("model can be activated on the training page", "model", model.ID)
	}
	return nil
}

// evaluateCommand checks the active model against all marked pictures.
func evaluateCommand(ctx context.Context, c *config.Config, log *slog.Logger) error {
	st, err := store.Open(c.DataDir)
	if err != nil {
		log.Warn("data directory problem", "err", err)
	}
	id := st.ActiveID()
	if id == "" {
		return errors.New("there is no active model")
	}
	model, err := st.Model(id)
	if err != nil {
		return err
	}
	extractor, err := app.NewExtractor()
	if err != nil {
		return err
	}
	defer extractor.Close()
	if model.BackboneID != extractor.ID() || model.SpotHash != store.SpotHash(c.Vehicles) {
		return errors.New("the active model does not fit this image or these parking spots")
	}
	samples, err := app.NewJob(c, st, log).Samples(ctx, extractor)
	if err != nil {
		return err
	}
	log.Info("regression check: includes pictures the model was fitted on", "model", id)
	if failures := report(log, c, train.Regression(samples, model.Spots, c.MinConfidence)); len(failures) > 0 {
		return errors.New("targets missed: " + failures[0])
	}
	return nil
}

// snapshotCommand saves one picture with the spots outlined.
func snapshotCommand(ctx context.Context, c *config.Config, log *slog.Logger) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	reader := &feed.Reader{URL: c.RTSPURL, HWAccel: c.HWAccel, Timeout: c.FeedTimeout, Log: log}
	done := make(chan struct{})
	go func() { defer close(done); reader.Run(ctx) }()
	defer func() { cancel(); <-done }()

	for reader.Holder.Latest() == nil {
		select {
		case <-ctx.Done():
			return errors.New("no picture from the feed within 30 s")
		case <-time.After(100 * time.Millisecond):
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, detect.Outline(reader.Holder.Latest().Image(), c.Vehicles), &jpeg.Options{Quality: 90}); err != nil {
		return err
	}
	path := filepath.Join(c.DataDir, "snapshot.jpg")
	if err := store.WriteAtomic(path, buf.Bytes()); err != nil {
		return err
	}
	log.Info("snapshot saved", "path", path)
	return nil
}
