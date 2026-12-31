package testkit

import (
	"context"

	"github.com/fmind/dot/dot/internal/runner"
)

var _ runner.Runner = (*FakeRunner)(nil)

// FakeRunner is a test double for runner.Runner.
type FakeRunner struct {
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

// Run delegates to RunFn when set, otherwise returns an empty CommandResult.
func (f *FakeRunner) Run(_ context.Context, args []string, opts runner.RunOptions) (runner.CommandResult, error) {
	if f.RunFn != nil {
		return f.RunFn(args, opts)
	}
	return runner.CommandResult{}, nil
}
