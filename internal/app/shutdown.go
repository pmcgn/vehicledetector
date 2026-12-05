package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// Together these stay below the 10 s allowed for stopping.
const (
	publishDeadline = 6 * time.Second
	httpDeadline    = 2 * time.Second
)

// shutdown publishes unknown and offline, then stops the feed and the server.
// published is closed when the publisher has finished.
func shutdown(stopPublisher, stopFeed context.CancelFunc, published, fed <-chan struct{}, server *http.Server, log *slog.Logger) {
	log.Info("stopping")
	stopPublisher()
	select {
	case <-published:
	case <-time.After(publishDeadline):
		log.Warn("broker did not accept the final messages in time")
	}
	stopFeed()
	ctx, cancel := context.WithTimeout(context.Background(), httpDeadline)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		_ = server.Close()
	}
	select {
	case <-fed:
	case <-ctx.Done():
	}
	log.Info("stopped")
}
