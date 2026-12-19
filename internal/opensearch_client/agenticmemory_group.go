package opensearch_client

import (
	"context"
	"net/http"
	"net/url"
)

// The agentic memory group wraps the ML Commons memory containers API
// (/_plugins/_ml/memory_containers/...). Every path segment is escaped with
// url.PathEscape (matching Python's quote(..., safe='')), and the wrappers go
// through coreReq/coreRaw like the core group — no new request type.

// CreateAgenticMemorySessionRaw returns the raw body of
// POST /_plugins/_ml/memory_containers/{container_id}/memories/sessions.
func (c *Client) CreateAgenticMemorySessionRaw(ctx context.Context, containerID string, body []byte) ([]byte, error) {
	return c.coreRaw(ctx, http.MethodPost, coreReq{
		path: "/_plugins/_ml/memory_containers/" + url.PathEscape(containerID) + "/memories/sessions",
		body: body,
	})
}

// AddAgenticMemoriesRaw returns the raw body of
// POST /_plugins/_ml/memory_containers/{container_id}/memories.
func (c *Client) AddAgenticMemoriesRaw(ctx context.Context, containerID string, body []byte) ([]byte, error) {
	return c.coreRaw(ctx, http.MethodPost, coreReq{
		path: "/_plugins/_ml/memory_containers/" + url.PathEscape(containerID) + "/memories",
		body: body,
	})
}

// GetAgenticMemoryRaw returns the raw body of
// GET /_plugins/_ml/memory_containers/{container_id}/memories/{type}/{memory_id}.
func (c *Client) GetAgenticMemoryRaw(ctx context.Context, containerID, memoryType, id string) ([]byte, error) {
	return c.coreRaw(ctx, http.MethodGet, coreReq{
		path: "/_plugins/_ml/memory_containers/" + url.PathEscape(containerID) + "/memories/" + url.PathEscape(memoryType) + "/" + url.PathEscape(id),
	})
}

// UpdateAgenticMemoryRaw returns the raw body of
// PUT /_plugins/_ml/memory_containers/{container_id}/memories/{type}/{memory_id}.
func (c *Client) UpdateAgenticMemoryRaw(ctx context.Context, containerID, memoryType, id string, body []byte) ([]byte, error) {
	return c.coreRaw(ctx, http.MethodPut, coreReq{
		path: "/_plugins/_ml/memory_containers/" + url.PathEscape(containerID) + "/memories/" + url.PathEscape(memoryType) + "/" + url.PathEscape(id),
		body: body,
	})
}

// DeleteAgenticMemoryByIDRaw returns the raw body of
// DELETE /_plugins/_ml/memory_containers/{container_id}/memories/{type}/{memory_id}.
func (c *Client) DeleteAgenticMemoryByIDRaw(ctx context.Context, containerID, memoryType, id string) ([]byte, error) {
	return c.coreRaw(ctx, http.MethodDelete, coreReq{
		path: "/_plugins/_ml/memory_containers/" + url.PathEscape(containerID) + "/memories/" + url.PathEscape(memoryType) + "/" + url.PathEscape(id),
	})
}

// DeleteAgenticMemoryByQueryRaw returns the raw body of
// POST /_plugins/_ml/memory_containers/{container_id}/memories/{type}/_delete_by_query.
func (c *Client) DeleteAgenticMemoryByQueryRaw(ctx context.Context, containerID, memoryType string, body []byte) ([]byte, error) {
	return c.coreRaw(ctx, http.MethodPost, coreReq{
		path: "/_plugins/_ml/memory_containers/" + url.PathEscape(containerID) + "/memories/" + url.PathEscape(memoryType) + "/_delete_by_query",
		body: body,
	})
}

// SearchAgenticMemoryRaw returns the raw body of
// GET /_plugins/_ml/memory_containers/{container_id}/memories/{type}/_search; the query
// body rides the GET, like the reference's transport.perform_request.
func (c *Client) SearchAgenticMemoryRaw(ctx context.Context, containerID, memoryType string, body []byte) ([]byte, error) {
	return c.coreRaw(ctx, http.MethodGet, coreReq{
		path: "/_plugins/_ml/memory_containers/" + url.PathEscape(containerID) + "/memories/" + url.PathEscape(memoryType) + "/_search",
		body: body,
	})
}
