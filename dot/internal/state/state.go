package state

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

type cachedProbe struct {
	res runner.CommandResult
	err error
}

// State carries lazy config loading, streams, subprocess execution, and per-invocation probe caching.
type State struct {
	ConfigArg string
	NoColor   bool
	Runner    runner.Runner
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	Home      string

	mu     sync.Mutex
	loaded bool
	cfg    config.LoadResult
	probes map[string]cachedProbe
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

// LoadResult lazily loads and caches dot.yaml metadata and validated configuration.
func (s *State) LoadResult() (config.LoadResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return s.cfg, nil
	}
	res, err := config.LoadInHome(s.ConfigArg, s.Home)
	if err != nil {
		return config.LoadResult{}, err
	}
	s.cfg = res
	s.loaded = true
	return s.cfg, nil
}

// Config lazily loads and returns the validated Config.
func (s *State) Config() (config.Config, error) {
	res, err := s.LoadResult()
	if err != nil {
		return config.Config{}, err
	}
	return res.Config, nil
}

// HomeDir returns the effective home directory for this invocation.
func (s *State) HomeDir() string {
	if s.Home != "" {
		return s.Home
	}
	h, _ := os.UserHomeDir()
	return h
}

// RunProbe caches readiness probe outcomes within one invocation; ClearProbes invalidates them.
func (s *State) RunProbe(ctx context.Context, key string, fn func(context.Context) (runner.CommandResult, error)) (runner.CommandResult, error) {
	s.mu.Lock()
	if s.probes != nil {
		if hit, ok := s.probes[key]; ok {
			s.mu.Unlock()
			return hit.res, hit.err
		}
	}
	s.mu.Unlock()

	res, err := fn(ctx)
	if errors.Is(err, context.Canceled) {
		return res, err
	}
	s.mu.Lock()
	if s.probes == nil {
		s.probes = make(map[string]cachedProbe)
	}
	s.probes[key] = cachedProbe{res: res, err: err}
	s.mu.Unlock()
	return res, err
}

// ClearProbes discards cached readiness probe outcomes after an authentication change.
func (s *State) ClearProbes() {
	s.mu.Lock()
	clear(s.probes)
	s.mu.Unlock()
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
		return errs.New(errs.CodeMissingTool, "required tools are missing: "+strings.Join(missing, ", ")+"; install them with mise and retry")
	}
	return nil
}
