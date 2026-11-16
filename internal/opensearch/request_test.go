package opensearch

import (
	"errors"
	"io"
	"math"
	"net/url"
	"strings"
	"testing"
)

// truncatedReader yields one error and no bytes, standing in for a connection
// that dies mid-body. The name is specific because later tasks in this package
// need their own failing readers and share one test namespace.
type truncatedReader struct{ err error }

func (r truncatedReader) Read([]byte) (int, error) { return 0, r.err }

func TestURLJoin(t *testing.T) {
	base, _ := url.Parse("https://node1:9200")
	req := Request{Method: "GET", Path: "_cat/indices", Params: url.Values{"format": {"json"}}}

	if got, want := req.URL(base), "https://node1:9200/_cat/indices?format=json"; got != want {
		t.Errorf("URL = %q; want %q", got, want)
	}
}

func TestURLJoinPreservesBasePath(t *testing.T) {
	base, _ := url.Parse("https://gw.example.com/os")
	req := Request{Method: "GET", Path: "/_cluster/health"}

	if got, want := req.URL(base), "https://gw.example.com/os/_cluster/health"; got != want {
		t.Errorf("URL = %q; want %q", got, want)
	}
}

func TestURLDoesNotMutateTheBase(t *testing.T) {
	// Do picks a stored base and calls URL on it per request, so any write back
	// into base.Path accumulates across requests: /os/_search, then
	// /os/_search/_search.
	base, _ := url.Parse("https://node1:9200/os")
	req := Request{Method: "GET", Path: "_search"}

	first := req.URL(base)
	second := req.URL(base)
	if first != second {
		t.Errorf("URL is not idempotent: first %q, second %q", first, second)
	}
	if got, want := base.Path, "/os"; got != want {
		t.Errorf("base.Path mutated: got %q; want %q", got, want)
	}
}

func TestURLReplacesBaseQueryWithParams(t *testing.T) {
	base, _ := url.Parse("https://gw.example.com/os?pretty=1")
	req := Request{Method: "GET", Path: "_cat/indices", Params: url.Values{"format": {"json"}}}

	if got, want := req.URL(base), "https://gw.example.com/os/_cat/indices?format=json"; got != want {
		t.Errorf("URL = %q; want %q", got, want)
	}
}

func TestURLSplitsQueryOutOfThePath(t *testing.T) {
	// GenericOpenSearchApiTool takes an arbitrary path from the agent, and agents
	// send "/_search?size=10". Assigning that to url.Path encodes the "?" as
	// "%3F", so the cluster is asked for an index literally named
	// "_search?size=10". The query has to be split off before the join.
	base, _ := url.Parse("https://node1:9200")
	tests := []struct {
		name string
		req  Request
		want string
	}{
		{"query in path", Request{Path: "/_search?size=10"}, "https://node1:9200/_search?size=10"},
		{"multi-key query in path", Request{Path: "/_cat/indices?v&format=json"}, "https://node1:9200/_cat/indices?v&format=json"},
		{"params win over a query in path", Request{Path: "/_search?size=10", Params: url.Values{"pretty": {"1"}}}, "https://node1:9200/_search?pretty=1"},
		// URL() returns the rendered (escaped) string, so a wildcard comes back as
		// %2A; the server decodes url.Path back to "*", so the cluster still sees
		// /logs-*/_count. Escaping here is correct, not a bug to paper over.
		{"wildcard is escaped once, not mangled", Request{Path: "/logs-*/_count"}, "https://node1:9200/logs-%2A/_count"},
		{"space in path is escaped once", Request{Path: "/my index/_search"}, "https://node1:9200/my%20index/_search"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.req.URL(base); got != tt.want {
				t.Errorf("URL = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestIsWriteMethod(t *testing.T) {
	// Everything that is not GET/HEAD/OPTIONS counts as a write, POST included:
	// the generic endpoint can reach `POST /_bulk` and `POST /_delete_by_query`.
	tests := []struct {
		method string
		want   bool
	}{
		{"GET", false},
		{"HEAD", false},
		{"OPTIONS", false},
		{"POST", true},
		{"PUT", true},
		{"DELETE", true},
		{"PATCH", true},
		{"TRACE", true},
	}
	for _, tt := range tests {
		if got := (Request{Method: tt.method}).IsWriteMethod(); got != tt.want {
			t.Errorf("%s = %v; want %v", tt.method, got, tt.want)
		}
	}
}

func TestLimitBodyAtLimitPasses(t *testing.T) {
	body := strings.Repeat("a", 100)
	got, err := LimitBody(strings.NewReader(body), 100)
	if err != nil {
		t.Fatalf("unexpected error at exactly the limit: %v", err)
	}
	if len(got) != 100 {
		t.Errorf("len = %d; want 100", len(got))
	}
}

func TestLimitBodyOneByteOverFails(t *testing.T) {
	// The marker makes the leak check below meaningful.
	body := strings.Repeat("x", 100) + "SECRET-MARKER"
	_, err := LimitBody(strings.NewReader(body), 100)
	if err == nil {
		t.Fatal("expected error one byte over the limit")
	}
	if Classify(err) != ErrTooLarge {
		t.Errorf("Classify = %v; want too_large", Classify(err))
	}
	// The message reaches logs and the MCP client, so neither the body nor a
	// piece of it may appear in it.
	if strings.Contains(err.Error(), "SECRET-MARKER") {
		t.Errorf("message %q leaks the response body", err.Error())
	}
	if !strings.Contains(err.Error(), "100") {
		t.Errorf("message %q must name the limit", err.Error())
	}
}

func TestLimitBodyZeroMeansUnlimited(t *testing.T) {
	body := strings.Repeat("a", 5000)
	got, err := LimitBody(strings.NewReader(body), 0)
	if err != nil {
		t.Fatalf("unexpected error with max=0: %v", err)
	}
	if len(got) != 5000 {
		t.Errorf("len = %d; want 5000", len(got))
	}
}

func TestLimitBodyMaxInt64IsUnlimited(t *testing.T) {
	// max is int64 and validation accepts any non-negative value. A literal
	// max+1 wraps to a negative number, and io.LimitReader with a negative limit
	// reads nothing: the body would vanish with no error at all.
	body := strings.Repeat("a", 5000)
	got, err := LimitBody(strings.NewReader(body), math.MaxInt64)
	if err != nil {
		t.Fatalf("unexpected error with max=MaxInt64: %v", err)
	}
	if len(got) != 5000 {
		t.Errorf("len = %d; want 5000", len(got))
	}
}

func TestLimitBodyTruncatedBodyIsAnError(t *testing.T) {
	// A server that promises more than it sends makes the reader fail mid-stream.
	// The body is incomplete, so returning it plus a nil error would hand a tool
	// a half-parsed response.
	r := io.MultiReader(strings.NewReader("0123456789"), truncatedReader{io.ErrUnexpectedEOF})
	got, err := LimitBody(r, 100)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v; want io.ErrUnexpectedEOF", err)
	}
	if got != nil {
		t.Errorf("body = %q; want nil on a read error", got)
	}
}

func TestLimitBodyEmptyResponseIsNotAnError(t *testing.T) {
	got, err := LimitBody(strings.NewReader(""), 100)
	if err != nil {
		t.Fatalf("empty body must not error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("len = %d; want 0", len(got))
	}
}

func TestLimitBodyTruncatedBodyUnlimitedIsAlsoAnError(t *testing.T) {
	// The unlimited path must drop the partial body for the same reason; io.ReadAll
	// returns it alongside the error, so a bare `return io.ReadAll(r)` leaks it.
	r := io.MultiReader(strings.NewReader("0123456789"), truncatedReader{io.ErrUnexpectedEOF})
	got, err := LimitBody(r, 0)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v; want io.ErrUnexpectedEOF", err)
	}
	if got != nil {
		t.Errorf("body = %q; want nil on a read error", got)
	}
}

func TestURLQueryPrecedence(t *testing.T) {
	// The three sources in precedence order: Params, then a query inside Path,
	// then the base's own query. Nothing is merged, and a base query carrying a
	// per-tenant routing parameter must not be dropped when there is nothing to
	// override it with.
	tests := []struct {
		name string
		base string
		req  Request
		want string
	}{
		{
			name: "base query survives with nothing to set",
			base: "https://gw.example.com/os?tenant=acme",
			req:  Request{Path: "/_search"},
			want: "https://gw.example.com/os/_search?tenant=acme",
		},
		{
			name: "path query beats base query",
			base: "https://gw.example.com/os?tenant=acme",
			req:  Request{Path: "/_search?size=10"},
			want: "https://gw.example.com/os/_search?size=10",
		},
		{
			name: "params beat a path query and the base query",
			base: "https://gw.example.com/os?tenant=acme",
			req:  Request{Path: "/_search?size=10", Params: url.Values{"pretty": {"1"}}},
			want: "https://gw.example.com/os/_search?pretty=1",
		},
		{
			name: "bare question mark on the base leaves no trailing ?",
			base: "https://gw.example.com/os?",
			req:  Request{Path: "/_search"},
			want: "https://gw.example.com/os/_search",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, err := url.Parse(tt.base)
			if err != nil {
				t.Fatalf("parse %q: %v", tt.base, err)
			}
			if got := tt.req.URL(base); got != tt.want {
				t.Errorf("URL = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestURLEdges(t *testing.T) {
	tests := []struct {
		name string
		base string
		path string
		want string
	}{
		{"base with trailing slash does not double it", "https://gw.example.com/os/", "_search", "https://gw.example.com/os/_search"},
		{"empty path yields the base plus a slash", "https://node1:9200", "", "https://node1:9200/"},
		{"bare slash keeps one slash", "https://node1:9200", "/", "https://node1:9200/"},
		// A literal % is the anti-goal stated on Request: Path is unescaped text,
		// so a percent is escaped once and reaches the cluster as a percent.
		{"literal percent is escaped once", "https://node1:9200", "/logs%2024/_search", "https://node1:9200/logs%252024/_search"},
		// A # in a path is data, not a fragment.
		{"hash is escaped, not a fragment", "https://node1:9200", "/a#b/_search", "https://node1:9200/a%23b/_search"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, err := url.Parse(tt.base)
			if err != nil {
				t.Fatalf("parse %q: %v", tt.base, err)
			}
			if got := (Request{Path: tt.path}).URL(base); got != tt.want {
				t.Errorf("URL = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestIsWriteMethodNormalizesCase(t *testing.T) {
	// The agent supplies the method directly and Python upper-cases it for the
	// same reason: "get" must not be treated as a write, and must not reach the
	// cluster as a lowercase verb either.
	for _, method := range []string{"get", "Get", "gEt", "head", "options"} {
		if (Request{Method: method}).IsWriteMethod() {
			t.Errorf("%q treated as a write; want read", method)
		}
	}
	// An empty method is a write: net/http would turn it into GET, but the gate
	// must not guess.
	if !(Request{Method: ""}).IsWriteMethod() {
		t.Error("empty method treated as a read; want write (fail closed)")
	}
}

func TestLimitBodyNegativeMeansUnlimited(t *testing.T) {
	// Validation rejects a negative max, but the function must still behave: a
	// negative limit that reached io.LimitReader would read nothing, so "no
	// limit" is the only safe reading.
	got, err := LimitBody(strings.NewReader("abc"), -1)
	if err != nil {
		t.Fatalf("unexpected error with negative max: %v", err)
	}
	if string(got) != "abc" {
		t.Errorf("body = %q; want %q", got, "abc")
	}
}

func TestLimitBodyOverLimitReturnsNoBody(t *testing.T) {
	// The refusal path must not hand back the bytes it read past the limit.
	got, err := LimitBody(strings.NewReader(strings.Repeat("a", 101)), 100)
	if err == nil {
		t.Fatal("expected an error")
	}
	if got != nil {
		t.Errorf("body = %q; want nil when the response is too large", got)
	}
}
