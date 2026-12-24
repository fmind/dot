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
	mu               sync.Mutex
	calls            []RecordedCall
	interactiveCalls [][]string

	WhichFn       func(cmd string) (string, bool)
	Bins          map[string]string
	RunFn         func(args []string, opts runner.RunOptions) (runner.CommandResult, error)
	InteractiveFn func(args []string, opts runner.InteractiveOptions) (int, error)
	NeedTTY       bool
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

// Interactive records the invocation and delegates to InteractiveFn outside the mutex.
func (f *FakeRunner) Interactive(_ context.Context, args []string, opts runner.InteractiveOptions) (int, error) {
	f.mu.Lock()
	f.interactiveCalls = append(f.interactiveCalls, slices.Clone(args))
	f.mu.Unlock()
	if f.InteractiveFn != nil {
		return f.InteractiveFn(args, opts)
	}
	return 0, nil
}

// RequiresTTY returns NeedTTY.
func (f *FakeRunner) RequiresTTY() bool { return f.NeedTTY }

// Calls returns a snapshot of recorded Run calls.
func (f *FakeRunner) Calls() []RecordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// InteractiveCalls returns a snapshot of recorded Interactive argv slices.
func (f *FakeRunner) InteractiveCalls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.interactiveCalls)
}

// ResetCalls clears all recorded Run and Interactive calls.
func (f *FakeRunner) ResetCalls() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = nil
	f.interactiveCalls = nil
}
