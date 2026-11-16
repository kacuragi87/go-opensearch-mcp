package opensearch

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
)

// Metrics is the recorder contract New takes, satisfied structurally by
// metrics.Recorder.
//
// It lives here rather than in internal/metrics because internal/metrics imports
// nothing from this project: that is what lets the fanout counter in this package
// and the hook adapter in mcpserver exist at all (see `make deps`). Declaring the
// contract locally keeps the dependency arrow pointing one way without making the
// two packages know each other.
type Metrics interface {
	UpstreamRequest(method string, statusClass string, d time.Duration, bytes int64)
}

// Client talks to one OpenSearch cluster over net/http.
//
// Requests are spread round-robin over the configured node URLs. A Client is safe
// for concurrent use; Close releases idle connections.
type Client struct {
	// nodes is the round-robin set. It is swapped wholesale by DiscoverNodes, so it
	// is a pointer replaced atomically rather than a plain slice: Do reads it on
	// every request from every handler goroutine, and a plain field would be a data
	// race the moment discovery ran. A pointer to a slice rather than a slice of
	// pointers keeps the swap to one word, so a request either sees the old list or
	// the new one and never a half-built one.
	nodes atomic.Pointer[[]*url.URL]
	// next is atomic because a Client is shared by every request handler; a plain
	// uint64 would be a data race under -race and a torn counter in practice.
	next atomic.Uint64
	http *http.Client
	// base is held separately from http.Transport because Task 12 puts a metrics
	// RoundTripper in front of it, and Close has to reach the real transport to
	// release connections rather than the wrapper.
	base *http.Transport
	cfg  config.OpenSearch
	// metrics is stored although nothing in this task records through it: Task 12
	// installs the RoundTripper that does, and keeping it in the struct is what lets
	// that happen without changing New's signature a second time.
	metrics Metrics
	// versionMu guards the version cache. version is nil until a probe succeeds,
	// and versionWait is non-nil only while a probe is in flight; both invariants
	// are what let concurrent callers share one `GET /` (see ClusterVersion).
	versionMu   sync.Mutex
	version     *Version
	versionWait chan struct{}
}

// New builds a Client from cfg. m may be nil, meaning "do not measure".
//
// New validates the URLs even though config.Validate already does: it is exported
// and is called directly by tests and by any future caller that builds a config
// programmatically, and an error naming the offending setting is worth more there
// than a panic or a confusing dial failure later.
func New(cfg config.OpenSearch, m Metrics) (*Client, error) {
	prepared, err := prepareURLs(cfg)
	if err != nil {
		return nil, err
	}

	tlsCfg, err := tlsConfig(prepared.cfg)
	if err != nil {
		return nil, err
	}

	// Clone rather than a zero-value &http.Transport{}: the zero value drops Proxy
	// and every dial and handshake timeout from DefaultTransport, so HTTP_PROXY is
	// silently ignored and a half-open connection occupies the whole request
	// timeout instead of failing at the handshake.
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.TLSClientConfig = tlsCfg
	base.ForceAttemptHTTP2 = true
	base.MaxIdleConnsPerHost = 16

	client := &Client{
		http: &http.Client{
			Timeout:   time.Duration(prepared.cfg.Timeout),
			Transport: base,
			// Do not follow redirects. opensearch.url is operator configuration, so a
			// proxy may legitimately redirect — but a following client silently
			// replays the request (body included, for 307/308) against a host the
			// operator did not configure. Surfacing the 3xx turns that into a visible
			// upstream error instead of a success from somewhere unexpected.
			//
			// Measured: net/http strips Authorization only when the hostname changes,
			// not when the port does, and a self-redirecting endpoint fails after 10
			// hops with "stopped after 10 redirects" — following is neither a
			// guarantee of safety nor of termination.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		base:    base,
		cfg:     prepared.cfg,
		metrics: m,
	}
	client.storeNodes(prepared.bases)
	return client, nil
}

// Close releases idle connections. It does not abort requests in flight; a caller
// shutting down should cancel their contexts first.
func (c *Client) Close() error {
	c.base.CloseIdleConnections()
	return nil
}

// Do sends req to the next node in round-robin order and returns the response.
//
// The returned body has already been read and capped at
// opensearch.max_response_size, so a caller never owns a stream and never has to
// close anything.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	// The list is loaded once per request: DiscoverNodes may replace it underneath
	// us, and a load per use would let one request pick a base from the old list and
	// the length from the new one. len(nodes) cannot be zero — both New and
	// DiscoverNodes reject an empty list rather than allowing the modulo below to
	// divide by zero.
	nodes := *c.nodes.Load()
	// Add returns 1 on the first call, so subtracting one makes the first request go
	// to the first configured node instead of the second. The distribution is even
	// either way; a first request that silently skips a node is a puzzle for the
	// person reading the logs, not a feature.
	base := nodes[(c.next.Add(1)-1)%uint64(len(nodes))]

	var body io.Reader
	if len(req.Body) > 0 {
		body = bytes.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL(base), body)
	if err != nil {
		return nil, NewError(ErrValidation, 0, fmt.Sprintf("build request %s %s", req.Method, req.Path), err)
	}

	httpReq.Header.Set("User-Agent", "mcp-opensearch/"+buildinfo.Version)
	if req.ContentType != "" {
		httpReq.Header.Set("Content-Type", req.ContentType)
	}
	c.applyAuth(httpReq)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		// Deliberately not a typed error: only the error knows whether the deadline
		// was the client timeout or the caller's, and Classify derives timeout from
		// the cause. The method and path are named because "context deadline
		// exceeded" on its own does not say which call ran out of time.
		return nil, fmt.Errorf("%s %s: %w", req.Method, req.Path, err)
	}
	defer resp.Body.Close()

	// The status is checked before the size limit is applied. A 502 carrying an HTML
	// error page larger than max_response_size is an upstream failure, and reporting
	// it as too_large sends the operator to look at their response-size setting
	// instead of at the proxy. The read is still bounded, at the message limit.
	if t := errorTypeForStatus(resp.StatusCode); t != "" {
		preview, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		return nil, NewError(t, resp.StatusCode, errorMessage(resp.StatusCode, preview), nil)
	}

	bodyBytes, err := LimitBody(resp.Body, c.cfg.MaxResponseSize)
	if err != nil {
		return nil, err
	}

	return &Response{Status: resp.StatusCode, Header: resp.Header, Body: bodyBytes}, nil
}

// applyAuth sets Authorization according to the config rules: no_auth suppresses
// it entirely, and basic auth is sent only when both a username and a password are
// configured. A username without a password is anonymous access, not an error —
// managed clusters sometimes allow anonymous reads.
func (c *Client) applyAuth(req *http.Request) {
	if c.cfg.NoAuth || c.cfg.Username == "" || c.cfg.Password == "" {
		return
	}
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
}

// maxErrorBodyBytes bounds how much of an error body reaches the message.
const maxErrorBodyBytes = 512

// errorMessage renders a non-2xx reply as one line: the status and the start of
// the body.
//
// The body is included because the cluster's own explanation is the useful part —
// an index_not_found_exception names the index, a 400 from a malformed query names
// the field. It is capped and trimmed to a rune boundary, because the message
// reaches logs and the MCP client, and half a UTF-8 sequence renders as a
// replacement character.
func errorMessage(status int, body []byte) string {
	text := strings.TrimSpace(string(truncateUTF8(body, maxErrorBodyBytes)))
	if text == "" {
		return fmt.Sprintf("HTTP %d with an empty body", status)
	}
	return fmt.Sprintf("HTTP %d: %s", status, text)
}

// truncateUTF8 cuts b to at most n bytes without splitting a rune.
//
// The walk-back runs even when b already fits: the caller caps the read at n bytes
// so b can be exactly n long with a three-byte rune straddling the last boundary
// (512 is not a multiple of 3), and that tail has to go. Checking for U+FFFD would
// not catch it — string(bytes) preserves the invalid bytes, and only a decoder
// turns them into the replacement character.
func truncateUTF8(b []byte, n int) []byte {
	if len(b) > n {
		b = b[:n]
	}
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return b
}

// tlsConfig assembles the TLS settings from the config.
//
// Every branch names the key that caused it: a TLS failure at startup is nearly
// always a mismatch between what the operator wrote in one of five fields and what
// the cluster expects, and "x509: certificate signed by unknown authority" alone
// sends people looking in the wrong place.
func tlsConfig(cfg config.OpenSearch) (*tls.Config, error) {
	out := &tls.Config{
		MinVersion: tls.VersionTLS12,
		// ssl_verify = false is the only way to reach this, and it is a documented
		// escape hatch for a lab cluster with a self-signed certificate.
		InsecureSkipVerify: !cfg.SSLVerify,
	}

	if cfg.CACertPath != "" {
		pem, err := os.ReadFile(cfg.CACertPath)
		if err != nil {
			return nil, fmt.Errorf("opensearch.ca_cert_path %q cannot be read: %w", cfg.CACertPath, err)
		}
		pool := x509.NewCertPool()
		// AppendCertsFromPEM reports failure as false with no error, so the message
		// has to cover both possibilities: a file that cannot be read and a file that
		// holds something other than PEM are different mistakes.
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("opensearch.ca_cert_path %q contains no usable PEM certificate", cfg.CACertPath)
		}
		out.RootCAs = pool
	}

	switch {
	case cfg.ClientCertPath != "" && cfg.ClientKeyPath != "":
		pair, err := tls.LoadX509KeyPair(cfg.ClientCertPath, cfg.ClientKeyPath)
		if err != nil {
			return nil, fmt.Errorf("opensearch.client_cert_path %q and opensearch.client_key_path %q: %w",
				cfg.ClientCertPath, cfg.ClientKeyPath, err)
		}
		out.Certificates = []tls.Certificate{pair}
	case cfg.ClientCertPath != "" || cfg.ClientKeyPath != "":
		// Name the missing half rather than the one that is set: the usual mistake is
		// configuring the certificate and forgetting the key.
		missing := "opensearch.client_key_path"
		if cfg.ClientKeyPath != "" {
			missing = "opensearch.client_cert_path"
		}
		return nil, fmt.Errorf("%s must be set together with the other half of the mTLS pair", missing)
	}

	return out, nil
}
