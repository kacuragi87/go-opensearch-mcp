package config

import (
	"fmt"
	"time"
)

// Duration exists so TOML and env can both express Go duration strings ("30s").
// A bare number is rejected: "30" is ambiguous between seconds and milliseconds.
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

// MarshalText exists so a Config can be written back out (a `--config` dump or
// an error message) as the same "30s" spelling the user wrote, not as
// nanoseconds.
func (d Duration) MarshalText() ([]byte, error) {
	return []byte(time.Duration(d).String()), nil
}
