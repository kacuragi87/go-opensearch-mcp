package opensearch

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
)

// Request is one call to the cluster as a tool built it, before a node is
// chosen for it.
//
// Path is unescaped text ("my index", not "my%20index"). URL applies the one
// round of escaping a URL needs, and text that arrives already escaped would be
// escaped a second time and reach the cluster as a literal percent sequence.
//
// Body may be empty; ContentType names the media type of Body and is empty when
// there is no payload, so a caller never has to inspect Body to decide whether a
// Content-Type header belongs on the request.
type Request struct {
	Method      string
	Path        string
	Params      url.Values
	Body        []byte
	ContentType string
}

// Response is what the cluster answered. Status is the HTTP status, Header the
// raw headers and Body the payload after the size limit was applied.
//
// Header is kept because Do fills it in for free and two kinds of caller need
// it: one deciding how to render a payload that may be plain text rather than
// JSON (hot threads), and one reading diagnostic headers such as Warning or
// X-Opaque-Id. Nothing in the current call chain reads it yet, so do not invent
// a stronger justification than that.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// URL renders the absolute URL for r against base, joining r.Path onto the
// base's path and using r.Params as the query. base must be non-nil.
//
// base is copied rather than written back into: Do reuses each stored base for
// every request, so mutating base.Path would accumulate the join on every call
// ("/os" becomes "/os/_search", then "/os/_search/_search").
//
// A "?" inside r.Path is split off as the query instead of being escaped into
// the path. GenericOpenSearchApiTool forwards agent-supplied paths such as
// "/_search?size=10", and an escaped "?" asks the cluster for an index literally
// named "_search?size=10", which it answers with a 404.
//
// r.Params replace a query inside r.Path, and replace a query already on base;
// nothing is ever merged, because silently combining two query sources hides
// which of them won. The three cases in precedence order: r.Params, else a query
// inside r.Path, else the base's own query survives untouched. With nothing to
// set the base is left alone, so a request without params does not render a
// trailing "?" — except for a base written with a bare "?" ("https://gw/os?"),
// whose ForceQuery flag is cleared here for the same reason.
func (r Request) URL(base *url.URL) string {
	u := *base

	path, query, hasQuery := r.Path, "", false
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path, query, hasQuery = path[:i], path[i+1:], true
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + "/" + strings.TrimPrefix(path, "/")

	switch {
	case len(r.Params) > 0:
		u.RawQuery = r.Params.Encode()
	case hasQuery:
		u.RawQuery = query
	}
	if u.RawQuery == "" {
		u.ForceQuery = false
	}

	return u.String()
}

// IsWriteMethod reports whether the write gate has to treat r as a mutation.
//
// Everything except GET, HEAD and OPTIONS is a write, POST included. The only
// endpoint the gate shields is GenericOpenSearchApiTool, which forwards an
// arbitrary method, and `POST /_bulk`, `POST /_delete_by_query` and
// `POST /_update_by_query` all change data. Fixed-endpoint tools that POST a
// read (_search, _count, _explain, _msearch, _ppl) are unaffected because the
// gate runs in the generic tool's handler (§5) and never sees their Requests;
// special-casing POST here would open the mutations above to protect nobody.
//
// The method is upper-cased before the comparison. The agent supplies it
// directly, and Python's tool calls .upper() for the same reason; without it
// "get" is a write here, which rejects a read under allow_write = false and
// sends a literal lowercase verb to the cluster under allow_write = true (which
// answers 405/400). An empty method is a write: net/http turns it into GET, but
// this gate must not guess on the caller's behalf. The one cost is that the
// generic tool can only read through GET ?q=/?source=, never POST /_search with
// a DSL body — that is §8's rule for read-only generic access, not an accident.
func (r Request) IsWriteMethod() bool {
	switch strings.ToUpper(r.Method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// LimitBody reads the body r in full when max is not positive and fails with an
// ErrTooLarge error when the body is longer than max.
//
// The cap is enforced by reading max+1 bytes and noticing the extra one rather
// than by trusting Content-Length: a chunked or understated length would
// otherwise walk straight past it. The error names the limit and never the body,
// because its message reaches logs and the MCP client.
//
// On a read error the bytes already read are discarded. A server that truncates
// a body mid-stream makes io.ReadAll return a partial document alongside
// io.ErrUnexpectedEOF, and handing that document on would surface as a confusing
// JSON syntax error instead of the truncation that actually happened. The error
// is wrapped with "read response body" so a log line says which read failed.
func LimitBody(r io.Reader, max int64) ([]byte, error) {
	if max <= 0 {
		// Zero is the documented "no limit"; a negative is rejected by config
		// validation, and reading everything is the only safe reading of it.
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, fmt.Errorf("read response body: %w", err)
		}
		return b, nil
	}

	limit := max
	if limit < math.MaxInt64 {
		// The extra byte is how "over the limit" is detected. Skipping it at
		// MaxInt64 is required, not cosmetic: max is a config int64 whose
		// validation allows MaxInt64, and adding one wraps negative, leaving
		// io.LimitReader reading nothing and the response vanishing with a nil
		// error.
		limit++
	}
	b, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		// Naming the body in the message is what makes a truncated 10 MB response
		// distinguishable in a log from a socket that failed at the dial. %w keeps
		// errors.Is working, so Classify still answers upstream.
		return nil, fmt.Errorf("read response body: %w", err)
	}
	if int64(len(b)) > max {
		return nil, NewError(ErrTooLarge, 0, fmt.Sprintf("response exceeds %d bytes", max), nil)
	}
	return b, nil
}
