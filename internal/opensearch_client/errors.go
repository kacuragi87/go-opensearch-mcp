// Package client is the client for one OpenSearch cluster: request and
// response types, TLS and auth assembly, node discovery, a lazily cached
// version probe, and the typed errors the metrics layer counts.
//
// The error vocabulary in this package exists because the error_type label on
// tool_errors_total is a closed set of seven strings (§7) and it has to come
// from a typed value: matching text in an error message would break the moment a
// message is reworded, and would be wrong in silence.
package opensearch_client

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// ErrorType is the kind of failure, spelled exactly as the error_type label
// expects it. The values are metric contract, not display text: a rename here
// changes what dashboards query, so the strings are pinned by
// TestErrorTypeStringsMatchMetricLabels.
type ErrorType string

// The seven error types, each named after its error_type label value.
const (
	ErrValidation         ErrorType = "validation"
	ErrAuth               ErrorType = "auth"
	ErrNotFound           ErrorType = "not_found"
	ErrTimeout            ErrorType = "timeout"
	ErrUpstream           ErrorType = "upstream"
	ErrTooLarge           ErrorType = "too_large"
	ErrUnsupportedVersion ErrorType = "unsupported_version"
)

// Error is a failure that already knows its error_type. Status is the HTTP
// status when there was a response and 0 when there was none, so a 0 never
// masquerades as a status code.
//
// Err is the underlying cause, kept so errors.Is and errors.As keep working
// through the wrapper; Type is deliberately separate from it, because the
// caller's chosen type outranks whatever the cause happens to be.
type Error struct {
	Type    ErrorType
	Status  int
	Message string
	Err     error
}

// Error renders the type, the message and the cause. The type is included
// because the same upstream failure can reach a user by several paths, and the
// type is the part that decides which metric it lands in.
//
// The nil check is not defensive noise: a function that returns a *Error
// variable that happens to be nil hands the caller a non-nil error interface
// holding a nil pointer, and fmt does not protect a method called on it.
//
// An empty Type is rendered as upstream for the same reason Classify refuses to
// return "": a zero-value *Error is easy to construct, and a log record with
// error="" is indistinguishable from a successful call.
func (e *Error) Error() string {
	if e == nil {
		return string(ErrUpstream)
	}
	t := e.Type
	if t == "" {
		t = ErrUpstream
	}
	switch {
	case e.Message == "" && e.Err == nil:
		return string(t)
	case e.Message == "":
		return fmt.Sprintf("%s: %v", t, e.Err)
	case e.Err == nil:
		return fmt.Sprintf("%s: %s", t, e.Message)
	default:
		return fmt.Sprintf("%s: %s: %v", t, e.Message, e.Err)
	}
}

// Unwrap exposes the cause to errors.Is and errors.As.
//
// It must tolerate a nil receiver. errors.Is and errors.As call Unwrap on
// whatever they are given, so a typed-nil *Error would otherwise panic inside
// them — which is exactly the case Classify is written to survive, and the
// failure would land in a metrics hook rather than in the call that caused it.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewError builds a typed failure. status is 0 when no response was received.
// cause may be nil; when the cause is a deadline, Type still wins — see
// Classify.
func NewError(t ErrorType, status int, msg string, cause error) *Error {
	return &Error{Type: t, Status: status, Message: msg, Err: cause}
}

// Classify maps any error to the error_type it should be counted under, or ""
// when err is nil.
//
// "" is not ErrUpstream: a nil error means the call succeeded, and reporting a
// success as upstream would put it in the error column of a dashboard, where it
// looks plausible and is never noticed.
func Classify(err error) ErrorType {
	if err == nil {
		return ""
	}
	// A typed error wins over its cause: the client wraps ctx.Err() as the cause
	// of an ErrTimeout or ErrTooLarge error, and the caller's choice is the
	// answer. A zero Type would otherwise label a failure with "", which reads
	// as success, so fall through to the cause-based rules instead.
	var typed *Error
	if errors.As(err, &typed) && typed != nil && typed.Type != "" {
		return typed.Type
	}
	// The two deadline spellings are not interchangeable. http.Client.Timeout
	// (wired from opensearch.timeout) surfaces as context.DeadlineExceeded,
	// while a hit conn.SetReadDeadline surfaces only as os.ErrDeadlineExceeded;
	// checking one arm alone misclassifies the other as upstream.
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return ErrTimeout
	}
	// A raw ErrResponseTooLarge sentinel (not wrapped by do[T]/doRaw) still
	// classifies as ErrTooLarge. The typed-error check above handles the wrapped
	// case; this arm covers direct callers of Classify on the sentinel.
	if errors.Is(err, ErrResponseTooLarge) {
		return ErrTooLarge
	}
	return ErrUpstream
}

// errorTypeForStatus maps a response status to its error_type, or "" for 2xx so
// callers can test "no error". Everything unrecognised is upstream: a 400 from
// the cluster is the cluster rejecting us, not the agent's arguments failing to
// parse, which never reaches this function.
//
// 408 is timeout on purpose and §7 lists it: a proxy or cluster giving up on a
// slow request is a timeout, and calling it upstream sends operators looking for
// a Go deadline that never happened.
func errorTypeForStatus(status int) ErrorType {
	switch {
	case status >= 200 && status < 300:
		return ""
	case status == 401 || status == 403:
		return ErrAuth
	case status == 404:
		return ErrNotFound
	case status == 408:
		return ErrTimeout
	default:
		return ErrUpstream
	}
}

// WriteBlocked is the rejection of a write method while allow_write is false.
//
// Its Type is ErrValidation on purpose, not because a write_blocked member is
// missing by oversight: error_type is a closed set with no write_blocked value,
// and mcp_opensearch_write_blocked_total is incremented by the handler at the
// rejection site, not derived from this error. What remains for the error itself
// is tool_errors_total, where validation is the honest label — the call was
// rejected over what it asked for, not because anything upstream failed. The
// literal survives in the message because a human reads it and it is greppable;
// nothing should parse it back out.
func WriteBlocked(method string) *Error {
	return NewError(ErrValidation, 0,
		fmt.Sprintf("write_blocked: %s is a write method and allow_write is false", method), nil)
}
