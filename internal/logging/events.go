package logging

// This file holds the typed events: the three records startup and the tool hooks
// emit. Each is a single LogAttrs call so the attribute set is fixed at compile
// time — a log.Info("...", "tool", name) call site can silently disagree with
// the next one, and the spec makes event_type, tool and duration_ms mandatory
// (§11 leaves the remaining fields to the implementer).

import (
	"context"
	"log/slog"
	"time"
)

// The event_type values. They are constants rather than literals at each call
// site because the log query is written against them; a typo in one call site
// would produce a record no dashboard matches, which looks exactly like the
// event never firing.
const (
	eventToolCall      = "tool_call"
	eventConfigLoaded  = "config_loaded"
	eventStartupError  = "startup_error"
	eventOpenSearchReq = "opensearch_request"
)

// ToolCalled records one finished tool call: which tool, how long it took, and
// the error when the call failed. A nil err omits the field entirely rather than
// writing `error=""`, so a query for failures is `error:*` and a successful
// record cannot be mistaken for one that carried an empty message.
//
// duration_ms is fractional: 1.5 means a 1500µs call. Rounding to whole
// milliseconds would report every fast tool as 0 and erase the difference
// between a cheap lookup and one that is merely not slow yet.
//
// log must be a logger built by New; a nil *slog.Logger panics in every helper
// here, and the only production caller — the tool-call hook — receives the
// logger Run built with New, so the precondition is stated rather than checked
// on the hot path.
func ToolCalled(log *slog.Logger, tool string, duration time.Duration, err error) {
	attrs := []slog.Attr{
		slog.String("event_type", eventToolCall),
		slog.String("tool", tool),
		slog.Float64("duration_ms", float64(duration)/float64(time.Millisecond)),
	}
	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
	}
	log.LogAttrs(context.Background(), slog.LevelInfo, "tool call", attrs...)
}

// ConfigLoaded records the configuration the process settled on after precedence
// was applied. The tools count is the registry catalog size rather than the
// filter lists: "two tools are enabled" is the fact that decides whether the
// server is useful, while the lists themselves are already in the config the
// operator wrote. The categories count is the user-defined categories the
// deployment configured — built-in categories are not deployment state and
// are never counted.
func ConfigLoaded(log *slog.Logger, transport string, tools, categories int) {
	log.LogAttrs(context.Background(), slog.LevelInfo, "configuration loaded", []slog.Attr{
		slog.String("event_type", eventConfigLoaded),
		slog.String("transport", transport),
		slog.Int("tools", tools),
		slog.Int("categories", categories),
	}...)
}

// StartupFailed records a failure that stops the process before it can serve.
// It is logged at error level because no other output carries the failure: the
// callers return exit code 1 without printing the error, so this record — with
// the event_type the alerts key on — is what ends up in a collected log.
//
// err must be non-nil, and log must be a logger built by New. Unlike ToolCalled,
// a nil error here is a programming mistake rather than a successful call: there
// is no "startup succeeded" record to write instead, so omitting the field would
// produce a startup_error with nothing to diagnose.
func StartupFailed(log *slog.Logger, err error) {
	log.LogAttrs(context.Background(), slog.LevelError, "startup failed", []slog.Attr{
		slog.String("event_type", eventStartupError),
		slog.String("error", err.Error()),
	}...)
}

// RequestDone records one OpenSearch HTTP request: the method, endpoint, status
// code, duration, response size, and the error when the request failed. A nil
// err omits the error field entirely; status_code and response_size are omitted
// when zero (no response received, or size unknown).
//
// This mirrors the Python opensearch_request event: level is info on success,
// error on failure. duration_ms is fractional, matching ToolCalled.
func RequestDone(log *slog.Logger, method, endpoint string, statusCode int, duration time.Duration, size int64, err error) {
	attrs := []slog.Attr{
		slog.String("event_type", eventOpenSearchReq),
		slog.String("http_method", method),
		slog.String("endpoint", endpoint),
		slog.Float64("duration_ms", float64(duration)/float64(time.Millisecond)),
	}
	if statusCode > 0 {
		attrs = append(attrs, slog.Int("status_code", statusCode))
	}
	if size > 0 {
		attrs = append(attrs, slog.Int64("response_size", size))
	}
	level := slog.LevelInfo
	msg := "opensearch request"
	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
		level = slog.LevelError
		msg = "opensearch request failed"
	}
	log.LogAttrs(context.Background(), level, msg, attrs...)
}
