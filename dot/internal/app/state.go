// Package app holds shared CLI runtime state, streams, signal handling, and lazy dot.yaml loading.
package app

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const sourceProbeTimeout = 10 * time.Second

// State carries runtime streams, color settings, timeouts, home directory,
// injectable environment, exec hook, subprocess runner, and lazy dot.yaml loading.
type State struct {
	NoColor        bool
	ColorMode      report.ColorMode
	Timeout        time.Duration
	Runner         runner.Runner
	Stdin          io.Reader
	Stdout         io.Writer
	Stderr         io.Writer
	Home           string
	Env            []string
	ExecFn         func(argv0 string, argv, envv []string) error
	ConfigArg      string
	ConfigExplicit bool

	mu     sync.Mutex
	loaded bool
	cfg    config.LoadResult
}

// DefaultExec restores default signal dispositions and replaces the current process via syscall.Exec.
func DefaultExec(argv0 string, argv, envv []string) error {
	signal.Reset(syscall.SIGPIPE, os.Interrupt, syscall.SIGTERM)
	return syscall.Exec(argv0, argv, envv) //nolint:gosec // G204: intentional exec of resolved target binary
}

// New returns a State wired to the provided streams and OSRunner.
func New(configArg string, noColor bool, stdin io.Reader, stdout, stderr io.Writer) *State {
	home, _ := os.UserHomeDir()
	return &State{
		NoColor:   noColor,
		Runner:    runner.NewOSRunner(),
		Stdin:     stdin,
		Stdout:    stdout,
		Stderr:    stderr,
		Home:      home,
		ConfigArg: configArg,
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

// SourceNotFoundError builds a not-found error with a hint pointing to --source .. when invoked under go -C dot.
func SourceNotFoundError(msg, source string, valid func(string) bool) error {
	hint := "Pass --source <dir> pointing to the fmind/dot repository root."
	abs := source
	if resolved, err := filepath.Abs(source); err == nil {
		abs = resolved
	}
	if filepath.Base(abs) == "dot" && valid != nil && valid(filepath.Dir(abs)) {
		hint = "Pass --source .. when running with go -C dot."
	}
	return errs.NewNotFound(msg, hint)
}

// LoadResult lazily loads and caches a cloned copy of dot.yaml metadata and validated configuration.
func (s *State) LoadResult() (config.LoadResult, error) {
	if s == nil {
		return config.LoadResult{}, errs.NewNotFound("runtime state is not initialized", "")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return config.LoadResult{}, err
	}
	return s.cfg.Clone(), nil
}

// Config lazily loads and returns a cloned copy of the validated Config.
func (s *State) Config() (config.Config, error) {
	if s == nil {
		return config.Config{}, errs.NewNotFound("runtime state is not initialized", "")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return config.Config{}, err
	}
	return s.cfg.Config.Clone(), nil
}

// ProbeChezmoiSource resolves the chezmoi source via CHEZMOI_SOURCE_DIR or `chezmoi source-path`.
func (s *State) ProbeChezmoiSource(ctx context.Context, valid func(string) bool) (src string, hasChezmoi bool, err error) {
	home, err := s.ResolveHome()
	if err != nil {
		return "", false, err
	}
	if raw := strings.TrimSpace(s.Getenv("CHEZMOI_SOURCE_DIR")); raw != "" {
		abs, aerr := filepath.Abs(fsx.ExpandPath(raw, home))
		if aerr != nil {
			return "", true, aerr
		}
		return fsx.EvalReal(abs), true, nil
	}
	if s.Runner == nil {
		return "", false, nil
	}
	if _, ok := s.Runner.Which("chezmoi"); !ok {
		return "", false, nil
	}
	res, err := s.Runner.Run(ctx, []string{"chezmoi", "source-path"}, runner.RunOptions{Timeout: s.TimeoutOr(sourceProbeTimeout), Check: false})
	if cerr := runner.CanceledErr(ctx, err); cerr != nil {
		return "", true, cerr
	}
	if err != nil || res.ReturnCode != 0 {
		return "", true, nil //nolint:nilerr // report unresolved source when chezmoi probe fails
	}
	cand := strings.TrimSpace(res.Stdout)
	if cand == "" || strings.Contains(cand, "\n") || (valid != nil && !valid(cand)) {
		return "", true, nil
	}
	return fsx.EvalReal(cand), true, nil
}

func (s *State) loadLocked() error {
	if s.loaded {
		return nil
	}
	res, err := config.LoadInHome(s.ConfigArg, s.Home)
	if err != nil {
		return err
	}
	s.cfg = res
	s.loaded = true
	return nil
}
