// Package indices is the indices tool domain: eleven read tools (ListIndex,
// IndexMapping, SearchIndex, GetShards, GetIndexInfo, GetIndexStats,
// GetSegments, GetAllocation, Count, Explain, Msearch). Only the first four
// plus Count, Explain and Msearch are in the core_tools category; GetIndexInfo,
// GetIndexStats, GetSegments and GetAllocation are registered but uncategorized,
// as in Python. The domain is configured through the typed per-tool block in
// Config. Tools are exported as constructors for the central registry in
// internal/tools.
package indices
