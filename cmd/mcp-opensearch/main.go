package main

import (
	"context"
	"os"

	"github.com/kacuragi87/go-opensearch-mcp/internal/cli"
)

func main() {
	// fang reports the error itself, with styling on a terminal and one bare
	// line otherwise, so nothing is printed here.
	os.Exit(cli.Run(context.Background(), os.Args[1:]))
}
