// Package runctx holds config-free CLI runtime state, streams, subprocess execution, and signal lifecycle helpers.
package runctx

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

// State carries config-free runtime streams, color settings, timeouts, home directory,
// injectable environment, exec hook, and subprocess execution.
type State struct {
	NoColor   bool
	ColorMode report.ColorMode
	Timeout   time.Duration
	Runner    runner.Runner
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	Home      string
	// Env holds KEY=VAL entries when non-nil; nil inherits the live process environment.
	Env []string
	// ExecFn replaces syscall.Exec in tests; nil delegates to DefaultExec.
	ExecFn func(argv0 string, argv, envv []string) error
}

// DefaultExec restores default signal dispositions and replaces the current process via syscall.Exec.
func DefaultExec(argv0 string, argv, envv []string) error {
	// Restore default signal dispositions so exec'd children never inherit caught signals.
	signal.Reset(syscall.SIGPIPE, os.Interrupt, syscall.SIGTERM)
	return syscall.Exec(argv0, argv, envv) //nolint:gosec // G204: intentional exec of resolved target binary
}

// New returns a State wired to the provided streams and OSRunner.
func New(noColor bool, stdin io.Reader, stdout, stderr io.Writer) *State {
	home, _ := os.UserHomeDir()
	return &State{
		NoColor: noColor,
		Runner:  runner.NewOSRunner(),
		Stdin:   stdin,
		Stdout:  stdout,
		Stderr:  stderr,
		Home:    home,
	}
}

// LookupEnv resolves key from s.Env (last entry wins) when non-nil, otherwise os.LookupEnv.
func (s *State) LookupEnv(key string) (string, bool) {
	if s == nil || s.Env == nil {
		return os.LookupEnv(key)
	}
	prefix := key + "="
	for _, entry := range slices.Backward(s.Env) {
		if val, ok := strings.CutPrefix(entry, prefix); ok {
			return val, true
		}
	}
	return "", false
}

// Getenv resolves key from s.Env when non-nil, otherwise os.Getenv.
func (s *State) Getenv(key string) string {
	val, _ := s.LookupEnv(key)
	return val
}

// Environ returns a copy of s.Env when non-nil, otherwise os.Environ().
func (s *State) Environ() []string {
	if s == nil || s.Env == nil {
		return os.Environ()
	}
	return slices.Clone(s.Env)
}

// Exec delegates process replacement to s.ExecFn when set, otherwise DefaultExec.
func (s *State) Exec(argv0 string, argv, envv []string) error {
	if s != nil && s.ExecFn != nil {
		return s.ExecFn(argv0, argv, envv)
	}
	return DefaultExec(argv0, argv, envv)
}

// EffectiveColorMode resolves the active color mode with NoColor taking precedence over ColorMode.
func (s *State) EffectiveColorMode() report.ColorMode {
	if s == nil {
		return report.ColorAuto
	}
	if s.NoColor {
		return report.ColorNever
	}
	if s.ColorMode != "" {
		return s.ColorMode
	}
	return report.ColorAuto
}

// UseColor reports whether ANSI styling should be emitted on w for this state.
func (s *State) UseColor(w io.Writer) bool {
	if s == nil {
		return report.UseColorMode(w, report.ColorAuto)
	}
	return report.UseColorModeWith(w, s.EffectiveColorMode(), s.Getenv)
}

// TimeoutOr returns s.Timeout when positive, otherwise fallback.
func (s *State) TimeoutOr(fallback time.Duration) time.Duration {
	if s != nil && s.Timeout > 0 {
		return s.Timeout
	}
	return fallback
}

// ResolveHome returns the effective home directory or fails closed if unset or empty.
func (s *State) ResolveHome() (string, error) {
	if s == nil {
		return fsx.ResolveHome("")
	}
	return fsx.ResolveHome(s.Home)
}

// RequireTools fails closed listing every missing executable in sorted order.
func (s *State) RequireTools(commands [][]string) error {
	if s == nil || s.Runner == nil {
		return errors.New("subprocess runner is not configured")
	}
	seen := make(map[string]struct{})
	var missing []string
	for _, cmd := range commands {
		if len(cmd) == 0 {
			continue
		}
		name := cmd[0]
		if _, done := seen[name]; done {
			continue
		}
		seen[name] = struct{}{}
		if _, ok := s.Runner.Which(name); !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return errors.New("required tools are missing: " + strings.Join(missing, ", ") + ", install them with mise and retry")
	}
	return nil
}
