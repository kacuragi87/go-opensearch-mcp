// Package tomlutil is the TOML file layer of the configuration: the decoder
// config.Load delegates to, plus the Duration type that lets a file write
// `timeout = "45s"` — a spelling go-toml cannot reach on a plain time.Duration
// field ("cannot decode TOML string into struct field").
//
// It is a leaf: nothing here imports another package of this module, so any
// config-shaped package may take the decoder without pulling the rest of the
// program with it.
package tomlutil

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// Duration exists so TOML and env can both express Go duration strings ("30s").
// The two paths deliberately differ at one point. A quoted TOML string goes
// through UnmarshalText, which rejects a bare "30" as ambiguous. A bare TOML
// integer never reaches UnmarshalText: go-toml assigns it to the int64 field
// directly, so `timeout = 30` means 30 nanoseconds exactly as
// `var d time.Duration = 30` does. That is the Go convention and it is pinned
// by TestDurationBareIntegerIsNanoseconds, so it cannot drift unnoticed.
type Duration time.Duration

// UnmarshalText is how TOML hands a "45s" string to the field: the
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

// MarshalText renders the duration back as a Go duration string. It is the only
// thing that would notice the encoder drifting from the parser, and without a
// round-trip test the method is dead weight with a claim nobody checks.
func (d Duration) MarshalText() ([]byte, error) {
	return []byte(time.Duration(d).String()), nil
}

// Decode reads path into v with strict unknown-key rejection. An unknown key is
// the worst failure mode a config layer has — a silently ignored `opensearsh:`
// typo means the server starts and behaves as if the user had configured
// nothing — so it fails here rather than at runtime.
func Decode(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	defer f.Close()

	if err := toml.NewDecoder(f).DisallowUnknownFields().Decode(v); err != nil {
		return fmt.Errorf("parse config %s: %w", path, NameUnknownKeys(err))
	}
	return nil
}

// NameUnknownKeys exists because go-toml's strict-mode Error() is the same
// sentence for every document ("fields in the document are missing in the
// target struct"); the offending key survives only in the wrapped DecodeErrors.
// A user who typed `opensearsh:` needs the key, not the sentence.
func NameUnknownKeys(err error) error {
	var missing *toml.StrictMissingError
	if !errors.As(err, &missing) || len(missing.Errors) == 0 {
		return err
	}

	keys := make([]string, 0, len(missing.Errors))
	for i := range missing.Errors {
		keys = append(keys, strings.Join(missing.Errors[i].Key(), "."))
	}
	return fmt.Errorf("unknown configuration key %s: %w",
		strings.Join(keys, ", "), err)
}
