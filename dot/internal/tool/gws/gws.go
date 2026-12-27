// Package gws provides isolated gws subprocess helpers and Workspace CLI tools.
package gws

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

// RedactText masks PEM keys, credential headers, bearer/basic tokens, URL credentials, and OAuth token fields.
func RedactText(text string) string {
	return runner.RedactText(text)
}

// Session owns a temporary directory containing an empty 0600 .env sentinel so gws never reads project .env files.
type Session struct {
	Dir       string
	CallerDir string
	Root      *os.Root
}

// NewSession creates an isolated gws working directory containing a 0600 .env sentinel.
func NewSession(prefix string) (*Session, error) {
	callerDir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("resolve working directory: %w", err)
	}
	dir, err := os.MkdirTemp("", prefix+"*")
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	f, err := root.OpenFile(".env", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = root.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	_ = f.Close()
	return &Session{Dir: dir, CallerDir: callerDir, Root: root}, nil
}

const (
	maxMiseConfigBytes = 1 << 20
	miseEnvTimeout     = 15 * time.Second
)

func readTomlEntries(dir string, match func(string) bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if match(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
}

func isMiseTOML(name string) bool {
	return (strings.HasPrefix(name, "mise.") || strings.HasPrefix(name, ".mise.")) && strings.HasSuffix(name, ".toml")
}

func isConfigTOML(name string) bool {
	return strings.HasPrefix(name, "config") && strings.HasSuffix(name, ".toml")
}

func isTOML(name string) bool {
	return strings.HasSuffix(name, ".toml")
}

func miseConfigFilesInDir(dir, cleanMiseCfg string) ([]string, error) {
	files, err := readTomlEntries(dir, isMiseTOML)
	if err != nil {
		return nil, err
	}
	cfgFiles, cerr := readTomlEntries(filepath.Join(dir, ".config"), func(name string) bool {
		return strings.HasPrefix(name, "mise.") && strings.HasSuffix(name, ".toml")
	})
	if cerr != nil {
		return nil, cerr
	}
	files = append(files, cfgFiles...)
	for _, sub := range []string{".mise", "mise", filepath.Join(".config", "mise")} {
		subDir := filepath.Join(dir, sub)
		if cleanMiseCfg != "" && fsx.EvalReal(subDir) == cleanMiseCfg {
			continue
		}
		subFiles, serr := readTomlEntries(subDir, isConfigTOML)
		if serr != nil {
			return nil, serr
		}
		confFiles, cerr := readTomlEntries(filepath.Join(subDir, "conf.d"), isTOML)
		if cerr != nil {
			return nil, cerr
		}
		files = append(files, subFiles...)
		files = append(files, confFiles...)
	}
	return files, nil
}

func hasEnvDirective(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case map[string]any: //allow:dynamic-map generic gws CLI JSON output parser and env scanner
		if _, ok := x["file"]; ok {
			return true
		}
		_, ok := x["source"]
		return ok
	case []any:
		return slices.ContainsFunc(x, hasEnvDirective)
	default:
		return true
	}
}

func envMapMentionsWorkspace(m map[string]any) bool { //allow:dynamic-map generic gws CLI JSON output parser and env scanner
	for k, v := range m {
		if strings.HasPrefix(k, "GOOGLE_WORKSPACE_CLI_") || k == "BRAIN_GWS_READONLY" {
			return true
		}
		if k == "_" && hasEnvDirective(v) {
			return true
		}
	}
	return false
}

func tomlMentionsWorkspaceEnv(doc map[string]any) bool { //allow:dynamic-map generic gws CLI JSON output parser and env scanner
	if _, ok := doc["env_file"]; ok {
		return true
	}
	if settings, ok := doc["settings"].(map[string]any); ok { //allow:dynamic-map generic gws CLI JSON output parser and env scanner
		if _, has := settings["env_file"]; has {
			return true
		}
	}
	if hasEnvDirective(doc["_"]) {
		return true
	}
	switch env := doc["env"].(type) {
	case map[string]any: //allow:dynamic-map generic gws CLI JSON output parser and env scanner
		return envMapMentionsWorkspace(env)
	case []any:
		for _, item := range env {
			if m, ok := item.(map[string]any); ok && envMapMentionsWorkspace(m) { //allow:dynamic-map generic gws CLI JSON output parser and env scanner
				return true
			}
		}
	}
	return false
}

func fileMentionsWorkspaceEnv(path string) (bool, error) {
	f, err := fsx.OpenRegularNoFollow(path, "mise config")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxMiseConfigBytes+1))
	if err != nil {
		return false, err
	}
	if len(data) > maxMiseConfigBytes {
		return false, fmt.Errorf("mise config exceeds 1 MiB: %s", path)
	}
	var doc map[string]any //allow:dynamic-map generic gws CLI JSON output parser and env scanner
	if err := toml.Unmarshal(data, &doc); err != nil {
		// Fail closed to `mise env --json` so Tera templates or invalid TOML are never skipped.
		return true, nil
	}
	return tomlMentionsWorkspaceEnv(doc), nil
}

func hasWorkspaceMiseConfig(callerDir string) (bool, error) {
	home, _ := os.UserHomeDir()
	cleanHome := ""
	cleanMiseCfg := ""
	if home != "" {
		cleanHome = fsx.EvalReal(home)
		cleanMiseCfg = fsx.EvalReal(filepath.Join(home, ".config", "mise"))
	}
	dir := filepath.Clean(callerDir)
	for {
		realDir := fsx.EvalReal(dir)
		if cleanHome != "" && (realDir == cleanHome || realDir == cleanMiseCfg || strings.HasPrefix(realDir, cleanMiseCfg+string(filepath.Separator))) {
			return false, nil
		}
		files, err := miseConfigFilesInDir(dir, cleanMiseCfg)
		if err != nil {
			return false, err
		}
		for _, f := range files {
			hit, err := fileMentionsWorkspaceEnv(f)
			if err != nil {
				return false, err
			}
			if hit {
				return true, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

// ResolveEnv resolves project-scoped Workspace env vars from local mise configs
// before gws executes inside the isolated temp session directory.
func (s *Session) ResolveEnv(ctx context.Context, r runner.Runner) (map[string]string, error) {
	if s == nil || s.CallerDir == "" {
		return map[string]string{}, nil
	}
	needsMise, err := hasWorkspaceMiseConfig(s.CallerDir)
	if err != nil {
		return nil, err
	}
	if !needsMise {
		return map[string]string{}, nil
	}
	miseBin, ok := r.Which("mise")
	if !ok {
		return nil, errors.New("workspace mise config found, but `mise` is not on PATH")
	}
	res, err := r.Run(ctx, []string{miseBin, "env", "--json"}, runner.RunOptions{
		Dir:     s.CallerDir,
		Timeout: miseEnvTimeout,
		Check:   false,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve workspace env via mise: %w", err)
	}
	if res.ReturnCode != 0 {
		detail := runner.DiagnosticLine(res.Stderr, 200)
		if detail == "" {
			detail = runner.DiagnosticLine(res.Stdout, 200)
		}
		if detail == "" {
			detail = fmt.Sprintf("exit code %d", res.ReturnCode)
		}
		return nil, fmt.Errorf("resolve workspace env via mise failed: %s", detail)
	}
	var parsed map[string]string
	if err := json.Unmarshal([]byte(res.Stdout), &parsed); err != nil {
		return nil, fmt.Errorf("invalid JSON from `mise env --json`: %w", err)
	}
	var out map[string]string
	for k, v := range parsed {
		if !strings.HasPrefix(k, "GOOGLE_WORKSPACE_CLI_") && k != "BRAIN_GWS_READONLY" {
			continue
		}
		if _, set := os.LookupEnv(k); set {
			continue
		}
		if out == nil {
			out = make(map[string]string)
		}
		out[k] = v
	}
	return out, nil
}

// Close removes the isolated session directory and its staged contents.
func (s *Session) Close() {
	if s == nil {
		return
	}
	if s.Root != nil {
		_ = s.Root.Close()
		s.Root = nil
	}
	if s.Dir != "" {
		_ = os.RemoveAll(s.Dir)
	}
}

func truncateRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit])
}

func marshalRedacted(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return truncateRunes(RedactText(fmt.Sprintf("%v", v)), 300)
	}
	return truncateRunes(RedactText(string(b)), 300)
}

func findTrailingJSONObject(text string) (map[string]any, bool) { //allow:dynamic-map generic gws CLI JSON output parser and env scanner
	for pos := range len(text) {
		if (pos != 0 && text[pos-1] != '\n') || text[pos] != '{' {
			continue
		}
		dec := jsontext.NewDecoder(strings.NewReader(text[pos:]))
		var obj map[string]any //allow:dynamic-map generic gws CLI JSON output parser and env scanner
		if err := json.UnmarshalDecode(dec, &obj); err != nil {
			// Fail closed on the first line-leading `{` so truncated envelopes never parse an inner object.
			break
		}
		if strings.TrimSpace(text[pos+int(dec.InputOffset()):]) == "" && obj != nil {
			return obj, true
		}
		break
	}
	return nil, false
}

// ParseJSON extracts the trailing JSON object from gws stdout and rejects API error objects.
func ParseJSON(raw, label string) (map[string]any, error) { //allow:dynamic-map generic gws CLI JSON output parser and env scanner
	text := strings.TrimSpace(raw)
	if obj, ok := findTrailingJSONObject(text); ok {
		if apiErr, hasErr := obj["error"]; hasErr {
			return nil, fmt.Errorf("%s: Google API error: %s", label, marshalRedacted(apiErr))
		}
		return obj, nil
	}
	return nil, fmt.Errorf("%s: expected valid JSON object on stdout, got: %s", label, truncateRunes(RedactText(text), 200))
}

func extractJSONError(raw string) string {
	stripped := strings.TrimSpace(raw)
	if stripped == "" {
		return ""
	}
	obj, ok := findTrailingJSONObject(stripped)
	if !ok {
		return ""
	}
	apiErr, hasErr := obj["error"]
	if !hasErr {
		return ""
	}
	return marshalRedacted(apiErr)
}

func summarizeGWSError(stderr, stdout string, rc int) (combined, summary string) {
	var parts []string
	if s := strings.TrimSpace(stderr); s != "" {
		parts = append(parts, s)
	}
	if s := strings.TrimSpace(stdout); s != "" {
		parts = append(parts, s)
	}
	combined = strings.Join(parts, "\n")
	if combined == "" {
		return "", fmt.Sprintf("exit code %d", rc)
	}
	for _, cand := range []string{stdout, stderr} {
		if msg := extractJSONError(cand); msg != "" {
			return combined, msg
		}
	}
	var parsed any
	if err := json.Unmarshal([]byte(combined), &parsed); err == nil {
		payload := parsed
		if m, ok := parsed.(map[string]any); ok { //allow:dynamic-map generic gws CLI JSON output parser and env scanner
			if inner, has := m["error"]; has {
				payload = inner
			}
		}
		return combined, marshalRedacted(payload)
	}
	var collapsed []string
	for line := range strings.SplitSeq(combined, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			collapsed = append(collapsed, s)
		}
	}
	return combined, truncateRunes(RedactText(strings.Join(collapsed, " ")), 300)
}

// RunOptions configures one isolated gws invocation.
type RunOptions struct {
	Dir            string
	Env            map[string]string
	Context        string
	Timeout        time.Duration
	RetryTransient bool
}

// Run executes `gws` with `--format json` in opts.Dir and parses its JSON response.
func Run(ctx context.Context, r runner.Runner, args []string, opts RunOptions) (map[string]any, error) { //allow:dynamic-map generic gws CLI JSON output parser and env scanner
	gwsBin, ok := r.Which("gws")
	if !ok {
		return nil, errors.New("`gws` not found on PATH; install github:googleworkspace/cli and run `dot login workspace`")
	}
	label := opts.Context
	if label == "" {
		n := min(len(args), 3)
		label = "gws " + strings.Join(args[:n], " ")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	hasFormat := slices.ContainsFunc(args, func(a string) bool {
		return a == "--format" || strings.HasPrefix(a, "--format=")
	})
	cmd := make([]string, 0, len(args)+3)
	cmd = append(cmd, gwsBin)
	cmd = append(cmd, args...)
	if !hasFormat {
		cmd = append(cmd, "--format", "json")
	}
	attempts := 1
	if opts.RetryTransient {
		attempts = 2
	}
	var lastMsg string
	for attempt := range attempts {
		res, err := r.Run(ctx, cmd, runner.RunOptions{Dir: opts.Dir, Env: opts.Env, Timeout: timeout, Check: false})
		if err != nil {
			_, isTimeout := errors.AsType[*errs.TimeoutError](err)
			if isTimeout || errors.Is(err, context.DeadlineExceeded) {
				return nil, fmt.Errorf("%s timed out after %d s; check its state before rerunning: %w", label, int(timeout.Seconds()), err)
			}
			return nil, fmt.Errorf("%s failed: %w", label, err)
		}
		if res.ReturnCode == 0 {
			return ParseJSON(res.Stdout, label)
		}
		rawErr, msg := summarizeGWSError(res.Stderr, res.Stdout, res.ReturnCode)
		lastMsg = msg
		if attempt == 0 && opts.RetryTransient && strings.Contains(rawErr, "HTTP request failed") {
			select {
			case <-time.After(time.Second):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		}
		break
	}
	return nil, fmt.Errorf("%s failed: %s", label, lastMsg)
}
