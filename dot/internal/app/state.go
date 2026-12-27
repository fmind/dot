// Package app holds shared CLI runtime state, lifecycle helpers, and signal handling.
package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

const sourceProbeTimeout = 10 * time.Second

// State carries lazy config loading, streams, and subprocess execution.
type State struct {
	ConfigArg      string
	ConfigExplicit bool
	NoColor        bool
	ColorMode      report.ColorMode
	Timeout        time.Duration
	Runner         runner.Runner
	Stdin          io.Reader
	Stdout         io.Writer
	Stderr         io.Writer
	Home           string

	mu     sync.Mutex
	loaded bool
	cfg    config.LoadResult
}

// New returns a State wired to standard streams and OSRunner.
func New(configArg string, noColor bool, stdin io.Reader, stdout, stderr io.Writer) *State {
	home, _ := os.UserHomeDir()
	return &State{
		ConfigArg: configArg,
		NoColor:   noColor,
		Runner:    runner.NewOSRunner(),
		Stdin:     stdin,
		Stdout:    stdout,
		Stderr:    stderr,
		Home:      home,
	}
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
	return report.UseColorMode(w, s.EffectiveColorMode())
}

// TimeoutOr returns s.Timeout when positive, otherwise fallback.
func (s *State) TimeoutOr(fallback time.Duration) time.Duration {
	if s != nil && s.Timeout > 0 {
		return s.Timeout
	}
	return fallback
}

// SourceNotFoundError builds a not-found error with a hint pointing to --source .. when invoked under go -C dot.
func SourceNotFoundError(msg, source string, valid func(string) bool) error {
	hint := "Pass --source <dir> pointing to the fmind/dot repository root."
	if filepath.Base(source) == "dot" && valid != nil && valid(filepath.Dir(source)) {
		hint = "Pass --source .. when running with go -C dot."
	}
	return errs.NewNotFound(msg, hint)
}

// LoadResult lazily loads and caches a cloned copy of dot.yaml metadata and validated configuration.
func (s *State) LoadResult() (config.LoadResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return s.cfg.Clone(), nil
	}
	res, err := config.LoadInHome(s.ConfigArg, s.Home)
	if err != nil {
		return config.LoadResult{}, err
	}
	s.cfg = res
	s.loaded = true
	return s.cfg.Clone(), nil
}

// Config lazily loads and returns a cloned copy of the validated Config.
func (s *State) Config() (config.Config, error) {
	res, err := s.LoadResult()
	if err != nil {
		return config.Config{}, err
	}
	return res.Config.Clone(), nil
}

// ResolveHome returns the effective home directory or fails closed if unset or empty.
func (s *State) ResolveHome() (string, error) {
	return fsx.ResolveHome(s.Home)
}

// ResolveChezmoiSource resolves the chezmoi source checkout via explicit flag, CHEZMOI_SOURCE_DIR,
// `chezmoi source-path` (when valid accepts it), or ~/.local/share/chezmoi.
func (s *State) ResolveChezmoiSource(ctx context.Context, explicit string, valid func(string) bool) (string, error) {
	home, err := s.ResolveHome()
	if err != nil {
		return "", err
	}
	raw := strings.TrimSpace(explicit)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("CHEZMOI_SOURCE_DIR"))
	}
	if raw != "" {
		abs, err := filepath.Abs(fsx.ExpandPath(raw, home))
		if err != nil {
			return "", err
		}
		return fsx.EvalReal(abs), nil
	}
	if cand, ok, err := s.probeChezmoiSourcePath(ctx, valid); err != nil {
		return "", err
	} else if ok {
		return cand, nil
	}
	return fsx.EvalReal(filepath.Join(home, ".local", "share", "chezmoi")), nil
}

// RequireTools fails closed listing every missing executable in sorted order.
func (s *State) RequireTools(commands [][]string) error {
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
		return errors.New("required tools are missing: " + strings.Join(missing, ", ") + "; install them with mise and retry")
	}
	return nil
}

func (s *State) probeChezmoiSourcePath(ctx context.Context, valid func(string) bool) (string, bool, error) {
	if s.Runner == nil {
		return "", false, nil
	}
	if _, ok := s.Runner.Which("chezmoi"); !ok {
		return "", false, nil
	}
	res, err := s.Runner.Run(ctx, []string{"chezmoi", "source-path"}, runner.RunOptions{Timeout: sourceProbeTimeout, Check: false})
	if cerr := runner.CanceledErr(ctx, err); cerr != nil {
		return "", false, cerr
	}
	if err != nil || res.ReturnCode != 0 {
		return "", false, nil //nolint:nilerr // fall back to default source dir when chezmoi probe fails
	}
	cand := strings.TrimSpace(res.Stdout)
	if cand == "" || strings.Contains(cand, "\n") || (valid != nil && !valid(cand)) {
		return "", false, nil
	}
	return fsx.EvalReal(cand), true, nil
}
