package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"charm.land/fang/v2"
	"github.com/charmbracelet/x/term"
	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/spf13/cobra"
)

// ExitError carries the process exit code for a failure. Errors that are not
// ExitError exit 1: a runtime failure is the default, and only the cases that
// deserve their own code say so.
type ExitError struct {
	Code int
	Err  error
}

// Error and Unwrap exist so the code survives any amount of wrapping: main
// classifies with errors.As, and the message a user sees is the underlying one.
func (e *ExitError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("exit status %d", e.Code)
	}
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error { return e.Err }

// Execute runs the command tree through fang, which installs the styled help,
// the styled errors and --version.
//
// The error handler is a closure over root because it must inspect the writers
// at error time, not at construction time: tests (and Task 6) replace the
// command's output before executing it. fang wraps stderr in a
// *colorprofile.Writer, and that type has no Fd method, so fang's own
// "not a terminal" branch never fires: the check is made here against the
// command's real stderr instead of against the wrapper.
func Execute(ctx context.Context, root *cobra.Command, args []string) error {
	root.SetArgs(args)
	return fang.Execute(ctx, root,
		fang.WithVersion(buildinfo.Version),
		fang.WithNotifySignal(os.Interrupt, syscall.SIGTERM),
		fang.WithoutCompletions(),
		fang.WithoutManpage(),
		fang.WithErrorHandler(func(w io.Writer, styles fang.Styles, err error) {
			if !isTerminalWriter(root.ErrOrStderr()) {
				_, _ = fmt.Fprintln(w, err.Error())
				return
			}
			fang.DefaultErrorHandler(w, styles, err)
		}),
	)
}

// isTerminalWriter reports whether w writes to a terminal. A writer without an
// Fd method (a buffer in tests, a file redirected to a pipe) is not one.
func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(f.Fd())
}

// Run is the whole of main: build the tree, execute it, map the error to an
// exit code.
func Run(ctx context.Context, args []string) int {
	return exitCodeOf(Execute(ctx, NewRootCommand(Deps{}), args))
}

// exitCodeOf is the single place that decides what a returned error means for
// the process exit status. Tests use it too, so they cannot drift from main.
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}
	return 1
}
