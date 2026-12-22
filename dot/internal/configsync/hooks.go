package configsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	hookTimeout         = 60 * time.Second
	daemonRestartNotice = "systemd units reloaded; if the agy daemon drop-in changed, restart it: systemctl --user restart antigravity-cli-daemon.service\n"
)

var systemdUnits = []string{
	"antigravity-cli-daemon.service.d/path.conf",
	"antigravity-cli-daemon-update.timer",
	"antigravity-cli-daemon-update.service",
}

// Result records evaluating or applying one config spec, link, or refresh hook.
type Result struct {
	Spec   string `json:"spec"`
	Target string `json:"target"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Diff   string `json:"-"`
}

// HooksOptions configures SyncWorkstationHooks.
type HooksOptions struct {
	Source string
	Home   string
	OSName string
	Write  bool
	Env    map[string]string
	Stderr io.Writer
	Runner runner.Runner
}

func envMapFromOS() map[string]string {
	out := make(map[string]string)
	for _, entry := range os.Environ() {
		if k, v, ok := strings.Cut(entry, "="); ok {
			out[k] = v
		}
	}
	return out
}

func cacheRoot(home string, env map[string]string, isolated bool) string {
	if !isolated {
		if xdg := strings.TrimSpace(env["XDG_CACHE_HOME"]); filepath.IsAbs(xdg) {
			return xdg
		}
	}
	return filepath.Join(home, ".cache")
}

type hashInput struct {
	label string
	path  string
}

func hashInputs(files []hashInput, extra string) (string, error) {
	h := sha256.New()
	for _, f := range files {
		data, err := os.ReadFile(f.path)
		if err != nil {
			return "", err
		}
		h.Write([]byte(f.label))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
	}
	if extra != "" {
		h.Write([]byte(extra))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func stampMatches(stamp, expected string) bool {
	data, err := os.ReadFile(stamp)
	return err == nil && strings.TrimSpace(string(data)) == expected
}

func writeStamp(stamp, digest string) error {
	if err := os.MkdirAll(filepath.Dir(stamp), 0o755); err != nil { //nolint:gosec // G301: non-secret cache dir
		return err
	}
	return fsx.WriteAtomicFile(stamp, []byte(digest+"\n"), 0o644)
}

func runHookTool(ctx context.Context, r runner.Runner, cmd []string, env map[string]string, check bool) (runner.CommandResult, error) {
	res, err := r.Run(ctx, cmd, runner.RunOptions{Env: env, ExactEnv: true, Timeout: hookTimeout, Check: false})
	if err != nil {
		if _, isTimeout := errors.AsType[*errs.TimeoutError](err); isTimeout {
			return res, errs.New(errs.CodeTimeout, fmt.Sprintf("%s timed out after %.0fs", strings.Join(cmd, " "), hookTimeout.Seconds()))
		}
		return res, err
	}
	if check && res.ReturnCode != 0 {
		detail := runner.DiagnosticLine(res.Stderr, 160)
		if detail == "" {
			detail = runner.DiagnosticLine(res.Stdout, 160)
		}
		suffix := fmt.Sprintf(" (exit %d)", res.ReturnCode)
		if detail != "" {
			suffix = ": " + detail
		}
		return res, errs.New(errs.CodeRuntime, strings.Join(cmd, " ")+" failed"+suffix)
	}
	return res, nil
}

func isExecutable(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func resolveHookTool(r runner.Runner, name, home string, env map[string]string) (string, bool) {
	shim := filepath.Join(home, ".local", "share", "mise", "shims", name)
	if isExecutable(shim) {
		return shim, true
	}
	if p, ok := fsx.LookInPath(name, env["PATH"]); ok {
		return p, true
	}
	if _, hasCustomPath := env["PATH"]; !hasCustomPath {
		if p, ok := r.Which(name); ok {
			return p, true
		}
	}
	return "", false
}

func syncBatTheme(ctx context.Context, r runner.Runner, home string, env map[string]string, write bool) (*Result, error) {
	bat, ok := resolveHookTool(r, "bat", home, env)
	theme := filepath.Join(home, ".config", "bat", "themes", "fmind.tmTheme")
	if !ok {
		return nil, nil
	}
	if info, err := os.Stat(theme); err != nil || !info.Mode().IsRegular() {
		return nil, nil //nolint:nilerr // optional theme absent
	}
	cacheRes, err := runHookTool(ctx, r, []string{bat, "--cache-dir"}, env, true)
	if err != nil {
		return nil, err
	}
	cacheDir := strings.TrimSpace(cacheRes.Stdout)
	if cacheDir == "" || strings.ContainsAny(cacheDir, "\r\n") || !filepath.IsAbs(cacheDir) {
		return nil, errs.New(errs.CodeRuntime, "bat --cache-dir returned an invalid path")
	}
	verRes, err := runHookTool(ctx, r, []string{bat, "--version"}, env, true)
	if err != nil {
		return nil, err
	}
	stamp := filepath.Join(cacheDir, "fmind-theme.stamp")
	digest, err := hashInputs([]hashInput{{"fmind.tmTheme", theme}}, strings.TrimSpace(verRes.Stdout))
	if err != nil {
		return nil, err
	}
	if stampMatches(stamp, digest) {
		return &Result{Spec: "hook:bat-theme", Target: stamp, Status: "ok"}, nil
	}
	reason := "bat theme cache stale"
	if write {
		if _, err := runHookTool(ctx, r, []string{bat, "cache", "--build"}, env, true); err != nil {
			return nil, err
		}
		if err := writeStamp(stamp, digest); err != nil {
			return nil, err
		}
		reason = "rebuilt bat theme cache"
	}
	return &Result{Spec: "hook:bat-theme", Target: stamp, Status: "changed", Reason: reason, Diff: "# bat theme: rebuild\n"}, nil
}

func supagentOutputsPresent(home string, sources []string) bool {
	for _, p := range sources {
		name := filepath.Base(p)
		if strings.HasPrefix(name, "_") {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		checks := []string{
			filepath.Join(home, ".gemini", "config", "agents", name),
			filepath.Join(home, ".copilot", "agents", stem+".agent.md"),
			filepath.Join(home, ".pi", "agent", "agents", name),
		}
		for _, out := range checks {
			info, err := os.Stat(out)
			if err != nil || !info.Mode().IsRegular() {
				return false
			}
		}
	}
	return true
}

// StaleSupagents lists retired fmind-review-*.md files under ~/.agents/supagents, refusing symlinked directories.
func StaleSupagents(home string, sources []string) ([]string, error) {
	installedDir := filepath.Join(home, ".agents", "supagents")
	if err := fsx.RejectSymlinkPath(installedDir, home, "supagents directory"); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(installedDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	expected := make(map[string]struct{}, len(sources))
	for _, s := range sources {
		expected[filepath.Base(s)] = struct{}{}
	}
	var stale []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "fmind-review-") || !strings.HasSuffix(name, ".md") {
			continue
		}
		if _, keep := expected[name]; keep {
			continue
		}
		full := filepath.Join(installedDir, name)
		info, err := os.Lstat(full)
		if err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
			stale = append(stale, full)
		}
	}
	slices.Sort(stale)
	return stale, nil
}

func listSupagentSources(sourceDir string) []string {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil
	}
	var sources []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		full := filepath.Join(sourceDir, e.Name())
		if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
			sources = append(sources, full)
		}
	}
	slices.Sort(sources)
	return sources
}

func applySupagents(ctx context.Context, r runner.Runner, supBin, sourceDir, stamp, digest string, stale []string, env map[string]string) error {
	for _, p := range stale {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	if _, err := runHookTool(ctx, r, []string{supBin, "build", "--strict", "--global", "--source-dir", sourceDir}, env, true); err != nil {
		return err
	}
	if _, err := runHookTool(ctx, r, []string{supBin, "clean", "--global", "--no-input", "--source-dir", sourceDir}, env, true); err != nil {
		return err
	}
	return writeStamp(stamp, digest)
}

func syncSupagents(ctx context.Context, r runner.Runner, source, home, cacheDir string, env map[string]string, write bool) (*Result, error) {
	supBin, ok := resolveHookTool(r, "supagents", home, env)
	if !ok {
		return nil, nil
	}
	sourceDir := filepath.Join(source, "dot_agents", "supagents")
	sources := listSupagentSources(sourceDir)
	if len(sources) == 0 {
		return nil, nil
	}
	stale, err := StaleSupagents(home, sources)
	if err != nil {
		return nil, err
	}
	verRes, err := runHookTool(ctx, r, []string{supBin, "--version"}, env, true)
	if err != nil {
		return nil, err
	}
	stamp := filepath.Join(cacheDir, "supagents.stamp")
	inputs := make([]hashInput, len(sources))
	for i, p := range sources {
		inputs[i] = hashInput{filepath.Base(p), p}
	}
	digest, err := hashInputs(inputs, strings.TrimSpace(verRes.Stdout))
	if err != nil {
		return nil, err
	}
	if len(stale) == 0 && supagentOutputsPresent(home, sources) && stampMatches(stamp, digest) {
		return &Result{Spec: "hook:supagents", Target: stamp, Status: "ok"}, nil
	}
	if write {
		if err := applySupagents(ctx, r, supBin, sourceDir, stamp, digest, stale, env); err != nil {
			return nil, err
		}
	}
	reason := "supagents out of date"
	if write {
		reason = "compiled supagents"
	}
	diff := "# supagents: compile\n"
	if len(stale) > 0 {
		names := make([]string, len(stale))
		for i, p := range stale {
			names[i] = filepath.Base(p)
		}
		if write {
			reason = fmt.Sprintf("compiled supagents and pruned %d stale file(s)", len(stale))
		} else {
			reason = fmt.Sprintf("supagents out of date (%d stale file(s))", len(stale))
		}
		diff += "# supagents: prune " + strings.Join(names, ", ") + "\n"
	}
	return &Result{Spec: "hook:supagents", Target: stamp, Status: "changed", Reason: reason, Diff: diff}, nil
}

func applySystemdReload(ctx context.Context, r runner.Runner, systemctl, stamp, digest string, env map[string]string, stderr io.Writer) error {
	if _, err := runHookTool(ctx, r, []string{systemctl, "--user", "daemon-reload"}, env, true); err != nil {
		return err
	}
	if _, err := runHookTool(ctx, r, []string{systemctl, "--user", "start", "antigravity-cli-daemon-update.timer"}, env, true); err != nil {
		return err
	}
	active, err := runHookTool(ctx, r, []string{systemctl, "--user", "is-active", "--quiet", "antigravity-cli-daemon.service"}, env, false)
	if err != nil && (errors.Is(err, context.Canceled) || ctx.Err() != nil || errs.CodeOf(err) == errs.CodeTimeout) {
		return err
	}
	if err == nil && active.ReturnCode == 0 && stderr != nil {
		_, _ = io.WriteString(stderr, daemonRestartNotice)
	}
	return writeStamp(stamp, digest)
}

func syncSystemdUser(ctx context.Context, r runner.Runner, home, cacheDir string, env map[string]string, write bool, stderr io.Writer) (*Result, error) {
	systemctl, ok := fsx.LookInPath("systemctl", env["PATH"])
	if !ok {
		return nil, nil
	}
	unitDir := filepath.Join(home, ".config", "systemd", "user")
	var units []hashInput
	for _, rel := range systemdUnits {
		full := filepath.Join(unitDir, rel)
		if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
			units = append(units, hashInput{rel, full})
		}
	}
	if len(units) == 0 {
		return nil, nil
	}
	probeRes, err := runHookTool(ctx, r, []string{systemctl, "--user", "show-environment"}, env, false)
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil || errs.CodeOf(err) == errs.CodeTimeout {
			return nil, err
		}
		return nil, nil
	}
	if probeRes.ReturnCode != 0 {
		return nil, nil
	}
	stamp := filepath.Join(cacheDir, "systemd-user.stamp")
	digest, err := hashInputs(units, "")
	if err != nil {
		return nil, err
	}
	if stampMatches(stamp, digest) {
		return &Result{Spec: "hook:systemd-user", Target: stamp, Status: "ok"}, nil
	}
	reason := "systemd user units changed"
	if write {
		if err := applySystemdReload(ctx, r, systemctl, stamp, digest, env, stderr); err != nil {
			return nil, err
		}
		reason = "reloaded systemd user units"
	}
	return &Result{Spec: "hook:systemd-user", Target: stamp, Status: "changed", Reason: reason, Diff: "# systemd-user: daemon-reload\n"}, nil
}

// SyncWorkstationHooks runs stamped bat theme, supagents compile, and Linux systemd-user reload hooks via Runner.
func SyncWorkstationHooks(ctx context.Context, opts HooksOptions) ([]Result, error) {
	r := opts.Runner
	if r == nil {
		r = runner.NewOSRunner()
	}
	baseEnv := envMapFromOS()
	if opts.Env != nil {
		baseEnv = maps.Clone(opts.Env)
	}
	realHome, _ := os.UserHomeDir()
	realHomeResolved, err := filepath.EvalSymlinks(realHome)
	if err != nil {
		realHomeResolved = realHome
	}
	isolated := opts.Env == nil && opts.Home != realHomeResolved
	baseEnv["HOME"] = opts.Home
	cRoot := cacheRoot(opts.Home, baseEnv, isolated)
	if isolated {
		for _, k := range []string{
			"XDG_CACHE_HOME",
			"XDG_CONFIG_HOME",
			"XDG_DATA_HOME",
			"XDG_STATE_HOME",
			"XDG_RUNTIME_DIR",
			"DBUS_SESSION_BUS_ADDRESS",
		} {
			delete(baseEnv, k)
		}
	}
	cacheDir := filepath.Join(cRoot, "fmind-dot")
	errStream := opts.Stderr
	if errStream == nil {
		errStream = io.Discard
	}

	var out []Result
	if res, err := syncBatTheme(ctx, r, opts.Home, baseEnv, opts.Write); err != nil {
		return nil, err
	} else if res != nil {
		out = append(out, *res)
	}
	if res, err := syncSupagents(ctx, r, opts.Source, opts.Home, cacheDir, baseEnv, opts.Write); err != nil {
		return nil, err
	} else if res != nil {
		out = append(out, *res)
	}
	if opts.OSName == "linux" {
		if res, err := syncSystemdUser(ctx, r, opts.Home, cacheDir, baseEnv, opts.Write, errStream); err != nil {
			return nil, err
		} else if res != nil {
			out = append(out, *res)
		}
	}
	return out, nil
}
