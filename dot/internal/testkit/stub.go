package testkit

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
	"testing"
)

const (
	stubMagic         = "__dot_test_stub__"
	stubArgvHandler   = "__argv__"
	stubArgvInHandler = "__argv_stdin__"
)

// StubFunc implements a fake CLI command invoked through a POSIX trampoline written by WriteStub.
// It receives the invoked script path ($0) and command arguments ($@), returning the exit code.
type StubFunc func(invokedPath string, args []string) int

// RunStubIfRequested dispatches stub invocations before flag.Parse in TestMain and exits.
// It supports built-in argv and argv+stdin recorders in addition to caller-supplied handlers.
func RunStubIfRequested(handlers map[string]StubFunc) {
	code, handled := dispatchStub(os.Args, handlers)
	if handled {
		// Exit via syscall.Exit to skip Go's -cover atexit hook, keeping stub stderr clean under `go test -cover`.
		syscall.Exit(code) //nolint:revive // deep-exit: TestMain stub dispatcher exits before flag.Parse
	}
}

func dispatchStub(argv []string, handlers map[string]StubFunc) (int, bool) {
	if len(argv) < 3 || argv[1] != stubMagic {
		return 0, false
	}
	name := argv[2]
	switch name {
	case stubArgvHandler:
		return runArgvStub(argv[3:]), true
	case stubArgvInHandler:
		return runArgvStdinStub(argv[3:]), true
	}
	fn, ok := handlers[name]
	if !ok {
		_, _ = fmt.Fprintf(os.Stderr, "testkit: unknown stub handler %q\n", name)
		return 127, true
	}
	if len(argv) < 4 {
		_, _ = fmt.Fprintf(os.Stderr, "testkit: stub %q missing invoked path\n", name)
		return 127, true
	}
	return fn(argv[3], argv[4:]), true
}

func stubExitCode(exitEnv string) int {
	if exitEnv == "" {
		return 0
	}
	raw := os.Getenv(exitEnv)
	if raw == "" {
		return 0
	}
	code, err := strconv.Atoi(raw)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "testkit: invalid %s=%q: %v\n", exitEnv, raw, err)
		return 2
	}
	return code
}

func writeJSONArgs(outPath string, args []string) error {
	if args == nil {
		args = []string{}
	}
	data, err := json.Marshal(args)
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, data, 0o600)
}

func runArgvStub(rest []string) int {
	if len(rest) < 3 {
		_, _ = fmt.Fprintln(os.Stderr, "testkit: argv stub missing arguments")
		return 127
	}
	if err := writeJSONArgs(rest[0], rest[3:]); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "testkit: write argv %s: %v\n", rest[0], err)
		return 1
	}
	return stubExitCode(rest[1])
}

func runArgvStdinStub(rest []string) int {
	if len(rest) < 4 {
		_, _ = fmt.Fprintln(os.Stderr, "testkit: argv-stdin stub missing arguments")
		return 127
	}
	if err := writeJSONArgs(rest[0], rest[4:]); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "testkit: write argv %s: %v\n", rest[0], err)
		return 1
	}
	inBytes, err := io.ReadAll(os.Stdin)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "testkit: read stdin: %v\n", err)
		return 1
	}
	if err := os.WriteFile(rest[1], inBytes, 0o600); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "testkit: write stdin %s: %v\n", rest[1], err)
		return 1
	}
	return stubExitCode(rest[2])
}

func appendTrampolineCmd(b []byte, exe string, prefixArgs []string) []byte {
	b = append(b, ShellSingleQuote(exe)...)
	b = append(b, ' ')
	b = append(b, ShellSingleQuote(stubMagic)...)
	for _, a := range prefixArgs {
		b = append(b, ' ')
		b = append(b, ShellSingleQuote(a)...)
	}
	return append(b, ` "$0" "$@"`...)
}

func writeTrampoline(tb testing.TB, path string, prefixArgs ...string) string {
	tb.Helper()
	exe, err := os.Executable()
	if err != nil {
		tb.Fatalf("os.Executable: %v", err)
	}
	b := make([]byte, 0, 256)
	b = append(b, "#!/bin/sh\nexec "...)
	b = appendTrampolineCmd(b, exe, prefixArgs)
	b = append(b, '\n')
	return WriteExecutable(tb, path, string(b), 0o755)
}

// WriteStub writes a POSIX trampoline at path that dispatches to handler registered in TestMain.
func WriteStub(tb testing.TB, path, handler string) string {
	tb.Helper()
	return writeTrampoline(tb, path, handler)
}

// WriteArgvRecorder writes a POSIX trampoline at path that records argv[1:] as JSON to outPath
// and exits with the integer value of exitEnv (if non-empty and set).
func WriteArgvRecorder(tb testing.TB, path, outPath, exitEnv string) string {
	tb.Helper()
	return writeTrampoline(tb, path, stubArgvHandler, outPath, exitEnv)
}

// WriteArgvStdinRecorder writes a POSIX trampoline at path that records argv[1:] as JSON to
// argvOutPath, writes raw stdin bytes to stdinOutPath, and exits with exitEnv (if non-empty and set).
func WriteArgvStdinRecorder(tb testing.TB, path, argvOutPath, stdinOutPath, exitEnv string) string {
	tb.Helper()
	return writeTrampoline(tb, path, stubArgvInHandler, argvOutPath, stdinOutPath, exitEnv)
}
