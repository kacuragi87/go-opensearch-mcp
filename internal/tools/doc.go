// Package tools is the central tool registry: buildRegistry declares all 43
// tools with their category and write classification, ApplyFilters applies
// the visibility policy (write → enabled → disabled), and Register stamps
// each survivor's category into _meta and hands it to the server. The domain
// packages export plain constructors; only this package references them.
package tools
