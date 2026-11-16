package opensearch

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
)

// newTestClient builds a client pointed at url with no auth and TLS verification
// off, which every test overrides only where it is the subject.
func newTestClient(t *testing.T, rawURL string, tweak func(*config.OpenSearch)) *Client {
	t.Helper()
	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{rawURL}
	cfg.SSLVerify = false
	cfg.Timeout = config.Duration(5 * time.Second)
	if tweak != nil {
		tweak(&cfg)
	}
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestAuthHeaders(t *testing.T) {
	tests := []struct {
		name     string
		tweak    func(*config.OpenSearch)
		wantAuth string
	}{
		{
			name:     "basic auth with password",
			tweak:    func(c *config.OpenSearch) { c.Username, c.Password = "admin", "secret" },
			wantAuth: "Basic " + base64.StdEncoding.EncodeToString([]byte("admin:secret")),
		},
		{
			name:  "empty password sends nothing",
			tweak: func(c *config.OpenSearch) { c.Username, c.Password = "admin", "" },
		},
		{
			name:  "username alone sends nothing",
			tweak: func(c *config.OpenSearch) { c.Username, c.Password = "", "secret" },
		},
		{
			name: "no_auth wins over credentials",
			tweak: func(c *config.OpenSearch) {
				c.Username, c.Password, c.NoAuth = "admin", "secret", true
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Get("Authorization")
				w.WriteHeader(http.StatusOK)
			}))
			defer srv.Close()

			c := newTestClient(t, srv.URL, tt.tweak)
			if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
				t.Fatalf("Do: %v", err)
			}
			if got != tt.wantAuth {
				t.Errorf("Authorization = %q; want %q", got, tt.wantAuth)
			}
		})
	}
}

// net/http sends URL userinfo as basic auth by itself, which would bypass
// no_auth = true. The credentials are lifted out of the URL instead.
func TestEmbeddedUserinfoIsAdoptedAndRemoved(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
	}))
	defer srv.Close()

	withUserinfo := strings.Replace(srv.URL, "://", "://admin:secret@", 1)

	t.Run("adopted as credentials", func(t *testing.T) {
		gotAuth = ""
		c := newTestClient(t, withUserinfo, nil)
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
			t.Fatalf("Do: %v", err)
		}
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("admin:secret"))
		if gotAuth != want {
			t.Errorf("Authorization = %q; want %q", gotAuth, want)
		}
	})

	t.Run("no_auth still suppresses them", func(t *testing.T) {
		gotAuth = ""
		c := newTestClient(t, withUserinfo, func(c *config.OpenSearch) { c.NoAuth = true })
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
			t.Fatalf("Do: %v", err)
		}
		if gotAuth != "" {
			t.Errorf("Authorization = %q; want none with no_auth", gotAuth)
		}
	})

	// Half-set config credentials must not silently fall back to anonymous access.
	// The URL's userinfo is stripped either way, so adopting it only when BOTH
	// config fields are empty would leave a username with no password, which
	// applyAuth reads as anonymous — two sources configured, no header sent.
	t.Run("config username plus URL password completes the pair", func(t *testing.T) {
		gotAuth = ""
		c := newTestClient(t, withUserinfo, func(c *config.OpenSearch) { c.Username = "configured" })
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
			t.Fatalf("Do: %v", err)
		}
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("configured:secret"))
		if gotAuth != want {
			t.Errorf("Authorization = %q; want %q (the URL supplies the missing password)", gotAuth, want)
		}
	})

	// The converse: configured credentials win over the URL's, field by field.
	t.Run("config credentials win over the URL", func(t *testing.T) {
		gotAuth = ""
		c := newTestClient(t, withUserinfo, func(c *config.OpenSearch) {
			c.Username, c.Password = "configured", "configured-pw"
		})
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
			t.Fatalf("Do: %v", err)
		}
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("configured:configured-pw"))
		if gotAuth != want {
			t.Errorf("Authorization = %q; want %q", gotAuth, want)
		}
	})
}

func TestUserAgentAndMethodAndBody(t *testing.T) {
	var method, userAgent, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		userAgent = r.Header.Get("User-Agent")
		b, _ := io.ReadAll(r.Body)
		body = string(b)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	_, err := c.Do(context.Background(), Request{Method: "POST", Path: "/_search", Body: []byte(`{"query":{}}`)})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if method != "POST" {
		t.Errorf("method = %q; want POST", method)
	}
	if body != `{"query":{}}` {
		t.Errorf("body = %q; want the bytes passed in", body)
	}
	// Exact, not a prefix: the format is documented, and a prefix check would also
	// pass for "mcp-opensearch/" with an empty version or a doubled suffix.
	if want := "mcp-opensearch/" + buildinfo.Version; userAgent != want {
		t.Errorf("User-Agent = %q; want %q", userAgent, want)
	}
}

func TestContentTypeIsOnlySentWhenSet(t *testing.T) {
	// Presence, not value: Header.Set("Content-Type", "") still puts the header on
	// the wire with an empty value, so comparing r.Header.Get against "" cannot
	// tell "not sent" from "sent empty". Measured on a raw listener.
	for _, ct := range []string{"", "application/json"} {
		t.Run("content type "+ct, func(t *testing.T) {
			var values []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				values = append([]string(nil), r.Header.Values("Content-Type")...)
			}))
			defer srv.Close()

			c := newTestClient(t, srv.URL, nil)
			if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/", ContentType: ct}); err != nil {
				t.Fatalf("Do: %v", err)
			}
			if ct == "" {
				if len(values) != 0 {
					t.Errorf("Content-Type sent as %q; want the header absent", values)
				}
				return
			}
			if len(values) != 1 || values[0] != ct {
				t.Errorf("Content-Type = %v; want [%q]", values, ct)
			}
		})
	}
}

// Do reuses each stored base for every request, so URL must not mutate it. A
// regression here turns the second request into /os/_search/_search.
func TestRepeatedRequestsDoNotAccumulateThePath(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL+"/os", nil)
	for i := 0; i < 3; i++ {
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/_search"}); err != nil {
			t.Fatalf("Do: %v", err)
		}
	}
	for i, p := range paths {
		if p != "/os/_search" {
			t.Errorf("request %d path = %q; want /os/_search", i+1, p)
		}
	}
}

func TestRoundRobinAcrossURLs(t *testing.T) {
	var a, b atomic.Int64
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.Add(1) }))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { b.Add(1) }))
	defer srvB.Close()

	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{srvA.URL, srvB.URL}
	cfg.SSLVerify = false
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	for i := 0; i < 4; i++ {
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
			t.Fatalf("Do: %v", err)
		}
	}
	if a.Load() != 2 || b.Load() != 2 {
		t.Errorf("hits = %d/%d; want 2/2", a.Load(), b.Load())
	}
}

// The first request must reach the first configured node. Atomic.Add returns 1
// before the modulo, so a naive `bases[n.Add(1) % len]` silently starts at the
// second node — an even distribution that hides the bug.
func TestFirstRequestGoesToTheFirstURL(t *testing.T) {
	var order []string
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { order = append(order, "A") }))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { order = append(order, "B") }))
	defer srvB.Close()

	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{srvA.URL, srvB.URL}
	cfg.SSLVerify = false
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	for i := 0; i < 2; i++ {
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
			t.Fatalf("Do: %v", err)
		}
	}
	if want := []string{"A", "B"}; len(order) != 2 || order[0] != want[0] || order[1] != want[1] {
		t.Errorf("order = %v; want %v", order, want)
	}
}

func TestConcurrentDoIsRaceFreeAndEvenlyDistributed(t *testing.T) {
	var a, b atomic.Int64
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.Add(1) }))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { b.Add(1) }))
	defer srvB.Close()

	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{srvA.URL, srvB.URL}
	cfg.SSLVerify = false
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
				t.Errorf("Do: %v", err)
			}
		}()
	}
	wg.Wait()
	if a.Load() != 100 || b.Load() != 100 {
		t.Errorf("hits = %d/%d; want 100/100", a.Load(), b.Load())
	}
}

func TestNon2xxBecomesTypedError(t *testing.T) {
	tests := []struct {
		status   int
		wantType ErrorType
	}{
		{401, ErrAuth},
		{403, ErrAuth},
		{404, ErrNotFound},
		{408, ErrTimeout},
		{429, ErrUpstream},
		{500, ErrUpstream},
		{503, ErrUpstream},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				io.WriteString(w, `{"error":"boom"}`)
			}))
			defer srv.Close()

			c := newTestClient(t, srv.URL, nil)
			_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
			if err == nil {
				t.Fatalf("status %d: want an error", tt.status)
			}
			if got := Classify(err); got != tt.wantType {
				t.Errorf("Classify = %q; want %q", got, tt.wantType)
			}
			var typed *Error
			if !errors.As(err, &typed) {
				t.Fatalf("err is %T; want *Error", err)
			}
			if typed.Status != tt.status {
				t.Errorf("Status = %d; want %d", typed.Status, tt.status)
			}
			if !strings.Contains(err.Error(), "boom") {
				t.Errorf("message %q must carry the cluster's explanation", err.Error())
			}
		})
	}
}

// errorTypeForStatus returns "" for 2xx as the "no error" sentinel, and Classify
// reads an empty Type as upstream. A forgotten `if t != ""` would turn every
// successful call into an upstream failure, so this test is the one that catches
// it.
func TestSuccessIsNotAnError(t *testing.T) {
	for _, status := range []int{200, 201, 204} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// A header the caller can only see through Response.Header.
				w.Header().Set("X-Opaque-Id", "abc123")
				w.WriteHeader(status)
				if status != 204 {
					io.WriteString(w, `{"ok":true}`)
				}
			}))
			defer srv.Close()

			c := newTestClient(t, srv.URL, nil)
			resp, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
			if err != nil {
				t.Fatalf("status %d returned an error: %v", status, err)
			}
			if resp.Status != status {
				t.Errorf("Status = %d; want %d", resp.Status, status)
			}
			// Response.Header is part of the contract: x-opaque-id is how a
			// caller correlates its request with the cluster's logs.
			if got := resp.Header.Get("X-Opaque-Id"); got != "abc123" {
				t.Errorf("Header X-Opaque-Id = %q; want abc123", got)
			}
		})
	}
}

func TestTooLargeSuccessResponseIsRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, strings.Repeat("a", 200))
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *config.OpenSearch) { c.MaxResponseSize = 100 })
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("want an error for an oversized response")
	}
	if got := Classify(err); got != ErrTooLarge {
		t.Errorf("Classify = %q; want too_large", got)
	}
	// Status 0 is the contract for "no response status": a 2xx body that exceeded
	// the limit was not an HTTP failure, and reporting a status here would make it
	// look like the cluster rejected the request.
	var typed *Error
	if errors.As(err, &typed) && typed.Status != 0 {
		t.Errorf("Status = %d; want 0 for a size-limit rejection", typed.Status)
	}
}

// A non-2xx body is capped at the message limit, not at max_response_size, and the
// status wins over the size: a 502 with a large HTML page is an upstream failure.
func TestOversizedErrorBodyStillClassifiesAsUpstream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		io.WriteString(w, strings.Repeat("x", 100_000))
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *config.OpenSearch) { c.MaxResponseSize = 100 })
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("want an error")
	}
	if got := Classify(err); got != ErrUpstream {
		t.Errorf("Classify = %q; want upstream, not too_large", got)
	}
	if len(err.Error()) > 512+len("HTTP 502: ")+16 {
		t.Errorf("message is %d bytes; want it capped near 512", len(err.Error()))
	}
}

func TestResponseBodyIsCappedAtMaxResponseSizeExactly(t *testing.T) {
	body := strings.Repeat("a", 100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, body)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *config.OpenSearch) { c.MaxResponseSize = 100 })
	resp, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err != nil {
		t.Fatalf("a body of exactly the limit must pass: %v", err)
	}
	if string(resp.Body) != body {
		t.Errorf("body = %q; want the full %d bytes", resp.Body, len(body))
	}
}

func TestErrorBodyIsTruncatedTo512BytesWithoutSplittingARune(t *testing.T) {
	// "€" is three bytes and 512 is not a multiple of three, so a naive 512-byte
	// cut lands mid-rune here — unlike "é" (two bytes, 512 % 2 == 0) and the
	// four-byte runes (512 % 4 == 0), which a wrong implementation would pass.
	// The ASCII prefix moves the boundary to the other two alignments in turn.
	for _, prefix := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("ascii prefix %d", prefix), func(t *testing.T) {
			testErrorTruncation(t, strings.Repeat("x", prefix)+strings.Repeat("€", 400))
		})
	}
}

func testErrorTruncation(t *testing.T, body string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, body)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *config.OpenSearch) { c.MaxResponseSize = 1 << 20 })
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	// The 512-byte read cap is what bounds the message; truncateUTF8's job is only
	// to avoid ending mid-rune. Both halves are asserted, because a check for the
	// U+FFFD replacement character would not notice raw invalid bytes: string(b)
	// keeps them as they are, and only a decoder turns them into U+FFFD.
	if len(msg) > 512+len("HTTP 400: ")+16 {
		t.Errorf("message is %d bytes; want it capped near 512", len(msg))
	}
	if len(msg) < 500 {
		t.Errorf("message is only %d bytes; want it close to the 512-byte cap", len(msg))
	}
	if !utf8.ValidString(msg) {
		t.Error("message is not valid UTF-8: the cut split a rune")
	}
}

func TestEmptyErrorBodyStillNamesTheStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Errorf("message %q must name the status", err.Error())
	}
}

func TestInvalidURLIsRejectedAtConstruction(t *testing.T) {
	tests := []struct {
		name    string
		urls    []string
		wantSub string
	}{
		{"junk", []string{"not a url"}, "not a url"},
		{"no scheme", []string{"node1:9200"}, "node1:9200"},
		{"unsupported scheme", []string{"ftp://node1:9200"}, "ftp"},
		{"no host", []string{"https://"}, "host"},
		// url.Parse accepts this and fails later at dial time otherwise.
		{"bad port", []string{"https://node1:badport"}, "node1"},
		// n % len(bases) would be a divide by zero, i.e. a panic.
		{"empty list", nil, "opensearch.url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.Defaults().OpenSearch
			cfg.URL = tt.urls
			cfg.SSLVerify = false
			_, err := New(cfg, nil)
			if err == nil {
				t.Fatalf("New accepted %v", tt.urls)
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Errorf("error %q must name %q", err.Error(), tt.wantSub)
			}
		})
	}
}

// A password in a URL must never reach an error message: the message goes to the
// log and to the startup output.
func TestURLParseErrorDoesNotLeakThePassword(t *testing.T) {
	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{"https://admin:s3cret@node1:9200/%zz"}
	_, err := New(cfg, nil)
	if err == nil {
		t.Fatal("want an error for an unparseable URL")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error %q leaks the password", err.Error())
	}
	if !strings.Contains(err.Error(), "xxxxx") {
		t.Errorf("error %q should show the URL is redacted", err.Error())
	}
}

func TestTLSVerificationCanBeDisabled(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	defer srv.Close()

	t.Run("ssl_verify true fails against a self-signed cert", func(t *testing.T) {
		cfg := config.Defaults().OpenSearch
		cfg.URL = []string{srv.URL}
		cfg.SSLVerify = true
		c, err := New(cfg, nil)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		defer c.Close()
		if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err == nil {
			t.Fatal("want a certificate error")
		}
	})

	t.Run("ssl_verify false succeeds", func(t *testing.T) {
		c := newTestClient(t, srv.URL, nil)
		resp, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
		if err != nil {
			t.Fatalf("Do: %v", err)
		}
		if string(resp.Body) != "ok" {
			t.Errorf("body = %q; want ok", resp.Body)
		}
	})
}

func TestCACertIsLoaded(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	defer srv.Close()

	caPath := writeCertPEM(t, srv.Certificate())

	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{srv.URL}
	cfg.SSLVerify = true
	cfg.CACertPath = caPath
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	resp, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err != nil {
		t.Fatalf("Do with a trusted CA: %v", err)
	}
	if string(resp.Body) != "ok" {
		t.Errorf("body = %q; want ok", resp.Body)
	}
}

func TestCACertPathWithJunkIsRejected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(path, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{"https://localhost:9200"}
	cfg.CACertPath = path
	_, err := New(cfg, nil)
	if err == nil || !strings.Contains(err.Error(), "ca_cert_path") {
		t.Fatalf("want a ca_cert_path error, got %v", err)
	}
}

func TestMissingCACertFileIsRejected(t *testing.T) {
	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{"https://localhost:9200"}
	cfg.CACertPath = filepath.Join(t.TempDir(), "absent.crt")
	_, err := New(cfg, nil)
	if err == nil || !strings.Contains(err.Error(), "ca_cert_path") {
		t.Fatalf("want a ca_cert_path error, got %v", err)
	}
}

func TestHalfConfiguredMTLSIsRejected(t *testing.T) {
	for _, tt := range []struct {
		name    string
		cert    string
		key     string
		missing string
	}{
		{"cert only", "/certs/tls.crt", "", "client_key_path"},
		{"key only", "", "/certs/tls.key", "client_cert_path"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.Defaults().OpenSearch
			cfg.URL = []string{"https://localhost:9200"}
			cfg.ClientCertPath, cfg.ClientKeyPath = tt.cert, tt.key
			_, err := New(cfg, nil)
			if err == nil || !strings.Contains(err.Error(), tt.missing) {
				t.Fatalf("want %s error, got %v", tt.missing, err)
			}
		})
	}
}

// End to end: the client presents the certificate and the server requires one.
// Without this, tlsConfig could drop Certificates entirely and every unit check
// above would still pass.
func TestMTLSClientCertificateIsPresented(t *testing.T) {
	var peers atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peers.Store(int64(len(r.TLS.PeerCertificates)))
		io.WriteString(w, "ok")
	}))
	srv.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	defer srv.Close()

	caPath, certPath, keyPath := writeCertAndKey(t, srv.TLS.Certificates[0])

	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{srv.URL}
	cfg.SSLVerify = true
	cfg.CACertPath = caPath
	cfg.ClientCertPath = certPath
	cfg.ClientKeyPath = keyPath
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"}); err != nil {
		t.Fatalf("Do over mTLS: %v", err)
	}
	if peers.Load() != 1 {
		t.Errorf("server saw %d peer certificates; want 1", peers.Load())
	}
}

// A 3xx must surface as an upstream failure, not be followed. Following would
// replay the request against a host the operator did not configure.
func TestRedirectIsNotFollowed(t *testing.T) {
	var landed atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		landed.Add(1)
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	c := newTestClient(t, redirector.URL, nil)
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("a 307 must be an error, not a successful response")
	}
	if got := Classify(err); got != ErrUpstream {
		t.Errorf("Classify = %q; want upstream", got)
	}
	if landed.Load() != 0 {
		t.Error("the redirect was followed: the client reached the other host")
	}
}

// A caller's own deadline must be visible as a timeout, and its cancellation must
// not be misreported as one.
func TestContextDeadlineIsClassifiedAsTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "0123456789")
		w.(http.Flusher).Flush()
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := c.Do(ctx, Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("want a deadline error")
	}
	if got := Classify(err); got != ErrTimeout {
		t.Errorf("Classify = %q; want timeout", got)
	}
}

func TestContextCancellationIsNotATimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := c.Do(ctx, Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("want a cancellation error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v; want context.Canceled to survive", err)
	}
	if got := Classify(err); got == ErrTimeout {
		t.Error("a cancellation classified as timeout: the closed set has no cancelled, but timeout is wrong")
	}
}

func TestClientTimeoutIsClassifiedAsTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "0123456789")
		w.(http.Flusher).Flush()
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *config.OpenSearch) { c.Timeout = config.Duration(100 * time.Millisecond) })
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("want a timeout")
	}
	// A timeout that fires while the body is being read used to be suspected of
	// surfacing as a *http.timeoutError that does not unwrap; it does unwrap.
	if got := Classify(err); got != ErrTimeout {
		t.Errorf("Classify = %q; want timeout", got)
	}
}

func TestInvalidMethodIsAValidationError(t *testing.T) {
	c := newTestClient(t, "http://127.0.0.1:1", nil)
	_, err := c.Do(context.Background(), Request{Method: "GE T", Path: "/"})
	if err == nil {
		t.Fatal("want an error for a method containing a space")
	}
	if got := Classify(err); got != ErrValidation {
		t.Errorf("Classify = %q; want validation", got)
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	c := newTestClient(t, "http://127.0.0.1:1", nil)
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// A failed request is not retried on another node: one attempt, one error.
//
// This is spec §6's "no failover in the core", and it is pinned rather than left
// implicit because the opposite behaviour is the tempting thing to add: a loop over
// the node list looks like an improvement. It changes what an error means (the
// caller learns "something failed" instead of "this node failed") and it multiplies
// upstream_requests_total, which Task 12 counts per wire request. Retry belongs in
// its own task with its own metric label.
//
// The server counts connections, so a retry against the same node is visible: the
// second node would refuse too, but a loop would show up as more than one attempt.
func TestDoDoesNotRetryAgainstAnotherNode(t *testing.T) {
	var attempts atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	// Close immediately: every request to this node fails at the dial.
	deadURL := dead.URL
	dead.Close()

	// Two nodes, the dead one first: a failover implementation would reach the
	// live one on the same call.
	c := newTestClient(t, deadURL, func(cfg *config.OpenSearch) {
		cfg.URL = []string{deadURL, srv.URL}
	})

	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/"})
	if err == nil {
		t.Fatal("want an error: the first node is unreachable")
	}
	// Attempts counts the live server; the dead one never accepted a connection.
	if got := attempts.Load(); got != 0 {
		t.Errorf("live node saw %d requests on a single Do; a retry would have reached it", got)
	}
}

func TestNilMetricsIsAccepted(t *testing.T) {
	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{"http://127.0.0.1:1"}
	cfg.SSLVerify = false
	c, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New with nil metrics: %v", err)
	}
	c.Close()
}

func TestTransportKeepsDefaultDialAndProxySettings(t *testing.T) {
	// A zero-value &http.Transport{} silently drops Proxy and the dial and
	// handshake timeouts, which makes HTTP_PROXY ineffective and lets a half-open
	// connection occupy the whole request timeout.
	//
	// Assert on c.base rather than c.http.Transport: Task 12 installs a metrics
	// RoundTripper in front of this one, and the invariant is about the real
	// transport, not about what the client happens to point at. That is also why
	// the field exists.
	c := newTestClient(t, "http://127.0.0.1:1", nil)
	tr := c.base
	if tr.Proxy == nil {
		t.Error("Proxy is nil: HTTP(S)_PROXY would be ignored")
	}
	if tr.DialContext == nil {
		t.Error("DialContext is nil: dial timeouts would be lost")
	}
	if tr.TLSHandshakeTimeout == 0 {
		t.Error("TLSHandshakeTimeout is 0")
	}
	if !tr.ForceAttemptHTTP2 {
		t.Error("ForceAttemptHTTP2 is off")
	}
	if tr.MaxIdleConnsPerHost != 16 {
		t.Errorf("MaxIdleConnsPerHost = %d; want 16", tr.MaxIdleConnsPerHost)
	}
}

func TestTLSConfigDefaults(t *testing.T) {
	cfg := config.Defaults().OpenSearch
	out, err := tlsConfig(cfg)
	if err != nil {
		t.Fatalf("tlsConfig: %v", err)
	}
	if out.InsecureSkipVerify {
		t.Error("ssl_verify defaults to true, so verification must not be skipped")
	}
	if out.MinVersion != tls.VersionTLS12 {
		t.Errorf("MinVersion = %#x; want TLS 1.2", out.MinVersion)
	}
	if out.RootCAs != nil || len(out.Certificates) != 0 {
		t.Error("no ca_cert_path and no client pair configured, so neither pool nor certs belong here")
	}
}

func TestTLSConfigSkipsVerificationOnlyWhenAsked(t *testing.T) {
	cfg := config.Defaults().OpenSearch
	cfg.SSLVerify = false
	out, err := tlsConfig(cfg)
	if err != nil {
		t.Fatalf("tlsConfig: %v", err)
	}
	if !out.InsecureSkipVerify {
		t.Error("ssl_verify = false must set InsecureSkipVerify")
	}
}

// Redaction must fail closed. The three shapes below all reach an error message
// with the credentials intact under a scan that starts at "://" and stops at the
// first "/", and base64 secrets contain "/" so the middle one is an operator typo
// away rather than a contrived input. All three were measured.
func TestRedactUserinfo(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"normal", "https://admin:s3cret@node1:9200", "https://xxxxx@node1:9200"},
		{"with path and query", "https://admin:s3cret@node1:9200/os?x=1", "https://xxxxx@node1:9200/os?x=1"},
		{"no credentials", "https://node1:9200/os", "https://node1:9200/os"},
		{"not a url", "not a url", "not a url"},
		{"host and port only", "node1:9200", "node1:9200"},
		{"username without password", "https://admin@node1:9200", "https://xxxxx@node1:9200"},

		// The three leak shapes.
		{"one slash: creds land in the path", "https:/admin:pw@node1", "https:/xxxxx@node1"},
		{"no slashes: creds land in opaque", "admin:pw@node1:9200", "admin:xxxxx@node1:9200"},
		{"slash inside the password", "https://admin:pa/ss@node1:9200", "https://xxxxx@node1:9200"},

		// A query cannot hide the "@": redaction stops there anyway.
		{"at sign in the query", "https://node1:9200/?a=b@c", "https://node1:9200/?a=b@c"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redactUserinfo(tt.in); got != tt.want {
				t.Errorf("redactUserinfo(%q) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}

// Every leak shape must be closed end to end, not only in the helper: these are the
// strings that actually reach a log through New's error.
func TestURLParseErrorRedactsEveryCredentialShape(t *testing.T) {
	// Each case must fail construction, and the message must not contain the
	// password.
	tests := []struct{ name, url, password string }{
		{"bad escape", "https://admin:s3cret@node1:9200/%zz", "s3cret"},
		{"bad port", "https://admin:s3cret@node1:badport", "s3cret"},
		{"slash inside the password", "https://admin:s3cr/et@node1:9200", "s3cr/et"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.Defaults().OpenSearch
			cfg.URL = []string{tt.url}
			_, err := New(cfg, nil)
			if err == nil {
				t.Fatalf("New accepted %q", tt.url)
			}
			if strings.Contains(err.Error(), tt.password) {
				t.Errorf("error %q leaks the password", err.Error())
			}
		})
	}
}

// A one-slash URL parses, so it fails the host check rather than the parse check;
// the credentials land in Path there. Same requirement: no password in the message.
func TestUnsupportedSchemeErrorDoesNotLeakThePassword(t *testing.T) {
	for _, raw := range []string{
		"https:/admin:s3cret@node1",
		"ftp://admin:s3cret@node1:9200",
	} {
		cfg := config.Defaults().OpenSearch
		cfg.URL = []string{raw}
		_, err := New(cfg, nil)
		if err == nil {
			t.Fatalf("New accepted %q", raw)
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("error %q leaks the password", err.Error())
		}
	}
}

// writeCertPEM writes the certificate as a PEM bundle usable as a CA file.
func writeCertPEM(t *testing.T, cert *x509.Certificate) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ca.crt")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
	if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeCertAndKey writes one certificate as CA, client cert and client key. The
// httptest certificate is self-signed, so it can play both roles.
func writeCertAndKey(t *testing.T, cert tls.Certificate) (caPath, certPath, keyPath string) {
	t.Helper()
	dir := t.TempDir()

	caPath = filepath.Join(dir, "ca.crt")
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})
	if err := os.WriteFile(caPath, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatalf("marshal private key: %v", err)
	}
	certPath = filepath.Join(dir, "tls.crt")
	keyPath = filepath.Join(dir, "tls.key")
	if err := os.WriteFile(certPath, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return caPath, certPath, keyPath
}
