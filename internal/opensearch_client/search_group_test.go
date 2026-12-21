package opensearch_client

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestSearchWrappers exercises the search group wrappers against an httptest
// cluster: each asserts the method, path, and (for body wrappers) the request
// body bytes, and that the wrapper returns the response body verbatim.
// The cluster_group_test pattern.
func TestSearchWrappers(t *testing.T) {
	type call struct {
		name   string
		path   string
		method string
		body   string // expected request body (for POST/PUT); "" for GET/DELETE
		run    func(c *Client) ([]byte, error)
		want   string // expected response body
	}
	calls := []call{
		{
			name: "GetQuerySet", path: "/_plugins/_search_relevance/query_sets/qs-1", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.GetQuerySet(context.Background(), "qs-1")
			},
			want: `{"query_set_id":"qs-1","name":"test"}`,
		},
		{
			name: "CreateQuerySet", path: "/_plugins/_search_relevance/query_sets", method: http.MethodPut,
			body: `{"name":"test","description":"d","sampling":"manual","querySetQueries":[{"queryText":"q1"}]}`,
			run: func(c *Client) ([]byte, error) {
				return c.CreateQuerySet(context.Background(), []byte(`{"name":"test","description":"d","sampling":"manual","querySetQueries":[{"queryText":"q1"}]}`))
			},
			want: `{"query_set_id":"qs-1"}`,
		},
		{
			name: "SampleQuerySet", path: "/_plugins/_search_relevance/query_sets", method: http.MethodPost,
			body: `{"name":"test","description":"d","sampling":"topn","querySetSize":10}`,
			run: func(c *Client) ([]byte, error) {
				return c.SampleQuerySet(context.Background(), []byte(`{"name":"test","description":"d","sampling":"topn","querySetSize":10}`))
			},
			want: `{"query_set_id":"qs-2"}`,
		},
		{
			name: "DeleteQuerySet", path: "/_plugins/_search_relevance/query_sets/qs-1", method: http.MethodDelete,
			run: func(c *Client) ([]byte, error) {
				return c.DeleteQuerySet(context.Background(), "qs-1")
			},
			want: `{"result":"deleted"}`,
		},
		{
			name: "GetExperiment", path: "/_plugins/_search_relevance/experiments/exp-1", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.GetExperiment(context.Background(), "exp-1")
			},
			want: `{"experiment_id":"exp-1","type":"PAIRWISE_COMPARISON"}`,
		},
		{
			name: "CreateExperiment", path: "/_plugins/_search_relevance/experiments", method: http.MethodPut,
			body: `{"querySetId":"qs-1","searchConfigurationList":["c1","c2"],"size":10,"type":"PAIRWISE_COMPARISON"}`,
			run: func(c *Client) ([]byte, error) {
				return c.CreateExperiment(context.Background(), []byte(`{"querySetId":"qs-1","searchConfigurationList":["c1","c2"],"size":10,"type":"PAIRWISE_COMPARISON"}`))
			},
			want: `{"experiment_id":"exp-1"}`,
		},
		{
			name: "DeleteExperiment", path: "/_plugins/_search_relevance/experiments/exp-1", method: http.MethodDelete,
			run: func(c *Client) ([]byte, error) {
				return c.DeleteExperiment(context.Background(), "exp-1")
			},
			want: `{"result":"deleted"}`,
		},
		{
			name: "GetJudgmentList", path: "/_plugins/_search_relevance/judgments/j-1", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.GetJudgmentList(context.Background(), "j-1")
			},
			want: `{"judgment_id":"j-1","type":"IMPORT_JUDGMENT"}`,
		},
		{
			name: "CreateJudgmentList", path: "/_plugins/_search_relevance/judgments", method: http.MethodPut,
			body: `{"name":"test","type":"IMPORT_JUDGMENT","judgmentRatings":[{"query":"q","ratings":[{"docId":"d1","rating":3}]}]}`,
			run: func(c *Client) ([]byte, error) {
				return c.CreateJudgmentList(context.Background(), []byte(`{"name":"test","type":"IMPORT_JUDGMENT","judgmentRatings":[{"query":"q","ratings":[{"docId":"d1","rating":3}]}]}`))
			},
			want: `{"judgment_id":"j-1"}`,
		},
		{
			name: "DeleteJudgmentList", path: "/_plugins/_search_relevance/judgments/j-1", method: http.MethodDelete,
			run: func(c *Client) ([]byte, error) {
				return c.DeleteJudgmentList(context.Background(), "j-1")
			},
			want: `{"result":"deleted"}`,
		},
		{
			name: "CreateSearchConfiguration", path: "/_plugins/_search_relevance/search_configurations", method: http.MethodPut,
			body: `{"name":"test","index":"my-index","query":"{\"query\":{\"match\":{\"title\":\"%SearchText%\"}}}"}`,
			run: func(c *Client) ([]byte, error) {
				return c.CreateSearchConfiguration(context.Background(), []byte(`{"name":"test","index":"my-index","query":"{\"query\":{\"match\":{\"title\":\"%SearchText%\"}}}"}`))
			},
			want: `{"search_configuration_id":"sc-1"}`,
		},
		{
			name: "GetSearchConfiguration", path: "/_plugins/_search_relevance/search_configurations/sc-1", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.GetSearchConfiguration(context.Background(), "sc-1")
			},
			want: `{"search_configuration_id":"sc-1","name":"test"}`,
		},
		{
			name: "DeleteSearchConfiguration", path: "/_plugins/_search_relevance/search_configurations/sc-1", method: http.MethodDelete,
			run: func(c *Client) ([]byte, error) {
				return c.DeleteSearchConfiguration(context.Background(), "sc-1")
			},
			want: `{"result":"deleted"}`,
		},
		{
			name: "SearchQuerySets", path: "/_plugins/_search_relevance/query_sets/_search", method: http.MethodPost,
			body: `{"query":{"match_all":{}}}`,
			run: func(c *Client) ([]byte, error) {
				return c.SearchQuerySets(context.Background(), []byte(`{"query":{"match_all":{}}}`))
			},
			want: `{"hits":{"hits":[]}}`,
		},
		{
			name: "SearchSearchConfigurations", path: "/_plugins/_search_relevance/search_configurations/_search", method: http.MethodPost,
			body: `{"query":{"match_all":{}}}`,
			run: func(c *Client) ([]byte, error) {
				return c.SearchSearchConfigurations(context.Background(), []byte(`{"query":{"match_all":{}}}`))
			},
			want: `{"hits":{"hits":[]}}`,
		},
		{
			name: "SearchJudgments", path: "/_plugins/_search_relevance/judgments/_search", method: http.MethodPost,
			body: `{"query":{"match_all":{}}}`,
			run: func(c *Client) ([]byte, error) {
				return c.SearchJudgments(context.Background(), []byte(`{"query":{"match_all":{}}}`))
			},
			want: `{"hits":{"hits":[]}}`,
		},
		{
			name: "SearchExperiments", path: "/_plugins/_search_relevance/experiments/_search", method: http.MethodPost,
			body: `{"query":{"match_all":{}}}`,
			run: func(c *Client) ([]byte, error) {
				return c.SearchExperiments(context.Background(), []byte(`{"query":{"match_all":{}}}`))
			},
			want: `{"hits":{"hits":[]}}`,
		},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotMethod, gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotMethod = r.Method
				if r.Body != nil {
					buf := new(bytes.Buffer)
					_, _ = buf.ReadFrom(r.Body)
					gotBody = buf.String()
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.want))
			}))
			defer srv.Close()

			c, err := New(context.Background(), Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			defer c.Close()

			got, err := tc.run(c)
			if err != nil {
				t.Fatalf("wrapper: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("body = %q; want %q", got, tc.want)
			}
			if gotPath != tc.path {
				t.Errorf("path = %q; want %q", gotPath, tc.path)
			}
			if gotMethod != tc.method {
				t.Errorf("method = %q; want %q", gotMethod, tc.method)
			}
			if tc.body != "" && gotBody != tc.body {
				t.Errorf("request body = %q; want %q", gotBody, tc.body)
			}
		})
	}
}
