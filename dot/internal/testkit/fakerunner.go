package testkit

import (
	"context"
	"slices"
	"sync"

	"github.com/fmind/dot/dot/internal/runner"
)

var _ runner.Runner = (*FakeRunner)(nil)

// RecordedCall captures argv and options passed to FakeRunner.Run.
type RecordedCall struct {
	Args []string
	Opts runner.RunOptions
}

// FakeRunner is a thread-safe recording test double for runner.Runner.
type FakeRunner struct {
	mu    sync.Mutex
	calls []RecordedCall

	WhichFn func(cmd string) (string, bool)
	Bins    map[string]string
	RunFn   func(args []string, opts runner.RunOptions) (runner.CommandResult, error)
}

// Which resolves cmd using WhichFn, Bins, or a default /usr/bin/<cmd> hit when both are nil.
func (f *FakeRunner) Which(cmd string) (string, bool) {
	if f.WhichFn != nil {
		return f.WhichFn(cmd)
	}
	if f.Bins != nil {
		p, ok := f.Bins[cmd]
		return p, ok
	}
	return "/usr/bin/" + cmd, true
}

// Run records the invocation and delegates to RunFn outside the mutex.
func (f *FakeRunner) Run(_ context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
	f.mu.Lock()
	f.calls = append(f.calls, RecordedCall{Args: slices.Clone(args), Opts: opts})
	f.mu.Unlock()
	if f.RunFn != nil {
		return f.RunFn(args, opts)
	}
	return runner.CommandResult{}, nil
}

// Calls returns a snapshot of recorded Run calls.
func (f *FakeRunner) Calls() []RecordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// ResetCalls clears all recorded Run calls.
func (f *FakeRunner) ResetCalls() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = nil
}
