package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/spf13/cobra"
)

// fang caches the help width in sync.OnceValue on the first render, so the first
// test to print help fixes the width for the whole binary. Pin it before any
// test runs; otherwise assertions depend on test order.
//
// The colour-forcing variables are cleared for the same reason in the other
// direction: colorprofile honours CLICOLOR_FORCE and TTY_FORCE even when the
// writer is a buffer, so a CI environment that sets them would make the
// "no ANSI escapes" assertions fail on a correct tree.
func TestMain(m *testing.M) {
	os.Setenv("__FANG_TEST_WIDTH", "100")
	os.Unsetenv("CLICOLOR_FORCE")
	os.Unsetenv("TTY_FORCE")
	os.Unsetenv("FORCE_COLOR")
	os.Exit(m.Run())
}

// newTestRoot builds the command tree with stdout and stderr kept apart: whether
// a line went to the protocol channel or the log channel is exactly what Task 6
// has to get right, so the two buffers must not be merged here.
//
// stdin is an empty reader, not os.Stdin. Once runServer starts a real stdio
// server, a test that reaches the success path would otherwise read the test
// binary's own stdin: under `go test` that is usually /dev/null, but a developer
// running the suite from a terminal with input pending would hang the test. An
// exhausted reader makes the stdio session return immediately, which is the
// behaviour every one of these tests assumes.
func newTestRoot(t *testing.T) (*cobra.Command, *strings.Builder, *strings.Builder) {
	t.Helper()
	var out, errOut strings.Builder
	root := NewRootCommand(Deps{})
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetIn(strings.NewReader(""))
	return root, &out, &errOut
}

func TestVersionPrintsBuildVersion(t *testing.T) {
	root, out, _ := newTestRoot(t)

	if err := Execute(context.Background(), root, []string{"--version"}); err != nil {
		t.Fatalf("Execute --version: %v", err)
	}
	// The whole line is pinned, not just the version substring: fang installs a
	// default version string when none is passed, so a "contains dev" assertion
	// would still pass if WithVersion were dropped.
	want := "mcp-opensearch " + buildinfoVersion() + " (" + runtime.Version() + ")"
	if got := strings.TrimSpace(out.String()); got != want {
		t.Errorf("--version = %q; want %q", got, want)
	}
}

func TestHelpIsStyledAndNonEmpty(t *testing.T) {
	root, out, _ := newTestRoot(t)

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
	root, _, errOut := newTestRoot(t)

	err := Execute(context.Background(), root, []string{"--nope"})
	if err == nil {
		t.Fatal("want an error for an unknown flag")
	}
	text := strings.TrimRight(errOut.String(), "\n")
	if strings.Contains(text, "\n") {
		t.Errorf("error output is not one line: %q", text)
	}
	if strings.Contains(text, "\x1b") {
		t.Errorf("error output contains ANSI escapes: %q", text)
	}
}

// TestExitCodes pins the whole table from the spec in one place. main is three
// lines long, so nothing else can observe a regression in the mapping.
func TestExitCodes(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"success", nil, 0},
		{"runtime failure", errors.New("boom"), 1},
		{"usage or config", &ExitError{Code: 2, Err: errors.New("bad flag")}, 2},
		{"wrapped usage", fmt.Errorf("outer: %w", &ExitError{Code: 2, Err: errors.New("x")}), 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := exitCodeOf(tc.err); got != tc.want {
				t.Errorf("exitCodeOf(%v) = %d; want %d", tc.err, got, tc.want)
			}
		})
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
