package opensearch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
)

// nodesJSON builds an `_nodes/http` reply for the given name → publish_address
// pairs. The envelope is the real one; the fields the client ignores are omitted
// because a decoder that tolerated junk would not be testing anything.
func nodesJSON(pairs ...string) string {
	if len(pairs)%2 != 0 {
		panic("nodesJSON wants name, address pairs")
	}
	var b strings.Builder
	b.WriteString(`{"nodes":{`)
	for i := 0; i < len(pairs); i += 2 {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `%q:{"name":%q,"http":{"publish_address":%q}}`, pairs[i], pairs[i], pairs[i+1])
	}
	b.WriteString(`}}`)
	return b.String()
}

// clusterServer is a test cluster whose `_nodes/http` reply and status are set per
// test.
type clusterServer struct {
	srv *httptest.Server
	// hits counts every request, so a test can prove discovery made exactly one.
	hits atomic.Int64
}

func newClusterServer(t *testing.T, handler http.HandlerFunc) *clusterServer {
	t.Helper()
	cs := &clusterServer{}
	cs.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cs.hits.Add(1)
		handler(w, r)
	}))
	t.Cleanup(cs.srv.Close)
	return cs
}

func (cs *clusterServer) client(t *testing.T, urls ...string) *Client {
	t.Helper()
	cfg := config.Defaults().OpenSearch
	if len(urls) == 0 {
		urls = []string{cs.srv.URL}
	}
	cfg.URL = urls
	cfg.SSLVerify = false
	cfg.Timeout = config.Duration(5 * time.Second)
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestDiscoverNodesParsesPublishAddress(t *testing.T) {
	// A real TLS server, so the seed scheme is https for real rather than an https
	// URL pointed at a plain listener: the scheme describes how this client
	// connects, not how the node addresses itself.
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_nodes/http" {
			t.Errorf("path = %q; want /_nodes/http", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("method = %q; want GET", r.Method)
		}
		fmt.Fprint(w, nodesJSON(
			"n1", "10.0.0.1:9200",
			"n2", "10.0.0.2:9200",
		))
	}))
	defer tlsSrv.Close()
	c := csClient(t, tlsSrv.URL)

	got, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	want := []string{"https://10.0.0.1:9200", "https://10.0.0.2:9200"}
	if !equalStrings(got, want) {
		t.Errorf("nodes = %v; want %v", got, want)
	}
}

func TestDiscoverNodesUsesHTTPSchemeFromSeed(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, nodesJSON("n1", "10.0.0.1:9200"))
	})
	c := cs.client(t) // httptest.NewServer is http

	got, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	want := []string{"http://10.0.0.1:9200"}
	if !equalStrings(got, want) {
		t.Errorf("nodes = %v; want %v (scheme must follow the seed)", got, want)
	}
}

// Discovery exists to make the client use the nodes the cluster reports, so the
// important assertion is not the returned list but where the next request lands.
func TestDiscoverNodesInstallsTheDiscoveredNodes(t *testing.T) {
	var seedHits, discoveredHits atomic.Int64
	discovered := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		discoveredHits.Add(1)
	}))
	defer discovered.Close()

	seed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seedHits.Add(1)
		fmt.Fprint(w, nodesJSON("n1", strings.TrimPrefix(discovered.URL, "http://")))
	}))
	defer seed.Close()

	c := csClient(t, seed.URL)
	if _, err := c.DiscoverNodes(context.Background()); err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}

	before := seedHits.Load()
	for i := 0; i < 3; i++ {
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
			t.Fatalf("Do after discovery: %v", err)
		}
	}
	if got := discoveredHits.Load(); got != 3 {
		t.Errorf("discovered node received %d requests; want 3", got)
	}
	if got := seedHits.Load() - before; got != 0 {
		t.Errorf("seed received %d requests after discovery; want 0", got)
	}
}

func TestDiscoverNodesForbiddenFallsBackToSeeds(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		// Only the discovery endpoint is forbidden; the rest of the cluster works.
		if r.URL.Path == "/_nodes/http" {
			http.Error(w, `{"error":"no permission for [_nodes/http]"}`, http.StatusForbidden)
			return
		}
		fmt.Fprint(w, `{"ok":true}`)
	})
	c := cs.client(t)

	got, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("a 403 must not be an error, got %v", err)
	}
	if want := []string{cs.srv.URL}; !equalStrings(got, want) {
		t.Errorf("nodes = %v; want the seeds %v", got, want)
	}

	// The client must still work on the seeds: that is the whole point of falling
	// back rather than failing the probe.
	if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/_cluster/health"}); err != nil {
		t.Errorf("a rejected discovery must leave the client usable: %v", err)
	}
}

// A 403 is expected and recoverable; a 500 is not. Hiding it behind the seeds would
// make discovery look enabled while it never worked.
func TestDiscoverNodesServerErrorIsReturned(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	c := cs.client(t)

	if _, err := c.DiscoverNodes(context.Background()); err == nil {
		t.Fatal("a 500 must be returned, not swallowed by the seed fallback")
	} else if got := Classify(err); got != ErrUpstream {
		t.Errorf("Classify = %q; want upstream", got)
	}
}

func TestDiscoverNodesHandlesBracketedIPv6(t *testing.T) {
	// The seed is always the httptest server, i.e. http, so the expected scheme is
	// http — the subject here is the brackets, not the scheme.
	tests := []struct {
		name string
		addr string
		want string
	}{
		{
			name: "already bracketed",
			addr: "[::1]:9200",
			want: "http://[::1]:9200",
		},
		{
			name: "unbracketed is rejected rather than double-wrapped",
			addr: "::1:9200",
			want: "", // no usable address, so the seeds come back
		},
		{
			name: "ipv4 mapped stays bracketed",
			addr: "[::ffff:10.0.0.1]:9200",
			want: "http://[::ffff:10.0.0.1]:9200",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, nodesJSON("n1", tt.addr))
			})
			c := cs.client(t, cs.srv.URL)

			got, err := c.DiscoverNodes(context.Background())
			if err != nil {
				t.Fatalf("DiscoverNodes: %v", err)
			}
			if tt.want == "" {
				if want := []string{cs.srv.URL}; !equalStrings(got, want) {
					t.Errorf("nodes = %v; want the seeds %v", got, want)
				}
				return
			}
			if !equalStrings(got, []string{tt.want}) {
				t.Errorf("nodes = %v; want [%q]", got, tt.want)
			}
		})
	}
}

// A 200 with no nodes is not a failure: the cluster answered, it just has nothing
// to report, and the seeds remain the best information available.
func TestDiscoverNodesEmptyNodeMapYieldsSeeds(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"nodes":{}}`)
	})
	c := cs.client(t)

	got, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	if want := []string{cs.srv.URL}; !equalStrings(got, want) {
		t.Errorf("nodes = %v; want the seeds %v", got, want)
	}
}

func TestDiscoverNodesSkipsEmptyPublishAddress(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, nodesJSON(
			"n1", "",
			"n2", "10.0.0.2:9200",
			"n3", "   ",
		))
	})
	c := cs.client(t)

	got, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	if want := []string{"http://10.0.0.2:9200"}; !equalStrings(got, want) {
		t.Errorf("nodes = %v; want %v", got, want)
	}
}

// All addresses empty is the same situation as an empty map: nothing usable came
// back, so the seeds stay.
func TestDiscoverNodesAllEmptyAddressesYieldSeeds(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, nodesJSON("n1", "", "n2", ""))
	})
	c := cs.client(t)

	got, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	if want := []string{cs.srv.URL}; !equalStrings(got, want) {
		t.Errorf("nodes = %v; want the seeds %v", got, want)
	}
}

// Map iteration order is random, so the returned list must be sorted by node name.
// Measured: a 4-node map produced 4 distinct orders across 200 iterations. Without
// the sort the round-robin sequence changes between restarts and any log naming a
// node becomes a moving target.
//
// Every node in the payload runs its own discovery endpoint serving the same
// payload, because a successful discovery replaces the round-robin set: a second
// call would otherwise be sent to 10.0.0.x and time out.
func TestDiscoverNodesOrderIsStable(t *testing.T) {
	// The addresses only exist once the servers are listening, so they are started
	// first and the payload is filled in afterwards. Each server answers discovery
	// with that same payload, because a successful discovery replaces the
	// round-robin set: otherwise the second call would be sent to a 10.0.0.x
	// address and time out.
	var payload string
	var servers []*httptest.Server
	for i := 0; i < 4; i++ {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, payload)
		}))
		servers = append(servers, srv)
		defer srv.Close()
	}

	// Payload names map to the four real servers, so every address is reachable and
	// distinct; node names are deliberately out of order with the addresses.
	names := []string{"n3", "n1", "n4", "n2"}
	var b strings.Builder
	b.WriteString(`{"nodes":{`)
	for i, srv := range servers {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `%q:{"http":{"publish_address":%q}}`, names[i], strings.TrimPrefix(srv.URL, "http://"))
	}
	b.WriteString(`}}`)
	payload = b.String()

	c := csClient(t, servers[0].URL)

	first, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	for i := 0; i < 20; i++ {
		got, err := c.DiscoverNodes(context.Background())
		if err != nil {
			t.Fatalf("call %d: %v", i+2, err)
		}
		if !equalStrings(got, first) {
			t.Fatalf("call %d returned %v; want the first result %v", i+2, got, first)
		}
	}

	// Sorted by node name n1..n4, which is servers[1], servers[3], servers[0],
	// servers[2].
	want := []string{servers[1].URL, servers[3].URL, servers[0].URL, servers[2].URL}
	if !equalStrings(first, want) {
		t.Errorf("order = %v; want sorted by node name %v", first, want)
	}
}

// Two names can publish the same address — a node restarted with a new name, or a
// load balancer in front of several nodes. Sending the same request target twice
// would skew the round-robin, so duplicates collapse.
func TestDiscoverNodesDeduplicatesAddresses(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, nodesJSON(
			"n1", "10.0.0.1:9200",
			"n2", "10.0.0.1:9200",
			"n3", "10.0.0.2:9200",
		))
	})
	c := cs.client(t)

	got, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	want := []string{"http://10.0.0.1:9200", "http://10.0.0.2:9200"}
	if !equalStrings(got, want) {
		t.Errorf("nodes = %v; want %v", got, want)
	}
}

// publish_address has carried a scheme in some versions and "host/ip:port" in
// others. Both are usable and neither should be mangled.
func TestDiscoverNodesAcceptsAlternateAddressShapes(t *testing.T) {
	tests := []struct {
		name string
		addr string
		want string
	}{
		{"already a URL", "https://10.0.0.1:9200", "https://10.0.0.1:9200"},
		{"host slash address", "node1/10.0.0.1:9200", "http://10.0.0.1:9200"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, nodesJSON("n1", tt.addr))
			})
			c := cs.client(t)

			got, err := c.DiscoverNodes(context.Background())
			if err != nil {
				t.Fatalf("DiscoverNodes: %v", err)
			}
			if !equalStrings(got, []string{tt.want}) {
				t.Errorf("nodes = %v; want [%q]", got, tt.want)
			}
		})
	}
}

func TestDiscoverNodesInvalidJSONIsAnError(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"nodes":`)
	})
	c := cs.client(t)

	_, err := c.DiscoverNodes(context.Background())
	if err == nil {
		t.Fatal("want an error for an undecodable reply")
	}
	if !strings.Contains(err.Error(), "_nodes/http") {
		t.Errorf("error %q should name the endpoint", err.Error())
	}
}

// The returned slice must be a copy: a caller that sorts or truncates it must not
// change the client's configured seeds.
func TestDiscoverNodesSeedsAreCopied(t *testing.T) {
	cs := newClusterServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	})
	c := cs.client(t)

	first, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	first[0] = "http://mutated:1"

	second, err := c.DiscoverNodes(context.Background())
	if err != nil {
		t.Fatalf("DiscoverNodes: %v", err)
	}
	if second[0] != cs.srv.URL {
		t.Errorf("second call returned %q; the caller's edit leaked into the client", second[0])
	}
}

// Discovery runs while tool calls are in flight. The swap must be race-free, and a
// request must never index past the end of the list it took its base from.
//
// The payload alternates between a one-node and a five-node reply, so the installed
// list oscillates between those lengths for the whole run rather than changing once.
// That matters: the bug this guards against is taking the base from one snapshot and
// the length from another, and the only way that indexes out of range is a short
// snapshot paired with a long length. Measured with a fixed one-node payload and a
// one-node discovery reply, a build that re-loads the pointer for the length passes
// this test, because equal lengths can never disagree.
func TestDiscoverNodesConcurrentWithDoIsRaceFree(t *testing.T) {
	var hits [5]atomic.Int64
	var payloadMu sync.Mutex
	var payloads [2]string
	var which atomic.Int64

	servers := make([]*httptest.Server, 0, 5)
	for i := 0; i < 5; i++ {
		i := i
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/_nodes/http" {
				payloadMu.Lock()
				p := payloads[which.Add(1)%2]
				payloadMu.Unlock()
				fmt.Fprint(w, p)
				return
			}
			hits[i].Add(1)
		}))
		defer srv.Close()
		servers = append(servers, srv)
	}

	// One node, then all five, then one again — the list length flips while
	// requests are in flight.
	payloadMu.Lock()
	payloads[0] = nodesJSON("n1", strings.TrimPrefix(servers[0].URL, "http://"))
	payloads[1] = nodesJSON(
		"n1", strings.TrimPrefix(servers[0].URL, "http://"),
		"n2", strings.TrimPrefix(servers[1].URL, "http://"),
		"n3", strings.TrimPrefix(servers[2].URL, "http://"),
		"n4", strings.TrimPrefix(servers[3].URL, "http://"),
		"n5", strings.TrimPrefix(servers[4].URL, "http://"),
	)
	payloadMu.Unlock()

	c := csClient(t, servers[0].URL)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				// Errors are not the subject; a race or an index panic is.
				_, _ = c.Do(ctx, Request{Method: "GET", Path: "/"})
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 50; j++ {
			if _, err := c.DiscoverNodes(ctx); err != nil {
				t.Errorf("DiscoverNodes: %v", err)
			}
		}
	}()
	wg.Wait()

	// The multi-node payload must actually have served traffic: a run where every
	// install failed would be race-free and prove nothing about a longer list.
	total := int64(0)
	for i := range hits {
		total += hits[i].Load()
	}
	if total == 0 {
		t.Error("no discovered node served a request; the test proved nothing")
	}
	if hits[1].Load()+hits[2].Load()+hits[3].Load()+hits[4].Load() == 0 {
		t.Error("only the first node served traffic; the longer list was never installed")
	}
}

// The scheme is taken from the FIRST seed, not the last. The list is documented as
// nodes of one cluster, so a mixed list is a misconfiguration — but when one appears,
// the answer must not depend on list order. A single-seed test cannot see this: with
// one element, first and last are the same element.
func TestSeedSchemeUsesTheFirstSeed(t *testing.T) {
	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{"https://node1:9200", "http://node2:9200"}
	cfg.SSLVerify = false
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	if got := c.seedScheme(); got != "https" {
		t.Errorf("seedScheme = %q; want https from the first seed", got)
	}

	// A single http seed must yield http, so the function is not pinned to https.
	cfg.URL = []string{"http://node1:9200"}
	c2, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c2.Close()
	if got := c2.seedScheme(); got != "http" {
		t.Errorf("seedScheme = %q; want http", got)
	}
}

// storeNodes documents two invariants that no other test can see: it copies the
// caller's slice, and it leaves the round-robin counter alone. Both are cheap to
// pin here and both would be silent to break.
func TestStoreNodesCopiesAndKeepsTheCounter(t *testing.T) {
	c := csClient(t, "http://127.0.0.1:1")

	original := []*url.URL{{Scheme: "http", Host: "one:9200"}, {Scheme: "http", Host: "two:9200"}}
	c.storeNodes(original)

	// Mutating the caller's slice must not change the installed set.
	original[0] = &url.URL{Scheme: "http", Host: "mutated:1"}
	got := *c.nodes.Load()
	if len(got) != 2 || got[0].Host != "one:9200" {
		t.Fatalf("installed set = %v; the caller's later write leaked in", got)
	}

	// Take some tickets, then install again: the counter must not rewind, or the
	// round-robin sequence jumps for no reason a reader could explain.
	for i := 0; i < 5; i++ {
		c.next.Add(1)
	}
	before := c.next.Load()
	c.storeNodes(original)
	if after := c.next.Load(); after != before {
		t.Errorf("counter went %d -> %d across a store; storeNodes must not reset it", before, after)
	}
}

func csClient(t *testing.T, rawURL string) *Client {
	t.Helper()
	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{rawURL}
	cfg.SSLVerify = false
	cfg.Timeout = config.Duration(5 * time.Second)
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
