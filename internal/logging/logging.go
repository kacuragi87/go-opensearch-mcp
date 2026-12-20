// Package logging builds the process's structured logger and the typed events
// the server emits through it.
//
// It is a leaf: nothing here imports another package of this module, so any
// layer may take a *slog.Logger without pulling the rest of the program with it.
// That is also why the logger is a parameter of the event helpers rather than a
// package-level value — the caller owns the writer and the level, and there is no
// second place where either could disagree with the config.
package logging

import (
	"io"
	"log/slog"
	"os"
)

// New builds the logger from the two settings that exist in the config:
// `server.log_level` and `server.log_format`. A nil w means the process's
// stderr — the convention a test uses when there is no command to ask for a
// writer; the production call site passes os.Stderr explicitly.
//
// There is deliberately no second constructor: the writer has to be a
// parameter so a test can capture records in a *bytes.Buffer, and a logger
// hard-wired to os.Stderr would write past that buffer.
//
// An unknown level or format falls back to info/text instead of failing: Run
// builds this logger *before* cfg.Validate, so config input must never make
// construction fail — Validate is the one place that reports a mistake.
func New(w io.Writer, level, format string) *slog.Logger {
	if w == nil {
		w = os.Stderr
	}
	opts := &slog.HandlerOptions{
		Level: parseLevel(level),
		// The record already says which event it is via event_type; a source
		// location would add a file:line to every line without telling the
		// reader which of the three event kinds they are looking at.
		AddSource: false,
	}
	if format == "json" {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

// parseLevel maps the config's spelling to a slog level. The strings match
// config.validate's accepted set, and anything else is info so a caller that
// skipped validation still gets a usable logger.
func parseLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
