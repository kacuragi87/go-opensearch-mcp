// Package cluster is the cluster/nodes tool domain: eight read tools
// (ListClusters, GetClusterState, CatNodes, GetNodes, GetNodesHotThreads,
// GetLongRunningTasks, GetQueryInsights, ClusterHealth). Only ClusterHealth is
// in the core_tools category; the other seven are registered but
// uncategorized, as in Python. Each tool is exported as a constructor —
// NewXxx(client) returning (mcp.Tool, mcpgo.ToolHandlerFunc) — which the central
// registry in internal/tools wraps into a ToolSpec; this package never registers
// itself into the server.
package cluster
