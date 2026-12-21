package opensearch_client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"

	opensearch "github.com/opensearch-project/opensearch-go/v4"
)

// coreReq is a raw request for the core-group endpoints the SDK generates no
// typed method for: POST /_plugins/_ppl (PPL) and the arbitrary
// method/path of the generic API tool. It builds the request itself (the
// insightsReq/searchReq pattern).
type coreReq struct {
	path    string
	query   url.Values
	body    []byte
	headers map[string]string
}

func (r coreReq) GetRequest(method string) (*http.Request, error) {
	target := r.path
	if len(r.query) > 0 {
		target += "?" + r.query.Encode()
	}
	var body io.Reader
	if r.body != nil {
		body = bytes.NewReader(r.body)
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	return req, nil
}

// PPLQueryRaw returns the raw body of POST /_plugins/_ppl with body
// {"query": <query>}. The format param is sent only when it differs from
// "jdbc" — jdbc is the PPL default and Python's helper sends no param for it
// (helper.py:1301-1304); csv/raw answer text, which the raw bytes carry.
func (c *Client) PPLQueryRaw(ctx context.Context, query, format string) ([]byte, error) {
	// A string value cannot fail to marshal; the error is dropped, not
	// wrapped — an unreachable branch would read as an invented check.
	body, _ := json.Marshal(map[string]any{"query": query})
	req := coreReq{path: "/_plugins/_ppl", body: body}
	if format != "jdbc" && format != "" {
		req.query = url.Values{"format": []string{format}}
	}
	return c.coreRaw(ctx, http.MethodPost, req)
}

// GenericAPIRaw calls an arbitrary OpenSearch endpoint: the tool supplies the
// method, path, query params, body and headers, and the wrapper sends them
// through the same transport, except the body — it is attached only for the
// methods that carry one (POST/PUT/PATCH), dropped for GET/DELETE/HEAD the
// same way Python's generic tool does (generic_api_tool.py:138).
func (c *Client) GenericAPIRaw(ctx context.Context, method, path string, query url.Values, body []byte, headers map[string]string) ([]byte, error) {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
	default:
		body = nil
	}
	return c.coreRaw(ctx, method, coreReq{path: path, query: query, body: body, headers: headers})
}

// coreRaw is the shared helper for the core-group wrappers: doRaw for error
// normalization, then the response body verbatim.
func (c *Client) coreRaw(ctx context.Context, method string, req coreReq) ([]byte, error) {
	resp, err := doRaw(ctx, func(ctx context.Context) (*opensearch.Response, error) {
		// Typed-nil NoBody forwards as untyped nil (the opensearchapi pattern),
		// so the body is returned verbatim without JSON unmarshaling.
		return opensearch.Do(ctx, c.api.Client, method, req, (*opensearch.NoBody)(nil))
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}
