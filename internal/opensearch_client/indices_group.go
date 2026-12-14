package opensearch_client

import (
	"context"
	"strings"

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
	if metric != "" {
		req.Metrics = strings.Split(metric, ",")
	}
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

// SearchRaw runs POST /{index}/_search with the given request body and returns
// the raw response body. The caller owns the query JSON; the wrapper only
// routes it.
func (c *Client) SearchRaw(ctx context.Context, index string, body []byte) ([]byte, error) {
	req := opensearchapi.SearchReq{
		Indices: []string{index},
		Body:    strings.NewReader(string(body)),
	}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.SearchResp, error) {
		return c.api.Search(ctx, &req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}
