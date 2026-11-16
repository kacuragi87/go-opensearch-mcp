package opensearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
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

// nodesResponse is the `_nodes/http` reply. Only the publish address is read: the
// rest of the payload describes roles, plugins and versions the client has no use
// for.
type nodesResponse struct {
	Nodes map[string]struct {
		HTTP struct {
			PublishAddress string `json:"publish_address"`
		} `json:"http"`
	} `json:"nodes"`
}

// DiscoverNodes asks the cluster for its node list and installs it as the set
// requests are spread over.
//
// Spec §6: discovery is optional and off by default, because `_nodes/http` needs a
// permission that managed clusters often close. A 403 is therefore not a failure —
// the seeds keep working, and the caller gets them back with a nil error so it can
// log a warning instead of refusing to start. Any other error is returned unchanged:
// a 500 or a timeout is a real problem, and hiding it behind a silent fallback would
// make discovery look enabled while it never worked.
//
// An empty `nodes` map is likewise not an error: a cluster can answer 200 with no
// nodes in it, and the seeds remain the best information available. The same holds
// when every publish_address is empty or unusable.
//
// On success the discovered list replaces the configured one for subsequent
// requests. That replacement is the point of the feature: the operator configures a
// few seeds, and the cluster reports nodes the seed list did not mention. Replacing
// rather than appending keeps the list equal to what the cluster reports, so a node
// removed from the cluster stops receiving traffic.
func (c *Client) DiscoverNodes(ctx context.Context) ([]string, error) {
	resp, err := c.Do(ctx, Request{Method: "GET", Path: "/_nodes/http"})
	if err != nil {
		// 403 means the endpoint exists but is not permitted. The typed error is the
		// authority on what a status means, so this reads it rather than the text.
		var typed *Error
		if errors.As(err, &typed) && typed.Status == 403 {
			return c.seeds(), nil
		}
		return nil, err
	}

	var decoded nodesResponse
	if err := json.Unmarshal(resp.Body, &decoded); err != nil {
		return nil, fmt.Errorf("decode _nodes/http: %w", err)
	}

	scheme := c.seedScheme()
	// Map iteration order is random, so the keys are sorted before the addresses are
	// built. Without this the node order changes between calls, which makes the
	// round-robin sequence unstable across restarts and turns any log that names a
	// node into a moving target. Measured: a 4-node map produced 4 different
	// iteration orders in 200 passes.
	names := make([]string, 0, len(decoded.Nodes))
	for name := range decoded.Nodes {
		names = append(names, name)
	}
	sort.Strings(names)

	seen := make(map[string]struct{}, len(names))
	discovered := make([]string, 0, len(names))
	for _, name := range names {
		addr, ok := normalizeNodeAddress(decoded.Nodes[name].HTTP.PublishAddress, scheme)
		if !ok {
			continue
		}
		if _, dup := seen[addr]; dup {
			continue
		}
		seen[addr] = struct{}{}
		discovered = append(discovered, addr)
	}

	// Nothing usable came back. The seeds are still valid, so this is the same
	// situation as a 403 and must not fail startup.
	if len(discovered) == 0 {
		return c.seeds(), nil
	}

	if err := c.setNodes(discovered); err != nil {
		// The cluster sent something url.Parse rejects. Report it rather than
		// silently keeping the seeds: an address the client cannot parse is worth
		// seeing, and the seeds are still in place because setNodes did not run.
		return nil, err
	}
	// The discovered list, not the seeds: a caller logging "discovered 3 nodes" has
	// to see the three, and the seeds would make a successful discovery
	// indistinguishable from the fallback in the log.
	return discovered, nil
}

// normalizeNodeAddress turns one http.publish_address into a URL, or reports false
// when there is nothing usable.
//
// The address is host:port as the cluster sees itself, with no scheme — the scheme
// is the caller's, since it describes the connection this client makes and not how
// the node addresses itself internally.
//
// Two older shapes are handled too, because publish_address has changed format
// across versions: "hostname/ip:port" (where the part after the slash is reachable)
// and an address that already carries a scheme.
func normalizeNodeAddress(addr, scheme string) (string, bool) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", false
	}

	// Already absolute: keep it, but only if the scheme is one this client can use.
	if strings.Contains(addr, "://") {
		u, err := url.Parse(addr)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", false
		}
		return addr, true
	}

	// Older style "publish_host/publish_address": only the part after the slash is
	// dialable from here.
	if i := strings.Index(addr, "/"); i >= 0 {
		addr = addr[i+1:]
		if addr == "" {
			return "", false
		}
	}

	// The address must carry a port. net.SplitHostPort is what decides that, and it
	// also rejects an unbracketed IPv6 literal instead of returning a host with no
	// port: "::1:9200" is ambiguous, and prefixing it would produce
	// "https://::1:9200", which url.Parse rejects.
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", false
	}
	// net.JoinHostPort re-adds the brackets for an IPv6 host and leaves an IPv4 or
	// DNS host alone, so "[::1]" plus "9200" becomes "[::1]:9200" rather than
	// "[[::1]]:9200".
	return scheme + "://" + net.JoinHostPort(host, port), true
}

// seeds returns the configured node URLs, which are the fallback whenever
// discovery cannot be used.
func (c *Client) seeds() []string {
	out := make([]string, len(c.cfg.URL))
	copy(out, c.cfg.URL)
	return out
}

// seedScheme is the scheme of the first configured URL, used to turn a discovered
// host:port into an absolute URL.
//
// The first seed decides for all of them: the config validates every URL and the
// list is documented as nodes of one cluster, so mixing http and https in one list
// is a misconfiguration rather than a feature. cfg.URL is used rather than the
// parsed bases because DiscoverNodes can replace the bases, while the configured
// seeds are what the operator wrote.
//
// Falling back to https is unreachable in practice — New has already rejected an
// unparseable URL — but it keeps the function total instead of returning an empty
// prefix and producing "://host" URLs.
func (c *Client) seedScheme() string {
	if len(c.cfg.URL) == 0 {
		return "https"
	}
	u, err := url.Parse(c.cfg.URL[0])
	if err != nil || u.Scheme == "" {
		return "https"
	}
	return u.Scheme
}

// setNodes parses and installs a discovered node list.
//
// The parse happens before the install so a half-invalid list cannot leave the
// client pointing at fewer nodes than it started with. Every address here already
// came from normalizeNodeAddress, so a failure means the two disagree — which is a
// bug in this file, and returning it is better than panicking.
func (c *Client) setNodes(addrs []string) error {
	bases := make([]*url.URL, 0, len(addrs))
	for _, addr := range addrs {
		u, err := url.Parse(addr)
		if err != nil {
			return fmt.Errorf("discovered node %q is not a valid URL: %w", addr, err)
		}
		if u.Host == "" {
			return fmt.Errorf("discovered node %q has no host", addr)
		}
		bases = append(bases, u)
	}
	c.storeNodes(bases)
	return nil
}

// storeNodes installs a round-robin set, replacing whatever is there.
//
// The counter is deliberately not reset. It only ever feeds a modulo, so leaving it
// alone spreads the next request over the new list as evenly as resetting would, and
// not resetting keeps two goroutines from observing an ordering jump that looks like
// a bug in the round-robin.
//
// The pointer is taken to a copy of the slice the caller passed, so a caller that
// later reuses its slice cannot mutate the set Do is reading.
func (c *Client) storeNodes(bases []*url.URL) {
	stored := make([]*url.URL, len(bases))
	copy(stored, bases)
	c.nodes.Store(&stored)
}
