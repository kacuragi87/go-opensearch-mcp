package cli

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
	"github.com/spf13/pflag"
)

// FlagValues holds the parsed flag surface and the flag set that parsed it.
// Apply copies only the flags the user actually set, so an unset flag never
// overwrites a value from env or the file: the pointers alone cannot answer
// "was this set?", because --host "" and "no --host" share a value.
type FlagValues struct {
	fs         *pflag.FlagSet
	ConfigPath *string
	Transport  *string
	Host       *string
	Port       *int
	LogLevel   *string
	LogFormat  *string
	Debug      *bool
}

// Flags registers the server's whole flag surface on fs and returns the bound
// values. It lives in cli rather than config so that config stays a pure data
// layer with no knowledge of cobra, fang or pflag.
func Flags(fs *pflag.FlagSet) *FlagValues {
	v := &FlagValues{
		fs:         fs,
		ConfigPath: fs.String("config", "", "path to the TOML configuration file"),
		Transport:  fs.String("transport", "", "transport: stdio or http"),
		Host:       fs.String("host", "", "HTTP listen host"),
		Port:       fs.Int("port", 0, "HTTP listen port"),
		LogLevel:   fs.String("log-level", "", "log level: debug, info, warn, error"),
		LogFormat:  fs.String("log-format", "", "log format: text or json"),
		Debug:      fs.Bool("debug", false, "enable debug logging (alias for --log-level debug)"),
	}
	// Python accepts these two and this server has no equivalent feature. They
	// stay accepted so a manifest copied from the old server keeps starting, and
	// MarkDeprecated both hides them from --help and prints the reason when they
	// are used. --debug is deliberately not in this list: it is a real alias.
	for _, name := range []string{"mode", "profile"} {
		fs.String(name, "", "")
		_ = fs.MarkDeprecated(name, "this setting belongs to a feature that is not ported; it is ignored")
	}
	return v
}

// Apply overwrites cfg with the flags the user set, which is the last step of
// flags > env > file. Every field is guarded by Changed: an unset flag must
// leave the value that Load or ApplyEnvStrict produced untouched.
func (v *FlagValues) Apply(cfg *config.Config) {
	if v.fs.Changed("transport") {
		cfg.Server.Transport = *v.Transport
	}
	if v.fs.Changed("host") {
		cfg.Server.Host = *v.Host
	}
	if v.fs.Changed("port") {
		cfg.Server.Port = *v.Port
	}
	if v.fs.Changed("log-format") {
		cfg.Server.LogFormat = *v.LogFormat
	}
	// --debug is an alias, and an explicit --log-level wins over it regardless
	// of where it appears on the command line: Changed answers "did the user
	// spell this out?", which argument order cannot.
	switch {
	case v.fs.Changed("log-level"):
		cfg.Server.LogLevel = *v.LogLevel
	case v.fs.Changed("debug") && *v.Debug:
		cfg.Server.LogLevel = "debug"
	}
	// "config" selects the file and is not a Config field: it is read before
	// this runs, so there is nothing to apply.
}
