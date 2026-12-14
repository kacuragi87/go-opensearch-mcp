package indices

import (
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
