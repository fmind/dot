// Package app holds shared CLI runtime state with lazy dot.yaml configuration loading.
package app

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runctx"
	"github.com/fmind/dot/dot/internal/runner"
)

const sourceProbeTimeout = 10 * time.Second

// State carries config-free runtime state plus lazy dot.yaml config loading.
type State struct {
	runctx.State

	ConfigArg      string
	ConfigExplicit bool

	mu     sync.Mutex
	loaded bool
	cfg    config.LoadResult
}

// New returns a State wired to standard streams and OSRunner.
func New(configArg string, noColor bool, stdin io.Reader, stdout, stderr io.Writer) *State {
	return &State{
		State:     *runctx.New(noColor, stdin, stdout, stderr),
		ConfigArg: configArg,
	}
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

// ProbeChezmoiSource resolves the chezmoi source via CHEZMOI_SOURCE_DIR or `chezmoi source-path` without a static fallback.
// It returns hasChezmoi=false only when CHEZMOI_SOURCE_DIR is unset and `chezmoi` is not on PATH.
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

// ResolveChezmoiSource resolves the chezmoi source checkout via explicit flag, CHEZMOI_SOURCE_DIR,
// `chezmoi source-path` (when valid accepts it), or ~/.local/share/chezmoi.
func (s *State) ResolveChezmoiSource(ctx context.Context, explicit string, valid func(string) bool) (string, error) {
	home, err := s.ResolveHome()
	if err != nil {
		return "", err
	}
	if raw := strings.TrimSpace(explicit); raw != "" {
		abs, err := filepath.Abs(fsx.ExpandPath(raw, home))
		if err != nil {
			return "", err
		}
		return fsx.EvalReal(abs), nil
	}
	if cand, _, err := s.ProbeChezmoiSource(ctx, valid); err != nil {
		return "", err
	} else if cand != "" {
		return cand, nil
	}
	return fsx.EvalReal(filepath.Join(home, ".local", "share", "chezmoi")), nil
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
