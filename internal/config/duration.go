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

// UnmarshalText is how TOML hands a "30s" string to the field: the
// encoding.TextUnmarshaler hook keeps the file loader from repeating
// time.ParseDuration.
//
// The env reader does not use this method. It calls time.ParseDuration directly
// so its error can say "want a duration such as 30s, got \"30\"" instead of
// stacking a second prefix on the text returned here. The two agree on what a
// valid duration is because both call the same parser; only the message differs,
// and it is aimed at a different audience (a file line vs an env value).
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
