// Package app holds shared CLI runtime state, streams, signal handling, and dot.yaml loading.
package app

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

// State carries runtime streams, color settings, home directory,
// injectable environment, subprocess runner, and dot.yaml path.
type State struct {
	NoColor   bool
	Runner    runner.Runner
	Stdout    io.Writer
	Stderr    io.Writer
	Home      string
	Env       []string
	ConfigArg string
}

// New returns a State wired to the provided streams and OSRunner.
func New(configArg string, noColor bool, stdout, stderr io.Writer) *State {
	home, _ := os.UserHomeDir()
	return &State{
		NoColor:   noColor,
		Runner:    runner.NewOSRunner(),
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

// UseColor reports whether ANSI styling should be emitted on w for this state.
func (s *State) UseColor(w io.Writer) bool {
	if s == nil {
		return report.UseColor(w, false)
	}
	return report.UseColorWith(w, s.NoColor, s.Getenv)
}

// ResolveHome returns the effective home directory or fails closed if unset or empty.
func (s *State) ResolveHome() (string, error) {
	if s != nil && s.Home != "" {
		return s.Home, nil
	}
	resolved, err := os.UserHomeDir()
	if err != nil || resolved == "" {
		return "", errors.New("home directory is not set; set HOME before running this command")
	}
	return resolved, nil
}

// RequireTools fails closed listing every missing executable in sorted order.
func (s *State) RequireTools(names ...string) error {
	if s == nil || s.Runner == nil {
		return errors.New("subprocess runner is not configured")
	}
	seen := make(map[string]struct{}, len(names))
	var missing []string
	for _, name := range names {
		if name == "" {
			continue
		}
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

// LoadResult loads dot.yaml metadata and validated configuration.
func (s *State) LoadResult() (config.LoadResult, error) {
	if s == nil {
		return config.LoadResult{}, errs.NewNotFound("runtime state is not initialized", "")
	}
	return config.LoadInHome(s.ConfigArg, s.Home)
}

// Config loads and returns the validated Config.
func (s *State) Config() (config.Config, error) {
	res, err := s.LoadResult()
	if err != nil {
		return config.Config{}, err
	}
	return res.Config, nil
}
