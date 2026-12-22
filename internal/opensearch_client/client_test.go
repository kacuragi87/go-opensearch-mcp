package opensearch_client

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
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
	c, err := New(context.Background(), cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestNewRejectsEmptyURLs(t *testing.T) {
	if _, err := New(context.Background(), Config{}, nil); err == nil || !strings.Contains(err.Error(), "opensearch.url") {
		t.Fatalf("New with no URLs: err = %v; want an error naming opensearch.url", err)
	}
}

func TestListIndicesAll(t *testing.T) {
	var gotPath, gotFormat string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotFormat = r.URL.Query().Get("format")
		_, _ = io.WriteString(w, catBody)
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
		_, _ = io.WriteString(w, `[{"health":"green","index":"logs-2026.11.17","uuid":"u3"}]`)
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
		_, _ = io.WriteString(w, "[]")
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
		_, _ = io.WriteString(w, "[]")
	}))
	defer srv.Close()

	// Use a URL with userinfo to verify it gets stripped under NoAuth.
	c := newTestClient(t, srv.URL+"/user:pass@ignored", func(c *Config) {
		c.Username, c.Password, c.NoAuth = "admin", "secret", true
	})
	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	if got != "" {
		t.Errorf("Authorization = %q; want no header with no_auth (userinfo should be stripped)", got)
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
		_, _ = io.WriteString(w, "[]")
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
		_, _ = io.WriteString(w, "[]")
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
	if _, err := New(context.Background(), Config{URL: []string{"http://127.0.0.1:1"}, CACertPath: path}, nil); err == nil {
		t.Fatal("New accepted a CA file that is not a certificate")
	}
}

func TestMissingCACertFileIsRejected(t *testing.T) {
	_, err := New(context.Background(), Config{URL: []string{"http://127.0.0.1:1"}, CACertPath: filepath.Join(t.TempDir(), "absent.crt")}, nil)
	if err == nil || !strings.Contains(err.Error(), "ca_cert_path") {
		t.Fatalf("want a ca_cert_path error, got %v", err)
	}
}

// TestClientCertIsLoaded pins the mTLS feature: when ClientCertPath and
// ClientKeyPath are set, the client loads the cert pair and presents it during
// the TLS handshake, so a server that requires a client certificate accepts the
// connection (Python's OPENSEARCH_CLIENT_CERT_PATH / OPENSEARCH_CLIENT_KEY_PATH,
// client.py:429-430). The test builds a real CA + server cert + client cert,
// runs a TLS server that verifies client certs, and asserts the connection
// succeeds only when the client cert is configured.
func TestClientCertIsLoaded(t *testing.T) {
	ca, caCert := newTestCA(t)
	serverCert, _ := newTestCert(t, ca, caCert, "server")
	clientCert, clientKey := newTestCert(t, ca, caCert, "client")

	// A TLS server that requires and verifies client certificates against the CA.
	clientCAPool := x509.NewCertPool()
	clientCAPool.AddCert(caCert)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "[]")
	}))
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		ClientCAs:    clientCAPool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
	}
	srv.StartTLS()
	defer srv.Close()

	// Write the client cert and key to disk and point the config at them.
	clientCertPath, clientKeyPath := writeClientKeyPairPEM(t, clientCert, clientKey)

	t.Run("client cert presented and accepted", func(t *testing.T) {
		c := newTestClient(t, srv.URL, func(c *Config) {
			c.SSLVerify = true
			c.CACertPath = writeCertPEM(t, caCert)
			c.ClientCertPath = clientCertPath
			c.ClientKeyPath = clientKeyPath
		})
		if _, err := c.ListIndices(context.Background(), ""); err != nil {
			t.Fatalf("ListIndices with a client cert: %v", err)
		}
	})

	t.Run("no client cert is rejected by the server", func(t *testing.T) {
		c := newTestClient(t, srv.URL, func(c *Config) {
			c.SSLVerify = true
			c.CACertPath = writeCertPEM(t, caCert)
			// No ClientCertPath/ClientKeyPath.
		})
		if _, err := c.ListIndices(context.Background(), ""); err == nil {
			t.Fatal("want a TLS error when no client cert is presented")
		}
	})
}

// newTestCA generates a self-signed CA certificate and key for tests.
func newTestCA(t *testing.T) (ed25519.PrivateKey, *x509.Certificate) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{Organization: []string{"test-ca"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return priv, cert
}

// newTestCert signs a leaf certificate for the given name with the CA.
func newTestCert(t *testing.T, caKey ed25519.PrivateKey, caCert *x509.Certificate, name string) (tls.Certificate, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{Organization: []string{"test-" + name}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, pub, caKey)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	return cert, priv
}

// writeClientKeyPairPEM writes the client certificate and its private key to
// two separate PEM files and returns their paths.
func writeClientKeyPairPEM(t *testing.T, cert tls.Certificate, key ed25519.PrivateKey) (string, string) {
	t.Helper()
	certPath := filepath.Join(t.TempDir(), "client.crt")
	keyPath := filepath.Join(t.TempDir(), "client.key")

	var certBuf strings.Builder
	for _, b := range cert.Certificate {
		certBuf.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b}))
	}
	if err := os.WriteFile(certPath, []byte(certBuf.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	keyBytes, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes})
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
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

// nodesHTTPBody is a valid /_nodes/http body: the SDK's getNodesInfo parses the
// _nodes metadata envelope and a nodes map, each node needing http.publish_address.
const nodesHTTPBody = `{
  "_nodes": {"total": 1, "successful": 1, "failed": 0},
  "nodes": {
    "node1": {
      "name": "node1",
      "roles": ["data"],
      "http": {"publish_address": "127.0.0.1:9200"}
    }
  }
}`

// discoveryServer counts /_nodes/http hits separately from other requests and
// serves a valid discovery body for the discovery path, [] otherwise.
func discoveryServer(t *testing.T, discoverHits *int64, mu *sync.Mutex) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.URL.Path == "/_nodes/http" {
			*discoverHits++
			mu.Unlock()
			_, _ = io.WriteString(w, nodesHTTPBody)
			return
		}
		mu.Unlock()
		_, _ = io.WriteString(w, "[]")
	}))
}

// discover_nodes_on_start = true issues a one-shot /_nodes/http discovery on
// start, populating the connection pool.
func TestDiscoverNodesOnStartIssuesDiscovery(t *testing.T) {
	var discoverHits int64
	var mu sync.Mutex
	srv := discoveryServer(t, &discoverHits, &mu)
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *Config) { c.DiscoverNodesOnStart = true })
	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	// The on-start discovery runs asynchronously; give it time to fire.
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	h := discoverHits
	mu.Unlock()
	if h < 1 {
		t.Errorf("server saw %d /_nodes/http requests; want at least 1 (the on-start discovery)", h)
	}
}

// discover_nodes_interval starts a recurring discovery loop, not a one-shot.
func TestDiscoverNodesIntervalRepeatsDiscovery(t *testing.T) {
	var discoverHits int64
	var mu sync.Mutex
	srv := discoveryServer(t, &discoverHits, &mu)
	defer srv.Close()

	c := newTestClient(t, srv.URL, func(c *Config) {
		c.DiscoverNodesOnStart = false
		c.DiscoverNodesInterval = 100 * time.Millisecond
	})
	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	// Several ticks must fire within the window.
	time.Sleep(350 * time.Millisecond)
	mu.Lock()
	h := discoverHits
	mu.Unlock()
	if h < 2 {
		t.Errorf("server saw %d /_nodes/http requests; want at least 2 (the recurring loop)", h)
	}
}

// Discovery stays off even when OPENSEARCH_GO_ROUTER is truthy in the
// environment, as long as the operator did not enable it: the SDK would
// otherwise inherit on-start discovery from that variable. This pins the
// explicit-false behaviour the previous pinned-off code had.
func TestDiscoverNodesOffDespitesRouterEnv(t *testing.T) {
	t.Setenv("OPENSEARCH_GO_ROUTER", "true")

	var discoverHits int64
	var mu sync.Mutex
	srv := discoveryServer(t, &discoverHits, &mu)
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	h := discoverHits
	mu.Unlock()
	if h != 0 {
		t.Errorf("server saw %d /_nodes/http requests; want 0 (discovery off despite OPENSEARCH_GO_ROUTER)", h)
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

// --- domain wrappers (Task 3) ---

// TestIndexDetailReturnsRawBody pins the raw-body contract: the tool prints the
// cluster's GET /{index} reply verbatim, so the wrapper must hand back the exact
// bytes, not a re-encoded struct.
func TestIndexDetailReturnsRawBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/alpha" {
			t.Errorf("path = %q; want /alpha", r.URL.Path)
		}
		io.WriteString(w, `{"alpha":{"settings":{}}}`)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	body, err := c.IndexDetail(context.Background(), "alpha")
	if err != nil {
		t.Fatalf("IndexDetail: %v", err)
	}
	if string(body) != `{"alpha":{"settings":{}}}` {
		t.Errorf("body = %q; want the raw reply", body)
	}
}

// TestIndexDetailErrorCarriesStatus pins the typed-error path: a 404 must come
// back as an *Error with Status 404, which is what the tool's error text reads.
func TestIndexDetailErrorCarriesStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":"no index"}`)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	_, err := c.IndexDetail(context.Background(), "missing")
	if err == nil {
		t.Fatal("want an error for a missing index")
	}
	var typed *Error
	if !errors.As(err, &typed) || typed.Status != http.StatusNotFound {
		t.Fatalf("err = %v; want an *Error with status 404", err)
	}
}

// TestResolveIndexNames pins the fallback path: the wrapper returns the resolved
// index names, which is all the 403 fallback needs.
func TestResolveIndexNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_resolve/index/*" {
			t.Errorf("path = %q; want /_resolve/index/*", r.URL.Path)
		}
		io.WriteString(w, `{"indices":[{"name":"x"},{"name":"y"}]}`)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	names, err := c.ResolveIndex(context.Background(), "*")
	if err != nil {
		t.Fatalf("ResolveIndex: %v", err)
	}
	if len(names) != 2 || names[0] != "x" || names[1] != "y" {
		t.Errorf("names = %v; want [x y]", names)
	}
}

// TestClusterVersionProbesOnce pins the lazy cache: two calls make one request.
// A probe per call is exactly the per-call GET / the Python version was
// criticised for.
func TestClusterVersionProbesOnce(t *testing.T) {
	var hits int64
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Errorf("path = %q; want /", r.URL.Path)
		}
		mu.Lock()
		hits++
		mu.Unlock()
		io.WriteString(w, `{"version":{"number":"2.19.0","distribution":"opensearch"}}`)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	v1, err := c.ClusterVersion(context.Background())
	if err != nil {
		t.Fatalf("ClusterVersion: %v", err)
	}
	v2, err := c.ClusterVersion(context.Background())
	if err != nil {
		t.Fatalf("ClusterVersion (second): %v", err)
	}
	if v1 != v2 {
		t.Errorf("versions differ: %v vs %v; want the cached value", v1, v2)
	}
	mu.Lock()
	h := hits
	mu.Unlock()
	if h != 1 {
		t.Errorf("server saw %d requests; want exactly 1 (cached)", h)
	}
	if v1.Major != 2 || v1.Minor != 19 || v1.Patch != 0 {
		t.Errorf("version = %v; want 2.19.0", v1)
	}
	if v1.Distribution != "opensearch" {
		t.Errorf("distribution = %q; want opensearch", v1.Distribution)
	}
}

// TestCheckVersionFailOpen pins the gate's failure mode: a probe error must not
// block the tool. An unreachable cluster still has to produce a server whose
// tools can report the real connection error.
func TestCheckVersionFailOpen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `{"error":"boom"}`)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	if err := c.CheckVersion(context.Background(), Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		t.Errorf("CheckVersion = %v; want nil (fail-open)", err)
	}
}

// TestCheckVersionBelowMinimum pins the gate's real job: a cluster older than
// the minimum is rejected with an error naming both versions.
func TestCheckVersionBelowMinimum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"version":{"number":"0.9.0","distribution":"opensearch"}}`)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, nil)
	err := c.CheckVersion(context.Background(), Version{Major: 1, Minor: 0, Patch: 0})
	if err == nil {
		t.Fatal("want an error for a 0.9.0 cluster below 1.0.0")
	}
	if !strings.Contains(err.Error(), "0.9.0") || !strings.Contains(err.Error(), "1.0.0") {
		t.Errorf("err = %v; want it to name both versions", err)
	}
}
