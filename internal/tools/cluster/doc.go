// Package cluster is the cluster/nodes tool domain: seven read tools
// (ListClusters, GetClusterState, CatNodes, GetNodes, GetNodesHotThreads,
// GetLongRunningTasks, GetQueryInsights), all in the core_tools category.
// Each tool is exported as a constructor — NewXxx(client) returning
// (mcp.Tool, mcpgo.ToolHandlerFunc) — which the central registry in
// internal/tools wraps into a ToolSpec; this package never registers itself
// into the server.
package cluster
