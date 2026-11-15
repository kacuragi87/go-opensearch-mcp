package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/spf13/cobra"
)

// fang caches the help width in sync.OnceValue on the first render, so the first
// test to print help fixes the width for the whole binary. Pin it before any
// test runs; otherwise assertions depend on test order.
func TestMain(m *testing.M) {
	os.Setenv("__FANG_TEST_WIDTH", "100")
	os.Exit(m.Run())
}

// newTestRoot builds the command tree and routes everything into one buffer.
func newTestRoot(t *testing.T) (*cobra.Command, *strings.Builder) {
	t.Helper()
	var out strings.Builder
	root := NewRootCommand(Deps{})
	root.SetOut(&out)
	root.SetErr(&out)
	return root, &out
}

func TestVersionPrintsBuildVersion(t *testing.T) {
	root, out := newTestRoot(t)

	if err := Execute(context.Background(), root, []string{"--version"}); err != nil {
		t.Fatalf("Execute --version: %v", err)
	}
	if !strings.Contains(out.String(), buildinfoVersion()) {
		t.Errorf("version output %q does not contain %q", out.String(), buildinfoVersion())
	}
}

func TestHelpIsStyledAndNonEmpty(t *testing.T) {
	root, out := newTestRoot(t)

	if err := Execute(context.Background(), root, []string{"--help"}); err != nil {
		t.Fatalf("Execute --help: %v", err)
	}
	text := out.String()
	// fang v2 uppercases section titles (theme.go: Transform(strings.ToUpper)),
	// so the heading is "USAGE". Compare case-insensitively to assert the
	// section exists without pinning fang's casing.
	if !strings.Contains(strings.ToLower(text), "usage") {
		t.Errorf("help output has no usage section:\n%s", text)
	}
	if strings.Contains(text, "\x1b") {
		t.Errorf("help written to a buffer contains ANSI escapes:\n%q", text)
	}
}

func TestUnknownFlagIsOnePlainLine(t *testing.T) {
	root, out := newTestRoot(t)

	err := Execute(context.Background(), root, []string{"--nope"})
	if err == nil {
		t.Fatal("want an error for an unknown flag")
	}
	text := strings.TrimRight(out.String(), "\n")
	if strings.Contains(text, "\n") {
		t.Errorf("error output is not one line: %q", text)
	}
	if strings.Contains(text, "\x1b") {
		t.Errorf("error output contains ANSI escapes: %q", text)
	}
}

func TestUnknownFlagExitsTwo(t *testing.T) {
	code := runWithArgs(t, []string{"--nope"})
	if code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
}

// TestExitErrorKeepsItsCode guards the contract main relies on: the code travels
// with the error, and wrapping it does not lose either the code or the cause.
func TestExitErrorKeepsItsCode(t *testing.T) {
	cause := errors.New("boom")
	err := &ExitError{Code: 3, Err: cause}

	if err.Error() != cause.Error() {
		t.Errorf("Error() = %q; want %q", err.Error(), cause.Error())
	}
	if !errors.Is(err, cause) {
		t.Error("errors.Is must reach the wrapped cause")
	}
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 3 {
		t.Errorf("errors.As must recover ExitError with code 3; got %+v", exit)
	}
}

// buildinfoVersion keeps the assertion independent of where the version lives.
func buildinfoVersion() string { return buildinfo.Version }

// runWithArgs executes the tree the way main does, discarding output.
func runWithArgs(t *testing.T, args []string) int {
	t.Helper()
	root := NewRootCommand(Deps{})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	return exitCodeOf(Execute(context.Background(), root, args))
}
