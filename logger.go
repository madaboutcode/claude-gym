package main

import (
	"log/slog"
	"os"
)

// InitLogger sets up the global slog logger.
// Level is controlled by CGYM_LOG_LEVEL env var: debug, info, warn, error (default: info).
// When debug is false (production), use info level.
// Output goes to stderr (stdout is reserved for Raylib).
func InitLogger(debug bool) {
	level := slog.LevelInfo

	// Check env var first (overrides everything)
	if envLevel := os.Getenv("CGYM_LOG_LEVEL"); envLevel != "" {
		switch envLevel {
		case "debug":
			level = slog.LevelDebug
		case "info":
			level = slog.LevelInfo
		case "warn":
			level = slog.LevelWarn
		case "error":
			level = slog.LevelError
		}
	} else if debug {
		level = slog.LevelDebug
	}

	handler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: level,
	})
	slog.SetDefault(slog.New(handler))
}
