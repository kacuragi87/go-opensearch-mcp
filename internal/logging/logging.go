// Package logging builds the process's structured logger and the typed events
// the server emits through it.
//
// It is a leaf: nothing here imports another package of this module, so any
// layer may take a *slog.Logger without pulling the rest of the program with it.
// That is also why the logger is a parameter of the event helpers rather than a
// package-level value — the caller owns the writer and the level, and there is no
// second place where either could disagree with the flags.
package logging

import (
	"io"
	"log/slog"
	"os"
)

// New builds the logger from the two settings that exist in the config:
// `server.log_level` and `server.log_format`. A nil w means the process's
// stderr, the same convention mcpserver.Deps.In/Out use, so production wiring
// stays implicit while a test passes a *bytes.Buffer.
//
// There is deliberately no second constructor. TestRunServerWarningsPrecedeValidation
// reads the warning out of cmd.ErrOrStderr(); a logger hard-wired to os.Stderr
// would write past that buffer, so the writer has to be a parameter even though
// the production call site could have used the default.
//
// An unknown level or format falls back to info/text instead of failing. That
// fallback is reachable, not defensive: runServer builds this logger *before*
// cfg.Validate, so --log-level verbose emits the env warnings at info and only
// then exits 2 with the validation error. Logging the warnings at all is worth
// more than refusing to log them because the level was misspelled, and it keeps
// the ordering promise (warnings precede the error) intact for that case too.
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
