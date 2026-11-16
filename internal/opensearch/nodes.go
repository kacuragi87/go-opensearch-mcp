package opensearch

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
)

// preparedURLs is the outcome of reading opensearch.url: the bases to build
// requests from, plus the config with any embedded credentials moved out of the
// URLs and into the username/password fields.
type preparedURLs struct {
	cfg   config.OpenSearch
	bases []*url.URL
}

// prepareURLs parses the configured node URLs into the bases requests are built
// from, and lifts credentials embedded in them into cfg.Username and cfg.Password.
//
// url.Parse is not a validator: "not a url" parses cleanly with an empty scheme
// and host, and "node1:9200" parses with scheme "node1". Neither fails here, and
// both fail much later with a message that does not name the setting, so scheme
// and host are checked here as well as in config validation: New is callable
// without it, and client_test.go does exactly that.
//
// An empty list is rejected rather than passed on: Do picks a base with
// n % len(bases), and a zero length is an integer divide by zero, which panics
// instead of returning an error.
//
// Embedded userinfo becomes the configured credentials when none are set, and is
// then removed from the URL. net/http sends URL userinfo as basic auth by itself,
// so leaving it in place would bypass no_auth = true — documented as "send no
// Authorization header" — and would keep the credentials outside the config that
// is supposed to own them.
func prepareURLs(cfg config.OpenSearch) (preparedURLs, error) {
	if len(cfg.URL) == 0 {
		return preparedURLs{}, fmt.Errorf("opensearch.url is empty: want at least one node URL such as https://localhost:9200")
	}

	bases := make([]*url.URL, 0, len(cfg.URL))
	for _, raw := range cfg.URL {
		u, err := url.Parse(raw)
		if err != nil {
			// A *url.Error repeats the whole raw URL, password included, so only its
			// cause is quoted. The errors.As guard is what makes reading uerr.Err
			// safe; when it does not hold, err is the best available cause.
			//
			// Measured: every error url.Parse returns is a *url.Error, so the second
			// arm is unreachable today. It is written as one expression rather than
			// dropped because the guard is still needed for the field access, and
			// because a bare `%w` here would re-print the unredacted URL the same
			// line just redacted — a leak waiting for the day the assumption breaks.
			cause := err
			var uerr *url.Error
			if errors.As(err, &uerr) && uerr.Err != nil {
				cause = uerr.Err
			}
			return preparedURLs{}, fmt.Errorf("opensearch.url %q is not a valid URL: %v", redactUserinfo(raw), cause)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return preparedURLs{}, fmt.Errorf("opensearch.url %q has unsupported scheme %q: want http or https", redactUserinfo(raw), u.Scheme)
		}
		if u.Host == "" {
			return preparedURLs{}, fmt.Errorf("opensearch.url %q has no host: want an absolute URL such as https://localhost:9200", redactUserinfo(raw))
		}
		if u.User != nil {
			// Adopt per field, not as a pair. Taking the URL credentials only when
			// both config fields are empty means `username = "admin"` plus a URL
			// carrying the password adopts neither, strips the URL's anyway, and
			// leaves applyAuth with a username and no password — which it reads as
			// anonymous access. Two credential sources were configured and the
			// result would be no Authorization header at all.
			if cfg.Username == "" {
				cfg.Username = u.User.Username()
			}
			if cfg.Password == "" {
				cfg.Password, _ = u.User.Password()
			}
			u.User = nil
		}
		bases = append(bases, u)
	}

	// cfg.URL is left as the operator wrote it. The parsed bases are what requests
	// are built from, but Task 10's node discovery falls back to "the seeds" on a
	// 403 and takes its scheme from them, and those are the configured URLs.
	return preparedURLs{cfg: cfg, bases: bases}, nil
}

// redactUserinfo removes the userinfo section of a URL string so a password cannot
// reach a log line inside an error message.
//
// It fails closed. The interesting call sites are URLs that failed to parse or that
// carry an unsupported scheme, and in both cases there is no *url.URL to call
// url.Redacted on, and the authority may not even be well formed:
//
//   - "https:/admin:pw@node1" (one slash) parses, with the credentials in Path.
//   - "admin:pw@node1:9200" parses, with them in Opaque.
//   - "https://admin:pa/ss@node1:9200" fails on the port, and the first "/" is
//     inside the password. Base64 secrets contain "/", so this is an operator typo
//     away, not a contrived input.
//
// Measured on all three: a scan that starts at "://" and stops at the first "/"
// returns the password verbatim. So this scan looks for "@" across the whole string
// — bounded by "?"/"#" so a query or fragment cannot swallow it — and redacts
// everything between the start of the authority and that "@". Over-redacting an
// error message costs nothing; under-redacting costs a credential.
func redactUserinfo(raw string) string {
	end := strings.IndexAny(raw, "?#")
	if end < 0 {
		end = len(raw)
	}
	at := strings.LastIndex(raw[:end], "@")
	if at < 0 {
		return raw
	}

	// Keep whatever scheme marker is there, so the message still shows the shape of
	// the URL. "://" is the normal case; a bare "scheme:" with no slashes keeps its
	// colon, and a string with neither keeps nothing. Any slashes after the colon are
	// kept too, so a one-slash typo is still recognisable as one.
	start := 0
	if i := strings.Index(raw[:at], "://"); i >= 0 {
		start = i + len("://")
	} else if i := strings.IndexByte(raw[:at], ':'); i >= 0 {
		start = i + 1
		for start < at && raw[start] == '/' {
			start++
		}
	}
	return raw[:start] + "xxxxx" + raw[at:]
}
