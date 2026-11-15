package config

import (
	"fmt"
	"time"
)

// Duration exists so TOML and env can both express Go duration strings ("30s").
// The two paths deliberately differ at one point. A quoted TOML string goes
// through UnmarshalText, which rejects a bare "30" as ambiguous. A bare TOML
// integer never reaches UnmarshalText: go-toml assigns it to the int64 field
// directly, so `timeout = 30` means 30 nanoseconds exactly as
// `var d time.Duration = 30` does. That is the Go convention and it is pinned by
// TestDurationFromTOML, so it cannot drift unnoticed.
type Duration time.Duration

// UnmarshalText is how TOML and env hand a "30s" string to the field: the
// encoding.TextUnmarshaler hook keeps duration parsing in one place instead of
// repeating time.ParseDuration in the file loader and in the env reader.
func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", b, err)
	}
	*d = Duration(v)
	return nil
}

// MarshalText keeps Duration a text type in both directions, so a Config can be
// encoded back to TOML (tests, and any future --print-config) with the "30s"
// spelling the user wrote rather than a bare nanosecond count. UnmarshalText
// above is the reverse, and the round trip is pinned by a test.
func (d Duration) MarshalText() ([]byte, error) {
	return []byte(time.Duration(d).String()), nil
}
