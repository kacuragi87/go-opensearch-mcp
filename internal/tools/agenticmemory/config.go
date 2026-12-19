package agenticmemory

// Config is the agentic-memory-domain tool configuration. Package-owned block
// (package-owned-config rule): the aggregator maps tools.agentic_memory from
// TOML and hands it to Register.
type Config struct {
	// MemoryContainerID is the default memory container the tools operate on
	// when a call does not carry the memory_container_id argument. Empty means
	// "no default" — the call must then provide the argument.
	MemoryContainerID string `toml:"memory_container_id"`
}
