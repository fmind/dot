package app

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

// State carries lazy config loading, streams, and subprocess execution.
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

// ResolveHome returns the effective home directory or fails closed if unset or empty.
func (s *State) ResolveHome() (string, error) {
	return fsx.ResolveHome(s.Home)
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
