package opensearch_client

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"time"

	opensearch "github.com/opensearch-project/opensearch-go/v4"
	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"
)

// IndexMappingRaw returns the raw JSON body of GET /{index}/_mapping. The tool
// prints the body verbatim, so the wrapper hands back the exact bytes, not a
// re-encoded struct (the ListIndicesRaw pattern).
func (c *Client) IndexMappingRaw(ctx context.Context, index string) ([]byte, error) {
	req := opensearchapi.MappingGetReq{Indices: []string{index}}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.MappingGetResp, error) {
		return c.api.Indices.Mapping.Get(ctx, &req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// IndexStatsRaw returns the raw JSON body of GET /{index}/_stats. Metric is the
// comma-separated filter ("" means all metrics); it is split into the SDK's
// Metrics slice.
func (c *Client) IndexStatsRaw(ctx context.Context, index, metric string) ([]byte, error) {
	req := opensearchapi.IndicesStatsReq{Indices: []string{index}}
	req.Metrics = splitOrNil(metric)
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.IndicesStatsResp, error) {
		return c.api.Indices.Stats(ctx, &req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// CatShardsRaw returns the raw JSON body of GET /_cat/shards/{index}.
func (c *Client) CatShardsRaw(ctx context.Context, index string) ([]byte, error) {
	req := opensearchapi.CatShardsReq{Indices: []string{index}}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.CatShardsResp, error) {
		return c.api.Cat.Shards(ctx, &req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// CatSegmentsRaw returns the raw JSON body of GET /_cat/segments, scoped to an
// index pattern when one is given.
func (c *Client) CatSegmentsRaw(ctx context.Context, index string) ([]byte, error) {
	req := opensearchapi.CatSegmentsReq{}
	if index != "" {
		req.Indices = []string{index}
	}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.CatSegmentsResp, error) {
		return c.api.Cat.Segments(ctx, &req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// CatAllocationRaw returns the raw JSON body of GET /_cat/allocation.
func (c *Client) CatAllocationRaw(ctx context.Context) ([]byte, error) {
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.CatAllocationsResp, error) {
		return c.api.Cat.Allocation(ctx, &opensearchapi.CatAllocationReq{})
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// CountRaw returns the raw body of GET /_count, or GET /{index}/_count when
// index is non-empty. It backs the generated CountTool. The body rides on the
// GET request: the generator's endpoint selection always picks GET (spec
// §Endpoint selection), so — unlike GenericAPIRaw, which drops GET bodies — the
// wrapper attaches it through coreReq.
func (c *Client) CountRaw(ctx context.Context, index string, body []byte) ([]byte, error) {
	path := "/_count"
	if index != "" {
		path = "/" + url.PathEscape(index) + "/_count"
	}
	return c.coreRaw(ctx, http.MethodGet, coreReq{path: path, body: body})
}

// ExplainRaw returns the raw body of GET /{index}/_explain/{id}. It backs the
// generated ExplainTool; the body rides on the GET request (spec §Endpoint
// selection), attached through coreReq like CountRaw.
func (c *Client) ExplainRaw(ctx context.Context, index, id string, body []byte) ([]byte, error) {
	path := "/" + url.PathEscape(index) + "/_explain/" + url.PathEscape(id)
	return c.coreRaw(ctx, http.MethodGet, coreReq{path: path, body: body})
}

// MsearchRaw returns the raw body of GET /_msearch, or GET /{index}/_msearch
// when index is non-empty. It backs the generated MsearchTool; the NDJSON body
// rides on the GET request (spec §Endpoint selection), attached through coreReq.
func (c *Client) MsearchRaw(ctx context.Context, index string, body []byte) ([]byte, error) {
	path := "/_msearch"
	if index != "" {
		path = "/" + url.PathEscape(index) + "/_msearch"
	}
	return c.coreRaw(ctx, http.MethodGet, coreReq{path: path, body: body})
}

// SearchRaw runs POST /{index}/_search with the given request body and returns
// the raw response body. The caller owns the query JSON; the wrapper only
// routes it.
//
// When Config.QueryTimeout is non-zero, cancel_after_time_interval is appended
// as a query param (Python's OPENSEARCH_QUERY_TIMEOUT, helper.py:138-142). The
// SDK's generated SearchParams has no field for it (it exists only in the
// OpenAPI spec, never generated into Go), so the param is injected through a
// thin request wrapper rather than the typed SearchReq.
//
// This path returns the raw body without the SDK's PartialFailures check: a
// search with shard-level failures (_shards.failed > 0) is returned as-is, the
// failures visible in the _shards field of the body. This matches Python, whose
// search_index returns the response without raising on partial shard failures.
func (c *Client) SearchRaw(ctx context.Context, index string, body []byte) ([]byte, error) {
	req := searchReqWithCancel{
		SearchReq: opensearchapi.SearchReq{
			Indices: []string{index},
			Body:    bytes.NewReader(body),
		},
		cancelAfter: c.queryTimeout,
	}
	resp, err := doRaw(ctx, func(ctx context.Context) (*opensearch.Response, error) {
		return opensearch.Do(ctx, c.api.Client, http.MethodPost, req, &opensearchapi.SearchResp{})
	})
	if err != nil {
		return nil, err
	}
	// Do populated rawBody (dataPointer non-nil) and rewound Body; HijackBody
	// transfers the buffered bytes to the caller without a second read.
	return resp.HijackBody(), nil
}

// searchReqWithCancel wraps an opensearchapi.SearchReq and appends
// cancel_after_time_interval to the built request's query when cancelAfter is
// non-zero. The SDK's SearchReq.GetRequest builds params from its Params
// struct, which has no field for this param, so the wrapper post-processes the
// request instead.
type searchReqWithCancel struct {
	opensearchapi.SearchReq
	cancelAfter time.Duration
}

func (r searchReqWithCancel) GetRequest(method string) (*http.Request, error) {
	req, err := r.SearchReq.GetRequest(method)
	if err != nil {
		return nil, err
	}
	if r.cancelAfter > 0 {
		q := req.URL.Query()
		q.Set("cancel_after_time_interval", r.cancelAfter.String())
		req.URL.RawQuery = q.Encode()
	}
	return req, nil
}
