package client

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// catBody is a valid /_cat/indices?format=json body: the SDK decodes into its
// typed structs, so only fields the structs know about are exercised.
const catBody = `[{"health":"green","status":"open","index":"alpha","uuid":"u1"},
{"health":"yellow","status":"open","index":"beta","uuid":"u2"}]`

// newTestClient builds a client pointed at url with no auth and TLS
// verification off; every test overrides only what is its subject.
func newTestClient(t *testing.T, rawURL string, tweak func(*Config)) *Client {
	t.Helper()
	cfg := Config{
		URL:       []string{rawURL},
		SSLVerify: false,
		Timeout:   5 * time.Second,
	}
	if tweak != nil {
		tweak(&cfg)
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestNewRejectsEmptyURLs(t *testing.T) {
	if _, err := New(Config{}); err == nil || !strings.Contains(err.Error(), "opensearch.url") {
		t.Fatalf("New with no URLs: err = %v; want an error naming opensearch.url", err)
	}
}

func TestListIndicesAll(t *testing.T) {
	var gotPath, gotFormat string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotFormat = r.URL.Query().Get("format")
		io.WriteString(w, catBody)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	names, err := c.ListIndices(context.Background(), "")
	if err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	if gotPath != "/_cat/indices" {
		t.Errorf("path = %q; want /_cat/indices", gotPath)
	}
	// format=json is set by the SDK itself, not by us.
	if gotFormat != "json" {
		t.Errorf("format = %q; want json", gotFormat)
	}
	if want := []string{"alpha", "beta"}; len(names) != len(want) || names[0] != want[0] || names[1] != want[1] {
		t.Errorf("names = %v; want %v", names, want)
	}
}

func TestListIndicesWithPattern(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		io.WriteString(w, `[{"health":"green","index":"logs-2026.11.17","uuid":"u3"}]`)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	names, err := c.ListIndices(context.Background(), "logs-*")
	if err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	if gotPath != "/_cat/indices/logs-*" {
		t.Errorf("path = %q; want /_cat/indices/logs-*", gotPath)
	}
	if len(names) != 1 || names[0] != "logs-2026.11.17" {
		t.Errorf("names = %v; want [logs-2026.11.17]", names)
	}
}

func TestAuthHeader(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		io.WriteString(w, "[]")
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *Config) {
		c.Username, c.Password = "admin", "secret"
	})
	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("admin:secret"))
	if got != want {
		t.Errorf("Authorization = %q; want %q", got, want)
	}
}

func TestNoAuthSuppressesCredentials(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		io.WriteString(w, "[]")
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *Config) {
		c.Username, c.Password, c.NoAuth = "admin", "secret", true
	})
	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	if got != "" {
		t.Errorf("Authorization = %q; want no header with no_auth", got)
	}
}

func TestListIndicesErrorCarriesTheClusterMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"error":"forbidden"}`)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	_, err := c.ListIndices(context.Background(), "")
	if err == nil {
		t.Fatal("a 403 must be an error")
	}
	var typed *Error
	if !errors.As(err, &typed) {
		t.Fatalf("err is %T; want *Error", err)
	}
	if typed.Status != http.StatusForbidden {
		t.Errorf("Status = %d; want 403", typed.Status)
	}
	if got := Classify(err); got != ErrAuth {
		t.Errorf("Classify = %q; want auth", got)
	}
	if !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("error %q must carry the cluster's explanation", err.Error())
	}
}

func TestTLSVerificationCanBeDisabled(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "[]")
	}))
	defer srv.Close()

	t.Run("ssl_verify true fails against a self-signed cert", func(t *testing.T) {
		c := newTestClient(t, srv.URL, func(c *Config) { c.SSLVerify = true })
		if _, err := c.ListIndices(context.Background(), ""); err == nil {
			t.Fatal("want a certificate error")
		}
	})

	t.Run("ssl_verify false succeeds", func(t *testing.T) {
		c := newTestClient(t, srv.URL, nil)
		if _, err := c.ListIndices(context.Background(), ""); err != nil {
			t.Fatalf("ListIndices: %v", err)
		}
	})
}

func TestCACertIsLoaded(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "[]")
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *Config) {
		c.SSLVerify = true
		c.CACertPath = writeCertPEM(t, srv.Certificate())
	})
	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices with a trusted CA: %v", err)
	}
}

func TestCACertPathWithJunkIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(path, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The SDK rejects a CA bundle it cannot parse when it builds the transport.
	if _, err := New(Config{URL: []string{"http://127.0.0.1:1"}, CACertPath: path}); err == nil {
		t.Fatal("New accepted a CA file that is not a certificate")
	}
}

func TestMissingCACertFileIsRejected(t *testing.T) {
	_, err := New(Config{URL: []string{"http://127.0.0.1:1"}, CACertPath: filepath.Join(t.TempDir(), "absent.crt")})
	if err == nil || !strings.Contains(err.Error(), "ca_cert_path") {
		t.Fatalf("want a ca_cert_path error, got %v", err)
	}
}

// A caller's deadline must surface as a timeout the metrics layer counts:
// Classify derives ErrTimeout from context.DeadlineExceeded.
func TestContextDeadlineIsATimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.ListIndices(ctx, ""); err == nil {
		t.Fatal("want a deadline error")
	} else if got := Classify(err); got != ErrTimeout {
		t.Errorf("Classify = %q; want timeout", got)
	}
}

// Discovery is pinned off in New even when discover_nodes is true: the SDK
// only routes through discovered nodes when a Router is installed, so a
// discovery cycle would be background traffic with no effect on routing.
// This test pins that a discover_nodes = true config does not generate
// background requests.
func TestDiscoverNodesTrueKeepsBackgroundTrafficOff(t *testing.T) {
	var hits int64
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		io.WriteString(w, "[]")
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *Config) { c.DiscoverNodes = true })
	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	// A discovery cycle started at New would have hit the server by now.
	time.Sleep(500 * time.Millisecond)
	mu.Lock()
	h := hits
	mu.Unlock()
	if h != 1 {
		t.Errorf("server saw %d requests; want exactly 1 (the ListIndices call)", h)
	}
}

// opensearch.timeout bounds a single request: RequestTimeout is the SDK's
// per-attempt deadline, so a stalled server must end as a timeout too.
func TestClientTimeoutIsATimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *Config) { c.Timeout = 100 * time.Millisecond })
	if _, err := c.ListIndices(context.Background(), ""); err == nil {
		t.Fatal("want a timeout")
	} else if got := Classify(err); got != ErrTimeout {
		t.Errorf("Classify = %q; want timeout", got)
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
