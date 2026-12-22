package indices

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
)

// opensearchConfigFor builds a client config pointing at url with verification
// off (httptest certificates are self-signed).
func opensearchConfigFor(url string) client.Config {
	return client.Config{
		URL:       []string{url},
		SSLVerify: false,
		Timeout:   5 * time.Second,
	}
}

// startClusterVersioned is startCluster with an explicit version-probe answer.
// The shared fakeCluster hardcodes 2.19.0 (every real cluster passes the 1.0.0
// gate), so only the version-gate tests need a different probe version; keeping
// it here leaves the 30 existing startCluster call sites untouched.
func startClusterVersioned(t *testing.T, version string) *fakeCluster {
	t.Helper()
	fc := &fakeCluster{}
	fc.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/" {
			_, _ = w.Write([]byte(`{"version":{"number":"` + version + `","distribution":"opensearch"}}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(fc.server.Close)
	return fc
}
