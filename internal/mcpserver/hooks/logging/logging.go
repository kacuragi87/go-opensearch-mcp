// Package logging emits the tool-call log records: a before/after
// tools/call pair that times each call and writes logging.ToolCalled through
// the parameter logger. The event is the same tool_call/duration_ms record the
// Python tool_executor emits.
package logging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Hooks wires the tool-call log hooks onto hooks. Call it once per aggregate.
//
// mcp-go fires the after-hook only when the request succeeded, so tool-level
// errors (this port's handlers return them as IsError results, never Go
// errors) are logged there; protocol-level failures (tool not found,
// unparsable request) reach onError, where the metric hook already counts
// error_total — the error hook drops the start entry so a failed call cannot
// leak it.
//
// The start map lives in the closure, not on the package: two servers in one
// test binary must not share in-flight state, and a package variable would
// violate the no-package-level-mutable-state rule.
func Hooks(log *slog.Logger) *mcpgo.Hooks {
	var (
		starts sync.Map
		hooks  = &mcpgo.Hooks{}
	)

	hooks.AddBeforeCallTool(func(ctx context.Context, id any, message *mcp.CallToolRequest) {
		starts.Store(sessionKey(ctx, id), time.Now())
	})

	hooks.AddAfterCallTool(func(ctx context.Context, id any, message *mcp.CallToolRequest, result any) {
		start, ok := starts.LoadAndDelete(sessionKey(ctx, id))
		if !ok {
			return
		}
		name := message.Params.Name
		elapsed := time.Since(start.(time.Time))
		var err error
		if r, ok := result.(*mcp.CallToolResult); ok && r.IsError {
			err = toolErrorText(r)
		}
		logging.ToolCalled(log, name, elapsed, err)
	})

	hooks.AddOnError(func(ctx context.Context, id any, method mcp.MCPMethod, _ any, _ error) {
		if method == mcp.MethodToolsCall {
			starts.Delete(sessionKey(ctx, id))
		}
	})

	return hooks
}

// sessionKey combines the session ID with the JSON-RPC id so that concurrent
// clients in stateless HTTP (which all number from id:1) do not overwrite each
// other. mcp-go passes a session per HTTP request via ClientSessionFromContext.
func sessionKey(ctx context.Context, id any) string {
	session := mcpgo.ClientSessionFromContext(ctx)
	if session == nil {
		return fmt.Sprintf("stdio:%v", id)
	}
	return fmt.Sprintf("%s:%v", session.SessionID(), id)
}

// toolErrorText returns the first text content of an error result, so the log
// record carries the message the client saw rather than a generic "error".
func toolErrorText(r *mcp.CallToolResult) error {
	for _, c := range r.Content {
		if tc, ok := mcp.AsTextContent(c); ok {
			return errors.New(tc.Text)
		}
	}
	return errors.New("tool error")
}
