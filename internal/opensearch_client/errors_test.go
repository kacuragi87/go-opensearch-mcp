package opensearch_client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestErrorTypeStringsMatchMetricLabels(t *testing.T) {
	tests := []struct {
		got  ErrorType
		want string
	}{
		{ErrValidation, "validation"},
		{ErrAuth, "auth"},
		{ErrNotFound, "not_found"},
		{ErrTimeout, "timeout"},
		{ErrUpstream, "upstream"},
		{ErrTooLarge, "too_large"},
		{ErrUnsupportedVersion, "unsupported_version"},
	}
	for _, tt := range tests {
		if string(tt.got) != tt.want {
			t.Errorf("%v = %q; want %q", tt.got, string(tt.got), tt.want)
		}
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want ErrorType
	}{
		{"deadline exceeded", context.DeadlineExceeded, ErrTimeout},
		{"wrapped deadline", fmt.Errorf("call: %w", context.DeadlineExceeded), ErrTimeout},
		// A read deadline on a raw connection surfaces only as this sentinel;
		// checking the context arm alone would call it upstream. Two wrap layers
		// too, because the sentinel reaches Classify through the transport.
		{"os read deadline", os.ErrDeadlineExceeded, ErrTimeout},
		{"double wrapped read deadline", fmt.Errorf("a: %w", fmt.Errorf("b: %w", os.ErrDeadlineExceeded)), ErrTimeout},
		{"typed auth", NewError(ErrAuth, 403, "forbidden", nil), ErrAuth},
		{"typed nested", fmt.Errorf("outer: %w", NewError(ErrNotFound, 404, "gone", nil)), ErrNotFound},
		{"unknown", errors.New("socket closed"), ErrUpstream},
		// No closed-set value means "the caller gave up"; upstream is the floor.
		{"canceled", context.Canceled, ErrUpstream},
		// No error is not an upstream failure; "" is "nothing went wrong".
		{"nil", nil, ""},
		// The chosen type wins over the cause's type: Task 10 builds
		// NewError(ErrTimeout, 0, ..., ctx.Err()), and the answer must be the
		// type the caller selected.
		{"typed over deadline", NewError(ErrTooLarge, 0, "too big", context.DeadlineExceeded), ErrTooLarge},
		// A *Error variable that is nil still makes a non-nil error interface.
		// errors.As reports success with a nil target, and errors.Is then calls
		// Unwrap on the nil receiver: both must tolerate it rather than panic in
		// a metrics hook.
		{"typed nil", (*Error)(nil), ErrUpstream},
		// A zero Type would render as "", which reads as success; fall through to
		// the cause-based rules instead, so the deadline underneath still names
		// the failure.
		{"zero type", NewError("", 0, "no type", nil), ErrUpstream},
		{"zero type over deadline", NewError("", 0, "no type", context.DeadlineExceeded), ErrTimeout},
		// The raw sentinel (not wrapped by do[T]/doRaw) still classifies as
		// ErrTooLarge: Classify's sentinel arm covers direct callers.
		{"response too large", ErrResponseTooLarge, ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Classify(tt.err); got != tt.want {
				t.Errorf("Classify = %v; want %v", got, tt.want)
			}
		})
	}
}

func TestErrorTypeForStatus(t *testing.T) {
	tests := []struct {
		status int
		want   ErrorType
	}{
		// The 2xx window is inclusive on the left and exclusive on the right; a
		// `<= 300` slip would call a 300 success and a `< 200` slip would call an
		// informational response one.
		{199, ErrUpstream},
		{200, ""},
		{204, ""},
		{299, ""},
		{300, ErrUpstream},
		{0, ErrUpstream},
		{401, ErrAuth},
		{403, ErrAuth},
		{404, ErrNotFound},
		{408, ErrTimeout},
		{429, ErrUpstream},
		{500, ErrUpstream},
	}
	for _, tt := range tests {
		if got := errorTypeForStatus(tt.status); got != tt.want {
			t.Errorf("status %d = %v; want %v", tt.status, got, tt.want)
		}
	}
}

func TestErrorUnwraps(t *testing.T) {
	cause := errors.New("connection reset")
	err := NewError(ErrUpstream, 502, "bad gateway", cause)

	if !errors.Is(err, cause) {
		t.Error("errors.Is must see the wrapped cause")
	}
	if err.Status != 502 {
		t.Errorf("Status = %d; want 502", err.Status)
	}
}

func TestErrorRendering(t *testing.T) {
	cause := errors.New("connection reset")
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{"type only", NewError(ErrAuth, 403, "", nil), "auth"},
		{"message only", NewError(ErrAuth, 403, "forbidden", nil), "auth: forbidden"},
		{"cause only", NewError(ErrAuth, 403, "", cause), "auth: connection reset"},
		{"all three", NewError(ErrUpstream, 502, "bad gateway", cause), "upstream: bad gateway: connection reset"},
		// A zero Type must not render as an empty string: that reads as success in
		// a log record, which is the failure the whole file exists to prevent.
		{"zero value", &Error{}, "upstream"},
		{"empty type with message", NewError("", 0, "boom", nil), "upstream: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestNilErrorToleratesMethods(t *testing.T) {
	// fmt and slog call Error() on whatever they are handed; a nil *Error in a
	// non-nil interface must render rather than panic.
	var nilErr *Error
	if got := nilErr.Error(); got == "" {
		t.Error("Error() on a nil receiver must not be empty")
	}
	if got := nilErr.Unwrap(); got != nil {
		t.Errorf("Unwrap() on a nil receiver = %v; want nil", got)
	}
}

func TestWriteBlockedNamesTheError(t *testing.T) {
	err := WriteBlocked("DELETE")
	if err.Type != ErrValidation {
		t.Errorf("Type = %v; want validation", err.Type)
	}
	if !strings.Contains(err.Error(), "write_blocked") {
		t.Errorf("message %q must contain write_blocked", err.Error())
	}
	if !strings.Contains(err.Error(), "DELETE") {
		t.Errorf("message %q must name the rejected method", err.Error())
	}
}
