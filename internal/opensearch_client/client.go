// Package opensearch_client is a thin seam over the official OpenSearch SDK
// (github.com/opensearch-project/opensearch-go/v4). There is no client of our
// own; every cluster call goes through an SDK method (client.Cat.Indices,
// client.Indices.Get, ...), with one documented exception: /_insights/top_queries
// has no generated method, so QueryInsightsRaw builds its request itself
// (insightsReq in cluster_group.go). The package only does two things: turn
// Config into the SDK's config and offer domain wrappers such as ListIndices on
// top.
package opensearch_client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	opensearch "github.com/opensearch-project/opensearch-go/v4"
	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"
)

// Client wraps the SDK client behind the package's own Config and the
// typed-error contract; callers get SDK responses from the domain methods.
type Client struct {
	api *opensearchapi.Client

	// queryTimeout, when non-zero, is sent as cancel_after_time_interval on
	// every _search request (see Config.QueryTimeout).
	queryTimeout time.Duration

	// versionMu guards the version cache. version is nil until a probe succeeds,
	// and versionWait is non-nil only while a probe is in flight; both invariants
	// are documented on ClusterVersion. lastErr caches the last probe failure so
	// concurrent callers do not serialize into a chain of timeouts.
	versionMu   sync.Mutex
	version     *Version
	versionWait chan struct{}
	lastErr     error
}

// Config describes the cluster connection: where to connect, how to
// authenticate, how to verify TLS, and which timeouts bound a single call.
// Timeouts are per request, not per server, because an MCP tool call must fail
// before the client gives up.
type Config struct {
	URL []string `toml:"url"`
	// DiscoverNodesOnStart runs a one-shot discovery on start, populating the
	// connection pool from /_nodes/http. Default false: no background traffic.
	DiscoverNodesOnStart bool `toml:"discover_nodes_on_start"`
	// DiscoverNodesInterval re-resolves the endpoint set on every tick. 0
	// disables the loop. Default 0.
	DiscoverNodesInterval time.Duration `toml:"discover_nodes_interval"`
	Username              string        `toml:"username"`
	Password              string        `toml:"password"`
	NoAuth                bool          `toml:"no_auth"`
	SSLVerify             bool          `toml:"ssl_verify"`
	CACertPath            string        `toml:"ca_cert_path"`
	Timeout               time.Duration `toml:"timeout"`
	// LogResponseBody enables duplicating the response body in the opensearch_request
	// log record, so response_size is measured. Off by default: duplicating every
	// body costs memory and CPU on large responses. When off, response_size is
	// omitted from the log record.
	LogResponseBody bool `toml:"log_response_body"`
	// MaxResponseSize caps the response body in bytes; 0 means no cap
	// (Python's OPENSEARCH_MAX_RESPONSE_SIZE default is also unlimited).
	MaxResponseSize int64 `toml:"max_response_size"`
	// QueryTimeout, when non-zero, is sent as the cancel_after_time_interval
	// query param on every _search request (Python's OPENSEARCH_QUERY_TIMEOUT,
	// helper.py:138-142). It bounds how long a single search may run server-side;
	// 0 (default) sends no param, matching Python's unset behaviour.
	QueryTimeout time.Duration `toml:"query_timeout"`
	// ClientCertPath and ClientKeyPath name the PEM client certificate and its
	// private key for mTLS to the cluster (Python's OPENSEARCH_CLIENT_CERT_PATH /
	// OPENSEARCH_CLIENT_KEY_PATH, client.py:429-430). Both must be set together;
	// the pair is loaded into the transport's TLSClientConfig.Certificates. Empty
	// (default) means no client certificate is presented.
	ClientCertPath string `toml:"client_cert_path"`
	ClientKeyPath  string `toml:"client_key_path"`
}

// New builds the SDK client from ctx, cfg and log. ctx bounds the SDK's
// background operations (node discovery, health checks) and is cancelled when
// the client is closed. log emits an opensearch_request record for every HTTP
// round-trip the SDK makes (success and failure); a nil log disables that
// logging.
//
// Auth: Username and Password are handed to the SDK as-is, and suppressed
// entirely when NoAuth is set — the SDK has no no_auth mode and would send an
// Authorization header on its own.
//
// TLS: the *http.Transport is built here with ssl_verify and ca_cert_path baked
// into its TLSClientConfig. The SDK's opensearchtransport.New only clones a
// concrete *http.Transport when InsecureSkipVerify or CACert are set on
// opensearch.Config; passing a pre-built transport and leaving those fields
// unset makes the SDK use it as-is, which is what lets a sizeLimitedTransport
// wrap it without the SDK rejecting a non-*http.Transport. See size_limit.go.
func New(ctx context.Context, cfg Config, log *slog.Logger) (*Client, error) {
	if len(cfg.URL) == 0 {
		return nil, fmt.Errorf("opensearch.url: at least one cluster URL is required")
	}

	username, password := cfg.Username, cfg.Password
	// Strip userinfo from URLs when NoAuth is set — the operator's config wins.
	if cfg.NoAuth {
		username, password = "", ""
		for i, u := range cfg.URL {
			parsed, err := url.Parse(u)
			if err != nil {
				return nil, fmt.Errorf("opensearch.url[%d]: %w", i, err)
			}
			if parsed.User != nil {
				log.Warn("no_auth: stripping userinfo from URL", "index", i)
				parsed.User = nil
				cfg.URL[i] = parsed.String()
			}
		}
	}

	// Build the base *http.Transport with TLS config baked in. The SDK's
	// opensearchtransport.New clones a *http.Transport only when
	// InsecureSkipVerify or CACert are set on opensearch.Config; leaving those
	// unset and handing it a pre-built transport is what lets a
	// sizeLimitedTransport wrap it (Option A, see size_limit.go).
	tlsCfg := &tls.Config{
		// ssl_verify = false is the documented escape hatch for a lab
		// cluster with a self-signed certificate.
		InsecureSkipVerify: !cfg.SSLVerify,
	}
	if cfg.CACertPath != "" {
		// Every branch names the key that caused it: a TLS failure at startup is
		// nearly always a mismatch between what the operator wrote in the config
		// and what the cluster expects, and "x509: certificate signed by unknown
		// authority" alone sends people looking in the wrong place.
		pem, err := os.ReadFile(cfg.CACertPath)
		if err != nil {
			return nil, fmt.Errorf("opensearch.ca_cert_path %q cannot be read: %w", cfg.CACertPath, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("opensearch.ca_cert_path %q is not a valid certificate", cfg.CACertPath)
		}
		tlsCfg.RootCAs = pool
	}

	// mTLS client certificate: load the cert+key pair into the transport's
	// TLSClientConfig.Certificates so the client presents it during the handshake
	// (Python's OPENSEARCH_CLIENT_CERT_PATH / OPENSEARCH_CLIENT_KEY_PATH). Both
	// keys must be set together — a cert without a key (or vice versa) is a
	// misconfiguration the operator must fix, not a silent half-setup.
	if (cfg.ClientCertPath == "") != (cfg.ClientKeyPath == "") {
		return nil, fmt.Errorf("opensearch.client_cert_path and opensearch.client_key_path must be set together")
	}
	if cfg.ClientCertPath != "" {
		cert, err := tls.LoadX509KeyPair(cfg.ClientCertPath, cfg.ClientKeyPath)
		if err != nil {
			return nil, fmt.Errorf("opensearch.client_cert_path/client_key_path %q/%q cannot be loaded: %w",
				cfg.ClientCertPath, cfg.ClientKeyPath, err)
		}
		tlsCfg.Certificates = append(tlsCfg.Certificates, cert)
	}

	transport := &http.Transport{
		TLSClientConfig: tlsCfg,
	}

	// Wrap the transport in a size limiter when a cap is set. The limiter
	// counts response-body bytes and fails past max with ErrResponseTooLarge,
	// so an oversized dump is never fully buffered.
	var rt http.RoundTripper = transport
	if cfg.MaxResponseSize > 0 {
		rt = &sizeLimitedTransport{base: transport, max: cfg.MaxResponseSize}
	}

	// DiscoverNodesOnStart is always set explicitly: true when the operator
	// enabled it, false otherwise. Passing nil would let the SDK inherit
	// on-start discovery from OPENSEARCH_GO_ROUTER in the environment, which
	// the previous pinned-off code deliberately suppressed.
	discoverOnStart := cfg.DiscoverNodesOnStart
	api, err := opensearchapi.NewClient(opensearchapi.Config{
		Client: opensearch.Config{
			Addresses: cfg.URL,
			Username:  username,
			Password:  password,
			// A retry is a second request the caller did not ask for; whether to
			// retry a tool call is the MCP client's decision.
			DisableRetry: true,
			// timeout bounds a single request.
			RequestTimeout: cfg.Timeout,
			// One-shot discovery on start, explicitly on or off.
			DiscoverNodesOnStart: &discoverOnStart,
			// Recurring discovery loop; 0 disables it.
			DiscoverNodesInterval: cfg.DiscoverNodesInterval,
			// Background operations (discovery, health checks) are bound to the
			// server lifecycle and cancelled on Close.
			Context: ctx,
			// The SDK calls Logger.LogRoundTrip on every HTTP request (success
			// and failure); the adapter emits an opensearch_request record
			// through the package's own logger. logResponseBody controls whether
			// the response body is duplicated for size measurement.
			Logger: &slogLogger{log: log, responseBody: cfg.LogResponseBody},
			// Pre-built transport with TLS baked in; InsecureSkipVerify and
			// CACert are left unset so the SDK uses it as-is (see New's comment).
			Transport: rt,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("opensearch: %w", err)
	}

	return &Client{
		api:          api,
		queryTimeout: cfg.QueryTimeout,
	}, nil
}

// Close releases the connections of the underlying SDK client.
func (c *Client) Close() error {
	return c.api.Client.Close()
}

// Inspectable is an SDK response type that exposes its underlying response
// through Inspect, which is all the error mapping below needs.
type inspectable interface {
	comparable
	Inspect() opensearchapi.Inspect
}

// do runs an SDK API call and normalizes its failure into the package's
// typed errors: a non-2xx response maps through errorTypeForStatus, a
// deadline (either spelling) stays ErrTimeout, and everything else is
// ErrUpstream. A non-nil response with no error means success and is
// returned as-is. T is the SDK response pointer type (*CatIndicesResp, ...),
// which every generated SDK method returns.
func do[T inspectable](ctx context.Context, run func(ctx context.Context) (T, error)) (T, error) {
	var zero T
	resp, err := run(ctx)
	if err == nil {
		return resp, nil
	}
	// A transport failure can leave resp nil; Inspect on a nil pointer would
	// panic. (T is a type parameter, so the nil check goes through any.)
	if resp != zero {
		if sr := resp.Inspect().Response; sr != nil && sr.StatusCode >= 100 {
			// Status 0 means no response was received: a failure like a
			// deadline then still has to fall through to the deadline check
			// below, not be mapped as upstream by errorTypeForStatus(0).
			if t := errorTypeForStatus(sr.StatusCode); t != "" {
				return zero, NewError(t, sr.StatusCode,
					fmt.Sprintf("HTTP %d: %v", sr.StatusCode, err), err)
			}
		}
	}

	// The two deadline spellings are not interchangeable (see Classify):
	// RequestTimeout surfaces as context.DeadlineExceeded, while a hit
	// connection read deadline surfaces only as os.ErrDeadlineExceeded.
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return zero, NewError(ErrTimeout, 0, "", err)
	}

	// A response over max_response_size surfaces as ErrResponseTooLarge from the
	// wrapping RoundTripper (size_limit.go). Map it to ErrTooLarge here so
	// Classify's typed-error check returns the right type rather than the
	// ErrUpstream fallback below.
	if errors.Is(err, ErrResponseTooLarge) {
		return zero, NewError(ErrTooLarge, 0, "", err)
	}

	return zero, NewError(ErrUpstream, 0, "", err)
}

// doRaw normalizes a failure for calls that return *opensearch.Response
// directly — the endpoints do[T] cannot serve: /_nodes/hot_threads (the SDK
// method returns the raw response, text not JSON) and /_insights/top_queries
// (the SDK generates no typed method). The contract is do[T]'s: a non-2xx
// status maps through errorTypeForStatus, a deadline stays ErrTimeout,
// everything else is ErrUpstream.
func doRaw(ctx context.Context, run func(ctx context.Context) (*opensearch.Response, error)) (*opensearch.Response, error) {
	resp, err := run(ctx)
	if err == nil && resp != nil && resp.IsError() {
		// The raw insights path passes a nil data pointer, so the SDK's Do
		// returns the response without mapping the error; ParseError turns
		// the error body into the SDK's typed error. (The SDK's own
		// HotThreads already applies ParseError, so this branch only fires
		// for the insights path.)
		err = opensearch.ParseError(resp)
	}
	if err != nil {
		if resp != nil && resp.StatusCode >= 100 {
			if t := errorTypeForStatus(resp.StatusCode); t != "" {
				return resp, NewError(t, resp.StatusCode,
					fmt.Sprintf("HTTP %d: %v", resp.StatusCode, err), err)
			}
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
			return nil, NewError(ErrTimeout, 0, "", err)
		}
		// Same as do[T]: a response over max_response_size maps to ErrTooLarge
		// rather than the ErrUpstream fallback.
		if errors.Is(err, ErrResponseTooLarge) {
			return nil, NewError(ErrTooLarge, 0, "", err)
		}
		return nil, NewError(ErrUpstream, 0, "", err)
	}
	return resp, nil
}

// splitOrNil splits a comma-separated request parameter into the SDK's slice
// field, mapping the empty string to nil so the SDK omits the parameter
// instead of sending an empty element. Every group's wrappers share it.
func splitOrNil(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// ListIndicesRaw returns the raw JSON body of GET /_cat/indices?format=json.
// The detail-without-index path prints the cluster's reply verbatim (health,
// status, docs.count and every other field), so the wrapper must hand back the
// exact bytes, not the SDK's typed decode — a re-encode would drop fields the
// typed structs do not know about.
//
// The SDK decodes into CatIndicesResp; the raw bytes survive on the response,
// and HijackBody transfers ownership so the caller may retain them.
func (c *Client) ListIndicesRaw(ctx context.Context, index string) ([]byte, error) {
	req := &opensearchapi.CatIndicesReq{}
	if index != "" {
		req.Indices = []string{index}
	}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.CatIndicesResp, error) {
		return c.api.Cat.Indices(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// ListIndices returns the names of the indices. An empty index means all
// indices; otherwise the given name or pattern.
//
// The request goes through the SDK's Cat.Indices (GET
// /_cat/indices?format=json; the SDK sets format=json itself). The SDK
// decodes into its typed structs; all the caller needs is the index field,
// which is what is returned.
func (c *Client) ListIndices(ctx context.Context, index string) ([]string, error) {
	req := &opensearchapi.CatIndicesReq{}
	if index != "" {
		req.Indices = []string{index}
	}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.CatIndicesResp, error) {
		return c.api.Cat.Indices(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(resp.Indices))
	for i := range resp.Indices {
		names = append(names, resp.Indices[i].Index)
	}
	return names, nil
}
