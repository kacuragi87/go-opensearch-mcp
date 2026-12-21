package opensearch_client

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"

	opensearch "github.com/opensearch-project/opensearch-go/v4"
)

// searchReq is a raw request for the Search Relevance plugin endpoints.
// The SDK generates no typed methods for these endpoints, so the wrapper
// builds the request itself (the insightsReq pattern).
type searchReq struct {
	path string
	body []byte
}

func (r searchReq) GetRequest(method string) (*http.Request, error) {
	req, err := http.NewRequest(method, r.path, bytes.NewReader(r.body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

// GetQuerySet returns the raw JSON body of GET /_plugins/_search_relevance/query_sets/{id}.
func (c *Client) GetQuerySet(ctx context.Context, id string) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodGet, "/_plugins/_search_relevance/query_sets/"+url.PathEscape(id), nil)
}

// CreateQuerySet returns the raw JSON body of PUT /_plugins/_search_relevance/query_sets.
func (c *Client) CreateQuerySet(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPut, "/_plugins/_search_relevance/query_sets", body)
}

// SampleQuerySet returns the raw JSON body of POST /_plugins/_search_relevance/query_sets.
func (c *Client) SampleQuerySet(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPost, "/_plugins/_search_relevance/query_sets", body)
}

// DeleteQuerySet returns the raw JSON body of DELETE /_plugins/_search_relevance/query_sets/{id}.
func (c *Client) DeleteQuerySet(ctx context.Context, id string) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodDelete, "/_plugins/_search_relevance/query_sets/"+url.PathEscape(id), nil)
}

// GetExperiment returns the raw JSON body of GET /_plugins/_search_relevance/experiments/{id}.
func (c *Client) GetExperiment(ctx context.Context, id string) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodGet, "/_plugins/_search_relevance/experiments/"+url.PathEscape(id), nil)
}

// CreateExperiment returns the raw JSON body of PUT /_plugins/_search_relevance/experiments.
func (c *Client) CreateExperiment(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPut, "/_plugins/_search_relevance/experiments", body)
}

// DeleteExperiment returns the raw JSON body of DELETE /_plugins/_search_relevance/experiments/{id}.
func (c *Client) DeleteExperiment(ctx context.Context, id string) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodDelete, "/_plugins/_search_relevance/experiments/"+url.PathEscape(id), nil)
}

// GetJudgmentList returns the raw JSON body of GET /_plugins/_search_relevance/judgments/{id}.
func (c *Client) GetJudgmentList(ctx context.Context, id string) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodGet, "/_plugins/_search_relevance/judgments/"+url.PathEscape(id), nil)
}

// CreateJudgmentList returns the raw JSON body of PUT /_plugins/_search_relevance/judgments.
func (c *Client) CreateJudgmentList(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPut, "/_plugins/_search_relevance/judgments", body)
}

// DeleteJudgmentList returns the raw JSON body of DELETE /_plugins/_search_relevance/judgments/{id}.
func (c *Client) DeleteJudgmentList(ctx context.Context, id string) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodDelete, "/_plugins/_search_relevance/judgments/"+url.PathEscape(id), nil)
}

// CreateSearchConfiguration returns the raw JSON body of PUT /_plugins/_search_relevance/search_configurations.
func (c *Client) CreateSearchConfiguration(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPut, "/_plugins/_search_relevance/search_configurations", body)
}

// GetSearchConfiguration returns the raw JSON body of GET /_plugins/_search_relevance/search_configurations/{id}.
func (c *Client) GetSearchConfiguration(ctx context.Context, id string) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodGet, "/_plugins/_search_relevance/search_configurations/"+url.PathEscape(id), nil)
}

// DeleteSearchConfiguration returns the raw JSON body of DELETE /_plugins/_search_relevance/search_configurations/{id}.
func (c *Client) DeleteSearchConfiguration(ctx context.Context, id string) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodDelete, "/_plugins/_search_relevance/search_configurations/"+url.PathEscape(id), nil)
}

// SearchQuerySets returns the raw JSON body of POST /_plugins/_search_relevance/query_sets/_search.
func (c *Client) SearchQuerySets(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPost, "/_plugins/_search_relevance/query_sets/_search", body)
}

// SearchSearchConfigurations returns the raw JSON body of POST /_plugins/_search_relevance/search_configurations/_search.
func (c *Client) SearchSearchConfigurations(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPost, "/_plugins/_search_relevance/search_configurations/_search", body)
}

// SearchJudgments returns the raw JSON body of POST /_plugins/_search_relevance/judgments/_search.
func (c *Client) SearchJudgments(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPost, "/_plugins/_search_relevance/judgments/_search", body)
}

// SearchExperiments returns the raw JSON body of POST /_plugins/_search_relevance/experiments/_search.
func (c *Client) SearchExperiments(ctx context.Context, body []byte) ([]byte, error) {
	return c.searchRaw(ctx, http.MethodPost, "/_plugins/_search_relevance/experiments/_search", body)
}

// searchRaw is the shared helper for all search group wrappers. It builds a
// searchReq, calls doRaw for error normalization, and reads the response body.
func (c *Client) searchRaw(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	req := searchReq{path: path, body: body}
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
