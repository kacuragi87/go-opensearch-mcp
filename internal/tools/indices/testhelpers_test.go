package indices

import "github.com/kacuragi87/go-opensearch-mcp/internal/config"

// opensearchConfigFor builds a client config pointing at url with verification
// off (httptest certificates are self-signed).
func opensearchConfigFor(url string) config.OpenSearch {
	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{url}
	cfg.SSLVerify = false
	return cfg
}
