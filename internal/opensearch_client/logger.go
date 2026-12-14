package opensearch_client

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
	opensearchtransport "github.com/opensearch-project/opensearch-go/v4/opensearchtransport"
)

// slogLogger adapts a *slog.Logger to the SDK's opensearchtransport.Logger
// interface, so every HTTP round-trip the SDK makes emits an opensearch_request
// log record through the package's own logger. The SDK calls LogRoundTrip on
// every request (success and failure) with the full *http.Request and
// *http.Response, which carry the method, endpoint and status code.
//
// responseBody controls whether the response body is duplicated for size
// measurement: when true the SDK hands the adapter a copy of the body, so the
// adapter can measure response_size without consuming the original; when false
// (the default) no duplication happens and response_size is omitted. The SDK
// transport does not preserve Content-Length, so the header is not a source.
type slogLogger struct {
	log          *slog.Logger
	responseBody bool
}

// LogRoundTrip implements opensearchtransport.Logger. It emits
// logging.RequestDone. A non-2xx status is treated as an error even when the
// transport itself did not fail: the SDK only sets err on transport failures,
// but a 404 is a failure at the application layer, matching the Python
// connection's "not (200 <= status < 300)" check.
func (l *slogLogger) LogRoundTrip(req *http.Request, res *http.Response, err error, _ time.Time, dur time.Duration) error {
	if l.log == nil {
		return nil
	}

	var method, endpoint string
	var statusCode int
	var size int64

	if req != nil {
		method = req.Method
		endpoint = req.URL.Path
	}
	if res != nil {
		statusCode = res.StatusCode
		// Size is measured only when responseBody is on: the SDK then
		// duplicates the body before calling, so reading the copy here does not
		// consume the original. A read error leaves size at 0, which RequestDone
		// omits.
		if l.responseBody && res.Body != nil && res.Body != http.NoBody {
			if n, readErr := io.Copy(io.Discard, res.Body); readErr == nil {
				size = n
			}
		}
	}

	// A non-2xx status is an application-layer failure even when the transport
	// succeeded. Build a synthetic error so RequestDone logs at error level.
	if err == nil && res != nil && (statusCode < 200 || statusCode >= 300) {
		err = fmt.Errorf("HTTP %d", statusCode)
	}

	logging.RequestDone(l.log, method, endpoint, statusCode, dur, size, err)
	return nil
}

// RequestBodyEnabled tells the SDK not to pass a copy of the request body:
// the log record carries the method and endpoint, not the payload.
func (l *slogLogger) RequestBodyEnabled() bool { return false }

// ResponseBodyEnabled tells the SDK whether to duplicate the response body
// before calling LogRoundTrip. When true the adapter measures response_size
// from the copy; when false (the default) no duplication happens and
// response_size is omitted.
func (l *slogLogger) ResponseBodyEnabled() bool { return l.responseBody }

// compile-time check that slogLogger satisfies the SDK logger interface.
var _ opensearchtransport.Logger = (*slogLogger)(nil)
