package opensearch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
)

// versionJSON is the GET / reply the version probe reads: the number it parses
// and the distribution it reports alongside it.
func versionJSON(number, distribution string) string {
	return fmt.Sprintf(`{"version":{"number":%q,"distribution":%q}}`, number, distribution)
}

// newVersionServer starts a cluster whose GET / answer is versionJSON(number,
// "opensearch") and counts every request it receives. A test that cares about
// the distribution passes its own handler instead.
func newVersionServer(t *testing.T, number string) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/" {
			t.Errorf("probe = %s %s; want GET /", r.Method, r.URL.Path)
		}
		fmt.Fprint(w, versionJSON(number, "opensearch"))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in      string
		want    Version
		wantErr bool
	}{
		{"2.12.0", Version{Major: 2, Minor: 12, Patch: 0}, false},
		// The suffix is part of the build, not part of the number: it is dropped
		// and Distribution stays empty, because ParseVersion only sees the number.
		{"2.12.0-SNAPSHOT", Version{Major: 2, Minor: 12, Patch: 0}, false},
		{"3.0.0", Version{Major: 3}, false},
		// Two parts is a truncation, not a patch-0 version: rejecting it keeps a
		// malformed reply from looking like a real version.
		{"2.11", Version{}, true},
		{"foo", Version{}, true},
		{"", Version{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseVersion(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseVersion(%q) = %+v, nil; want an error", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseVersion(%q): %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("ParseVersion(%q) = %+v; want %+v", tt.in, got, tt.want)
			}
			if got.Distribution != "" {
				t.Errorf("ParseVersion(%q).Distribution = %q; ParseVersion must leave it empty", tt.in, got.Distribution)
			}
		})
	}
}

func TestVersionLess(t *testing.T) {
	tests := []struct {
		name string
		a, b Version
		want bool
	}{
		{"minor lower", Version{Major: 2, Minor: 11, Patch: 1}, Version{Major: 2, Minor: 12}, true},
		{"patch lower", Version{Major: 2, Minor: 12, Patch: 0}, Version{Major: 2, Minor: 12, Patch: 1}, true},
		{"equal", Version{Major: 2, Minor: 12}, Version{Major: 2, Minor: 12}, false},
		{"higher", Version{Major: 2, Minor: 12, Patch: 1}, Version{Major: 2, Minor: 12}, false},
		{"major wins over minor", Version{Major: 3}, Version{Major: 2, Minor: 99, Patch: 9}, false},
		// Distribution is descriptive text; two versions that differ only in it
		// compare equal, which is what lets a probed version and a literal one be
		// used interchangeably.
		{"distribution ignored", Version{Major: 2, Minor: 12, Distribution: "opensearch"}, Version{Major: 2, Minor: 12}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.Less(tt.b); got != tt.want {
				t.Errorf("%s.Less(%s) = %v; want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

// String is contract, not styling: CheckVersion puts a Version in a tool error
// and Task 13 puts one in a metric label, so the rendering has to be one stable
// label value with no SNAPSHOT suffix and no distribution.
func TestVersionString(t *testing.T) {
	tests := []struct {
		v    Version
		want string
	}{
		{Version{Major: 2, Minor: 12}, "2.12.0"},
		{Version{Major: 2, Minor: 12, Distribution: "opensearch"}, "2.12.0"},
		{Version{}, "0.0.0"},
	}
	for _, tt := range tests {
		if got := tt.v.String(); got != tt.want {
			t.Errorf("%+v.String() = %q; want %q", tt.v, got, tt.want)
		}
	}

	parsed, err := ParseVersion("2.12.0-SNAPSHOT")
	if err != nil {
		t.Fatalf("ParseVersion: %v", err)
	}
	if got := parsed.String(); got != "2.12.0" {
		t.Errorf("ParseVersion(%q).String() = %q; want 2.12.0 with no suffix", "2.12.0-SNAPSHOT", got)
	}
}

func TestClusterVersionIsProbedOnce(t *testing.T) {
	srv, hits := newVersionServer(t, "2.12.0")
	c := newTestClient(t, srv.URL, nil)

	const callers = 5
	start := make(chan struct{})
	versions := make([]Version, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start // hold every caller until they can race for the probe
			versions[i], errs[i] = c.ClusterVersion(context.Background())
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d: ClusterVersion: %v", i, err)
		}
	}
	want := Version{Major: 2, Minor: 12, Distribution: "opensearch"}
	for i, v := range versions {
		if v != want {
			t.Errorf("caller %d: version = %+v; want %+v", i, v, want)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("GET / hits = %d; want 1 (one cached probe for %d callers)", got, callers)
	}
}

// A failed probe must not poison the cache: the entry stays empty so the next
// call retries, which is what lets a tool work once the cluster recovers.
func TestClusterVersionErrorIsNotCached(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, versionJSON("2.12.0", "opensearch"))
	}))
	t.Cleanup(srv.Close)
	c := newTestClient(t, srv.URL, nil)

	if _, err := c.ClusterVersion(context.Background()); err == nil {
		t.Fatal("first ClusterVersion succeeded; want the 500 to surface")
	} else if got := Classify(err); got != ErrUpstream {
		t.Errorf("Classify(first error) = %q; want %q", got, ErrUpstream)
	}

	v, err := c.ClusterVersion(context.Background())
	if err != nil {
		t.Fatalf("second ClusterVersion: %v; a failed probe must not be cached", err)
	}
	if want := (Version{Major: 2, Minor: 12, Distribution: "opensearch"}); v != want {
		t.Errorf("version = %+v; want %+v", v, want)
	}
	if got := hits.Load(); got != 2 {
		t.Errorf("GET / hits = %d; want 2 (one failing probe, one retry)", got)
	}
}

// Startup must not depend on the cluster: New performs no request, and the single
// probe happens on the first call that needs a version.
func TestClusterVersionFailureDoesNotBlockStartup(t *testing.T) {
	srv, hits := newVersionServer(t, "2.12.0")
	c := newTestClient(t, srv.URL, nil)

	if got := hits.Load(); got != 0 {
		t.Fatalf("GET / hits after New = %d; want 0 (New must not probe)", got)
	}

	if _, err := c.ClusterVersion(context.Background()); err != nil {
		t.Fatalf("ClusterVersion: %v", err)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("GET / hits after the first ClusterVersion = %d; want 1 (lazy probe)", got)
	}
}

// The failure mode this pins: a mutex released before the probe completes lets
// every caller start its own probe, so the server sees 20 requests instead of 1.
// The handler is held open briefly so the callers really do overlap with it.
func TestClusterVersionServesConcurrentCallersFromOneProbe(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		time.Sleep(50 * time.Millisecond)
		fmt.Fprint(w, versionJSON("2.12.0", "opensearch"))
	}))
	t.Cleanup(srv.Close)
	c := newTestClient(t, srv.URL, nil)

	const callers = 20
	start := make(chan struct{})
	versions := make([]Version, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			versions[i], errs[i] = c.ClusterVersion(context.Background())
		}(i)
	}
	close(start)
	wg.Wait()

	want := Version{Major: 2, Minor: 12, Distribution: "opensearch"}
	for i := range versions {
		if errs[i] != nil {
			t.Fatalf("caller %d: ClusterVersion: %v", i, errs[i])
		}
		if versions[i] != want {
			t.Errorf("caller %d: version = %+v; want %+v", i, versions[i], want)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("GET / hits = %d; want 1 for %d concurrent callers", got, callers)
	}
}

// Fail-open lives only here: a tool is blocked on a known-and-lower version, and
// an unknown version never blocks it, because the real error then comes from the
// request the tool makes.
func TestCheckVersionFailsOnlyWhenKnownAndLower(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		min     Version
		wantErr ErrorType
		// wantMessage are substrings the error must carry: "unsupported" without
		// "you have 2.11.0, need 2.12.0" is not actionable.
		wantMessage []string
	}{
		{
			name:        "known and lower",
			handler:     func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, versionJSON("2.11.0", "opensearch")) },
			min:         Version{Major: 2, Minor: 12},
			wantErr:     ErrUnsupportedVersion,
			wantMessage: []string{"2.11.0", "2.12.0"},
		},
		{
			name:    "known and equal",
			handler: func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, versionJSON("2.12.0", "opensearch")) },
			min:     Version{Major: 2, Minor: 12},
		},
		{
			name:    "known and higher",
			handler: func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, versionJSON("2.13.0", "opensearch")) },
			min:     Version{Major: 2, Minor: 12},
		},
		{
			name:    "unknown",
			handler: func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", http.StatusInternalServerError) },
			min:     Version{Major: 2, Minor: 12},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			t.Cleanup(srv.Close)
			c := newTestClient(t, srv.URL, nil)

			err := c.CheckVersion(context.Background(), tt.min)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("CheckVersion = %v; want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("CheckVersion = nil; want %q", tt.wantErr)
			}
			if got := Classify(err); got != tt.wantErr {
				t.Errorf("Classify(err) = %q; want %q", got, tt.wantErr)
			}
			for _, want := range tt.wantMessage {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %s", err, want)
				}
			}
		})
	}
}

// The probe's deadline comes from version_probe_timeout, not from the client-wide
// opensearch.timeout: a slow GET / must not hold a tool call for 30 seconds.
func TestVersionProbeRespectsItsOwnTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Hold the reply well past the probe timeout but far below the 5s
		// client timeout newTestClient sets.
		time.Sleep(200 * time.Millisecond)
		fmt.Fprint(w, versionJSON("2.12.0", "opensearch"))
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(cfg *config.OpenSearch) {
		cfg.VersionProbeTimeout = config.Duration(20 * time.Millisecond)
	})

	start := time.Now()
	_, err := c.ClusterVersion(context.Background())
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("ClusterVersion succeeded; want the probe deadline to fire")
	}
	if got := Classify(err); got != ErrTimeout {
		t.Fatalf("Classify(err) = %q; want %q (err: %v)", got, ErrTimeout, err)
	}
	if elapsed >= 150*time.Millisecond {
		t.Errorf("ClusterVersion returned after %v; want it to give up well before the server's 200ms reply", elapsed)
	}
}
