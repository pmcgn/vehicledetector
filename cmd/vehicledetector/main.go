// Command vehicledetector reports which of two vehicles is in its parking spot.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"vehicledetector/internal/app"
	"vehicledetector/internal/config"
)

// version is set at build time.
var version = "dev"

const usage = `usage: vehicledetector [serve|train|evaluate|snapshot|healthcheck|version]`

func main() {
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	os.Exit(run(command))
}

func run(command string) int {
	commands := map[string]func(context.Context, *config.Config, *slog.Logger) error{
		"serve": app.Run, "train": trainCommand, "evaluate": evaluateCommand, "snapshot": snapshotCommand,
	}
	switch command {
	case "healthcheck":
		return healthcheck(os.Getenv("VD_HTTP_PORT"))
	case "version":
		fmt.Println(version)
		return 0
	}
	action, ok := commands[command]
	if !ok {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		config.NewLogger(os.Stdout, slog.LevelInfo, nil).Error("invalid configuration", "err", err)
		return 1
	}
	log := config.NewLogger(os.Stdout, cfg.LogLevel, cfg.Secrets()).With("version", version)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := action(ctx, cfg, log); err != nil {
		log.Error(command+" failed", "err", err)
		return 1
	}
	return 0
}
