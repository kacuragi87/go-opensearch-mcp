package opensearch_client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	opensearch "github.com/opensearch-project/opensearch-go/v4"
	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"
)

// ClusterStateRaw returns the raw JSON body of GET /_cluster/state/{metric}
// or /_cluster/state/{metric}/{index}. The tool prints the body verbatim, so
// the wrapper hands back the exact bytes (the ListIndicesRaw pattern).
func (c *Client) ClusterStateRaw(ctx context.Context, metric, index string) ([]byte, error) {
	req := opensearchapi.ClusterStateReq{
		Metrics: splitOrNil(metric),
		Indices: splitOrNil(index),
	}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.ClusterStateResp, error) {
		return c.api.Cluster.State(ctx, &req)
	})
	if err != nil {
		// The SDK path builder rejects index-without-metric before any HTTP
		// request; that is a caller-argument failure, not an upstream one, so
		// it is re-labelled ErrValidation — error_type is a closed contract set.
		// The SDK's message surfaces through the wrapped cause, not Message.
		var typed *Error
		if errors.As(err, &typed) && typed.Status == 0 &&
			strings.Contains(fmt.Sprint(typed.Err), "ClusterStatePath.Index requires ClusterStatePath.Metric") {
			return nil, NewError(ErrValidation, 0, "index requires metric", err)
		}
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// ClusterHealthRaw returns the raw body of GET /_cluster/health, or
// GET /_cluster/health/{index} when index is non-empty. It backs the generated
// ClusterHealthTool: the generator's endpoint selection always picks GET and
// there is no request body (spec §Endpoint selection). The path is built raw
// (coreReq/coreRaw) rather than through the SDK's typed Cluster.Health method
// so the endpoint pin and index escaping live in one place, as with the other
// generated wrappers.
func (c *Client) ClusterHealthRaw(ctx context.Context, index string) ([]byte, error) {
	path := "/_cluster/health"
	if index != "" {
		path += "/" + url.PathEscape(index)
	}
	return c.coreRaw(ctx, http.MethodGet, coreReq{path: path})
}

// CatNodesRaw returns the raw JSON body of GET /_cat/nodes?format=json,
// scoped to the given metrics (comma-separated) when one is given.
func (c *Client) CatNodesRaw(ctx context.Context, metrics string) ([]byte, error) {
	req := opensearchapi.CatNodesReq{
		Params: opensearchapi.CatNodesParams{H: splitOrNil(metrics)},
	}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.CatNodesResp, error) {
		return c.api.Cat.Nodes(ctx, &req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// NodesInfoRaw returns the raw JSON body of GET /_nodes/{node_id}/{metric},
// scoped when both are given.
func (c *Client) NodesInfoRaw(ctx context.Context, nodeID, metric string) ([]byte, error) {
	req := opensearchapi.NodesInfoReq{
		NodeID:  splitOrNil(nodeID),
		Metrics: splitOrNil(metric),
	}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.NodesInfoResp, error) {
		return c.api.Nodes.Info(ctx, &req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// CatTasksRaw returns the raw JSON body of GET /_cat/tasks?format=json,
// sorted by running time descending (Python's s=running_time:desc). The
// limit is applied in the tool, not here.
func (c *Client) CatTasksRaw(ctx context.Context) ([]byte, error) {
	req := opensearchapi.CatTasksReq{
		Params: opensearchapi.CatTasksParams{Sort: []string{"running_time:desc"}},
	}
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.CatTasksResp, error) {
		return c.api.Cat.Tasks(ctx, &req)
	})
	if err != nil {
		return nil, err
	}
	return resp.Inspect().Response.HijackBody(), nil
}

// ClusterName returns the connected cluster's name from GET / —
// ListClustersTool's source. Unlike Python's registry listing (which lists a
// YAML multi-cluster registry with no backend call), this can fail on an
// unreachable cluster; the error names the connection problem (accepted
// deviation, spec §ListClustersTool).
func (c *Client) ClusterName(ctx context.Context) (string, error) {
	resp, err := do(ctx, func(ctx context.Context) (*opensearchapi.InfoResp, error) {
		return c.api.Info(ctx, nil)
	})
	if err != nil {
		return "", err
	}
	return resp.ClusterName, nil
}

// HotThreadsRaw returns the raw body of GET /_nodes/hot_threads. The endpoint
// answers text, not JSON — the bytes go to the tool verbatim.
func (c *Client) HotThreadsRaw(ctx context.Context) ([]byte, error) {
	resp, err := doRaw(ctx, func(ctx context.Context) (*opensearch.Response, error) {
		return c.api.Nodes.HotThreads(ctx, &opensearchapi.NodesHotThreadsReq{})
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// insightsReq is GET /_insights/top_queries: the SDK generates no typed method
// for this endpoint (Python calls it via transport.perform_request for the
// same reason), so the wrapper builds the request itself. The path is relative
// — the transport prepends the base URL, as with every SDK request.
type insightsReq struct{}

func (insightsReq) GetRequest(method string) (*http.Request, error) {
	return &http.Request{
		Method:     method,
		URL:        &url.URL{Path: "/_insights/top_queries"},
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     make(http.Header),
	}, nil
}

// QueryInsightsRaw returns the raw body of GET /_insights/top_queries.
func (c *Client) QueryInsightsRaw(ctx context.Context) ([]byte, error) {
	resp, err := doRaw(ctx, func(ctx context.Context) (*opensearch.Response, error) {
		// Typed-nil NoBody forwards as untyped nil (the opensearchapi pattern),
		// so the body is returned verbatim without JSON unmarshaling.
		return opensearch.Do(ctx, c.api.Client, http.MethodGet, insightsReq{}, (*opensearch.NoBody)(nil))
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}
