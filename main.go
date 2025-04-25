package main

import (
	"errors"
	"log/slog"
	"os"

	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/dev_debug"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/advanced"
	"gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/internal/mode/chunk"
)

const (
	ModeAdvanced = "advanced"
	ModeChunk    = "chunk"

	DefaultMode = ModeAdvanced
)

var (
	// Overriden in the makefile
	Version   = "dev"
	BuildTime = ""
)

func main() {
	currentMode, err := getMode()
	if err != nil {
		slog.Error("error getting mode", "error", err)
		os.Exit(1)
	}

	slog.Debug("Selected mode", "mode", currentMode)

	switch currentMode {
	case ModeAdvanced:
		if err := runAdvanced(); err != nil {
			slog.Error("program aborted", "error", err)
			os.Exit(1)
		}
	case ModeChunk:
		if err := runChunk(); err != nil {
			slog.Error("program aborted", "error", err)
			os.Exit(1)
		}
	default:
		err := errors.New("unsupported mode: " + currentMode)
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func getMode() (string, error) {
	mode := os.Getenv("GITLAB_INDEXER_MODE")
	if mode == "" {
		mode = DefaultMode
	}

	return mode, nil
}

func SetUpLogger() *slog.Logger {
	level := slog.LevelInfo

	if dev_debug.IsEnabled() {
		level = slog.LevelDebug
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)
	return logger
}

func runAdvanced() error {
	opts, err := advanced.ParseFlags()
	if err != nil {
		return err
	}

	return advanced.Run(opts, Version, BuildTime)
}

func runChunk() error {
	opts, err := chunk.ParseFlags()
	if err != nil {
		return err
	}

	return chunk.Run(opts, Version, BuildTime)
}
