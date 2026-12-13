package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/kacuragi87/go-opensearch-mcp/internal/cli"
)

func main() {
	// Signals are owned here and only here: Run's context is the shutdown
	// signal, so the server's graceful path is a cancelled context and nothing
	// below installs a second handler.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.Run(ctx, os.Args[1:]))
}
