package opensearch_client

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"
)

// Version is the cluster version as `GET /` reports it: the three numbers that
// decide compatibility, plus the distribution string for diagnostics.
//
// Distribution is not part of comparison and not part of String: "opensearch"
// says which product is answering, but every compatibility rule in this server is
// about the number, and a metric label or a tool error wants one stable value
// rather than one per build.
type Version struct {
	Major        int
	Minor        int
	Patch        int
	Distribution string
}

// String renders major.minor.patch and nothing else.
//
// This is contract rather than formatting taste: CheckVersion puts the result in
// a tool error an agent reads, and it is used as a single metric label value. A
// struct printed with %s would render as "{2 12 0 }" in both places, and a
// -SNAPSHOT suffix or the distribution would multiply the label set for no
// compatibility meaning.
func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Less reports whether v is lower than other.
//
// The comparison is numeric per component, major first. Distribution is ignored,
// so a version parsed from a literal and one filled in by a probe compare
// identically — that is what lets CheckVersion be tested with a literal while it
// runs against the real reply.
func (v Version) Less(other Version) bool {
	if v.Major != other.Major {
		return v.Major < other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor < other.Minor
	}
	return v.Patch < other.Patch
}

// ParseVersion parses a version number such as "2.12.0" or "2.12.0-SNAPSHOT".
//
// The suffix after the first "-" is dropped: it names the build, not the number,
// and "_SNAPSHOT" builds answer the same API as their release. Distribution is
// left empty because it is not in the number string; probeVersion fills it from
// the field beside it in the reply.
//
// Three components are required. "2.11" is an error and not "2.11.0": a
// two-part reply means the cluster truncated or the caller passed the wrong
// value, and silently defaulting the patch would make a malformed version look
// like a real one — the version gate then compares against a number nobody
// reported.
func ParseVersion(s string) (Version, error) {
	number, _, _ := strings.Cut(s, "-")

	parts := strings.Split(number, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("parse version %q: want major.minor.patch", s)
	}

	nums := make([]int, 3)
	for i, part := range parts {
		// strconv.Atoi accepts "+1" and "-1"; neither is a version component, and
		// the "-" split above would have mangled a negative anyway. Only plain
		// digits get through.
		if part == "" || strings.IndexFunc(part, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			return Version{}, fmt.Errorf("parse version %q: component %q is not a non-negative integer", s, part)
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			// An all-digit string can still overflow an int. The error names the
			// component rather than passing strconv's through, which talks about
			// the whole number and not about which part of it is impossible.
			return Version{}, fmt.Errorf("parse version %q: component %q is out of range", s, part)
		}
		nums[i] = n
	}

	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}, nil
}

// ClusterVersion returns the cluster version, probing `GET /` at most once for
// the lifetime of the Client.
//
// The probe is lazy and shared. Lazy means New performs no request: the probe
// runs on the first call instead, and that first call is the startup probe —
// startup waits for this answer, and failure is fail-open, so an unreachable
// cluster still starts and its tools report the real connection error on first
// use. Shared because every tool call that needs a version would otherwise pay
// a round trip, which is exactly the per-call `GET /` the Python version was
// criticised for.
//
// A failure is cached as lastErr and returned to every caller that arrives
// after it: no later arrival probes again, so a cluster that recovers does not
// become usable without a restart — after a failed startup probe, the per-call
// CheckVersion gates stay fail-open for the lifetime of the process (the README
// documents this for users). Concurrent callers are served by one probe —
// versionWait is non-nil while a probe is in flight, so later arrivals wait on
// the channel instead of probing in parallel. This function returns the probe's
// real error; only CheckVersion is fail-open.
func (c *Client) ClusterVersion(ctx context.Context) (Version, error) {
	for {
		c.versionMu.Lock()
		if c.version != nil {
			v := *c.version
			c.versionMu.Unlock()
			return v, nil
		}
		if c.lastErr != nil {
			err := c.lastErr
			c.versionMu.Unlock()
			return Version{}, err
		}
		if wait := c.versionWait; wait != nil {
			c.versionMu.Unlock()
			select {
			case <-wait:
				// Re-read: the probe has finished and published its result, so
				// this caller returns that result — the cached version, or the
				// cached error — rather than probing again.
				continue
			case <-ctx.Done():
				return Version{}, NewError(ErrTimeout, 0, "version probe wait cancelled", ctx.Err())
			}
		}
		ready := make(chan struct{})
		c.versionWait = ready
		c.versionMu.Unlock()

		v, err := c.probeVersion(ctx)

		c.versionMu.Lock()
		if err == nil {
			c.version = &v
			c.lastErr = nil
		} else {
			c.lastErr = err
		}
		c.versionWait = nil
		close(ready)
		c.versionMu.Unlock()

		if err != nil {
			return Version{}, err
		}
	}
}

// probeVersion performs the single `GET /` behind ClusterVersion.
//
// It runs outside the cache mutex, so a slow cluster does not block callers that
// arrive with an already-cached version. The SDK's Info call goes through the
// client's own request timeout (opensearch.timeout), which bounds this one
// request like every other.
func (c *Client) probeVersion(ctx context.Context) (Version, error) {
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.InfoResp, error) {
		return c.api.Info(ctx, nil)
	})
	if err != nil {
		return Version{}, err
	}

	v, err := ParseVersion(resp.Version.Number)
	if err != nil {
		return Version{}, err
	}
	// Filled here rather than in ParseVersion: the number and the distribution are
	// two fields of one reply, and ParseVersion only accepts the number.
	v.Distribution = resp.Version.Distribution
	return v, nil
}

// CheckVersion returns ErrUnsupportedVersion when the cluster version is known
// and lower than min, and nil otherwise.
//
// An unknown version is nil on purpose. Fail-open is the rule: a probe that
// fails must not forbid every tool, so the request runs and the cluster answers
// with whatever is really wrong — an auth failure, a refused connection — which
// names the problem better than a fabricated version error would. Fail-open lives
// here alone; ClusterVersion still reports its real error to callers that ask
// directly.
//
// The message names both versions because it reaches the agent: "unsupported"
// without "you have 0.9.0, need 1.0.0" is not actionable.
func (c *Client) CheckVersion(ctx context.Context, min Version) error {
	v, err := c.ClusterVersion(ctx)
	if err != nil {
		return nil // fail-open: an unknown version never blocks a tool
	}
	if v.Less(min) {
		return NewError(ErrUnsupportedVersion, 0,
			fmt.Sprintf("cluster version %s is below the required %s", v, min), nil)
	}
	return nil
}

// IndexDetail returns the raw JSON body of GET /{index}: the index's settings,
// mappings and aliases exactly as the cluster reported them. The tool prints the
// body verbatim, so the wrapper must hand back the exact bytes, not a re-encoded
// struct — a re-encode would reorder keys and drop unknown fields.
//
// The SDK decodes into a typed map (IndicesGetRespData); the raw bytes survive on
// the response, and HijackBody transfers ownership so the caller may retain them
// past the request's lifetime.
func (c *Client) IndexDetail(ctx context.Context, index string) ([]byte, error) {
	req := opensearchapi.IndicesGetReq{Indices: []string{index}}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.IndicesGetResp, error) {
		return c.api.Indices.Get(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// ResolveIndex returns the index names GET /_resolve/index/{pattern} resolved
// to. It is the 403 fallback of the indices listing: when _cat/indices is
// forbidden, the resolved names are all the tool can show.
func (c *Client) ResolveIndex(ctx context.Context, pattern string) ([]string, error) {
	req := opensearchapi.IndicesResolveReq{Indices: []string{pattern}}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.IndicesResolveResp, error) {
		return c.api.Indices.Resolve(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(resp.Indices))
	for i := range resp.Indices {
		names = append(names, resp.Indices[i].Name)
	}
	return names, nil
}
