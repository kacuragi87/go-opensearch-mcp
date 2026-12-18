package buildinfo

// Version is set at build time:
//
//	go build -ldflags "-X github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo.Version=1.2.3"
//
// It must stay a var: -X cannot patch a const.
var Version = "dev"
