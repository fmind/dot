// Package gws provides isolated gws subprocess helpers and Workspace CLI tools.
package gws

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runctx"
	"github.com/fmind/dot/dot/internal/runner"
)

var mimeOverrides = map[string]string{
	".csv":  "text/csv",
	".gz":   "application/gzip",
	".htm":  "text/html",
	".html": "text/html",
	".md":   "text/markdown",
	".pdf":  "application/pdf",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// GuessMIME returns the media type for filename using common Office/doc overrides before stdlib mime lookup.
func GuessMIME(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if m, ok := mimeOverrides[ext]; ok {
		return m
	}
	if m := mime.TypeByExtension(ext); m != "" {
		if media, _, err := mime.ParseMediaType(m); err == nil && media != "" {
			return media
		}
		return m
	}
	return "application/octet-stream"
}

// ErrInvalidUTF8 reports non-UTF-8 input passed to ReadBoundedUTF8.
var ErrInvalidUTF8 = errors.New("input is not valid UTF-8")

// ReadBoundedUTF8 reads a bounded UTF-8 payload from stdin ("-") or a non-symlink regular file.
func ReadBoundedUTF8(stdin io.Reader, source string, maxBytes int, tooLargeMsg string) ([]byte, error) {
	data, err := readBoundedSource(stdin, source, maxBytes, tooLargeMsg)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, ErrInvalidUTF8
	}
	return data, nil
}

func readBoundedSource(stdin io.Reader, source string, maxBytes int, tooLargeMsg string) ([]byte, error) {
	if source == "-" {
		data, err := io.ReadAll(io.LimitReader(stdin, int64(maxBytes+1)))
		if err != nil {
			return nil, fmt.Errorf("unreadable input file %s: %w", source, err)
		}
		if len(data) > maxBytes {
			return nil, errors.New(tooLargeMsg)
		}
		return data, nil
	}
	data, err := fsx.ReadRegularSafe(source, "input file", int64(maxBytes))
	if err == nil {
		return data, nil
	}
	if errors.Is(err, fsx.ErrTooLarge) {
		return nil, errors.New(tooLargeMsg)
	}
	if errors.Is(err, fsx.ErrSymlink) {
		return nil, err
	}
	return nil, fmt.Errorf("unreadable input file %s: %w", source, err)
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

// OpenSession creates an isolated gws session and resolves scoped env vars, closing the session on error.
func OpenSession(ctx context.Context, state *runctx.State, prefix string) (*Session, map[string]string, error) {
	sess, err := NewSession(prefix)
	if err != nil {
		return nil, nil, err
	}
	home, _ := state.ResolveHome()
	sessEnv, err := sess.ResolveEnvWith(ctx, state.Runner, home, state.Timeout)
	if err != nil {
		sess.Close()
		return nil, nil, err
	}
	return sess, sessEnv, nil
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

type miseEnvProbe struct {
	EnvFile  any `toml:"env_file"`
	Settings struct {
		EnvFile any `toml:"env_file"`
	} `toml:"settings"`
	Underscore any `toml:"_"`
	Env        any `toml:"env"`
}

func envMentionsWorkspace(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if k == "_" || strings.HasPrefix(k, "GOOGLE_WORKSPACE_CLI_") {
				return true
			}
			if envMentionsWorkspace(val) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, envMentionsWorkspace)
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
	var doc miseEnvProbe
	if err := toml.Unmarshal(data, &doc); err != nil {
		// Fail closed to `mise env --json` so Tera templates or invalid TOML are never skipped.
		return true, nil
	}
	return doc.EnvFile != nil || doc.Settings.EnvFile != nil || doc.Underscore != nil || envMentionsWorkspace(doc.Env), nil
}

func hasWorkspaceMiseConfig(callerDir, home string) (bool, error) {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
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

// ResolveEnv resolves project-scoped GOOGLE_WORKSPACE_CLI_* env vars from local mise configs
// before gws executes inside the isolated temp session directory.
func (s *Session) ResolveEnv(ctx context.Context, r runner.Runner) (map[string]string, error) {
	return s.ResolveEnvWith(ctx, r, "", miseEnvTimeout)
}

// ResolveEnvWith resolves project-scoped GOOGLE_WORKSPACE_CLI_* env vars using explicit home and timeout overrides.
func (s *Session) ResolveEnvWith(ctx context.Context, r runner.Runner, home string, timeout time.Duration) (map[string]string, error) {
	if s == nil || s.CallerDir == "" {
		return map[string]string{}, nil
	}
	needsMise, err := hasWorkspaceMiseConfig(s.CallerDir, home)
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
	if timeout <= 0 {
		timeout = miseEnvTimeout
	}
	res, err := r.Run(ctx, []string{miseBin, "env", "--json"}, runner.RunOptions{
		Dir:     s.CallerDir,
		Timeout: timeout,
		Check:   false,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve workspace env via mise: %w", err)
	}
	if res.ReturnCode != 0 {
		detail := res.Diagnostic(200)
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
		if !strings.HasPrefix(k, "GOOGLE_WORKSPACE_CLI_") {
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

func redactJSONValue(raw jsontext.Value) string {
	return truncateRunes(runner.RedactText(strings.TrimSpace(string(raw))), 300)
}

type jsonErrorEnvelope struct {
	Error jsontext.Value `json:"error"`
}

func findTrailingJSONObject(text string) (jsontext.Value, bool) {
	for pos := range len(text) {
		if (pos != 0 && text[pos-1] != '\n') || text[pos] != '{' {
			continue
		}
		dec := jsontext.NewDecoder(strings.NewReader(text[pos:]))
		var raw jsontext.Value
		if err := json.UnmarshalDecode(dec, &raw); err != nil || raw.Kind() != '{' {
			// Fail closed on the first line-leading `{` so truncated envelopes never parse an inner object.
			break
		}
		if strings.TrimSpace(text[pos+int(dec.InputOffset()):]) == "" {
			return raw, true
		}
		break
	}
	return nil, false
}

// ParseJSONRaw extracts the trailing JSON object from gws stdout and rejects API error objects.
func ParseJSONRaw(raw, label string) (jsontext.Value, error) {
	text := strings.TrimSpace(raw)
	if obj, ok := findTrailingJSONObject(text); ok {
		var env jsonErrorEnvelope
		if err := json.Unmarshal(obj, &env); err == nil && len(env.Error) > 0 && env.Error.Kind() != 'n' {
			return nil, fmt.Errorf("%s: Google API error: %s", label, redactJSONValue(env.Error))
		}
		return obj, nil
	}
	return nil, fmt.Errorf("%s: expected valid JSON object on stdout, got: %s", label, runner.DiagnosticTail(text, 200))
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
	var env jsonErrorEnvelope
	if err := json.Unmarshal(obj, &env); err != nil || len(env.Error) == 0 || env.Error.Kind() == 'n' {
		return ""
	}
	return redactJSONValue(env.Error)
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
	rawCombined := jsontext.Value(strings.TrimSpace(combined))
	if rawCombined.IsValid() {
		if rawCombined.Kind() == '{' {
			var env jsonErrorEnvelope
			if err := json.Unmarshal(rawCombined, &env); err == nil && len(env.Error) > 0 && env.Error.Kind() != 'n' {
				return combined, redactJSONValue(env.Error)
			}
		}
		return combined, redactJSONValue(rawCombined)
	}
	return combined, runner.DiagnosticTail(combined, 300)
}

// RunOptions configures one isolated gws invocation.
type RunOptions struct {
	Dir            string
	Env            map[string]string
	Context        string
	Timeout        time.Duration
	RetryTransient bool
}

// RunRaw executes `gws` with `--format json` in opts.Dir and returns the validated trailing JSON object.
func RunRaw(ctx context.Context, r runner.Runner, args []string, opts RunOptions) (jsontext.Value, error) {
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
			return ParseJSONRaw(res.Stdout, label)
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

// RunJSON executes `gws` with `--format json` and unmarshals the trailing JSON object into T.
func RunJSON[T any](ctx context.Context, r runner.Runner, args []string, opts RunOptions) (T, error) {
	var zero T
	raw, err := RunRaw(ctx, r, args, opts)
	if err != nil {
		return zero, err
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		label := opts.Context
		if label == "" {
			n := min(len(args), 3)
			label = "gws " + strings.Join(args[:n], " ")
		}
		return zero, fmt.Errorf("%s: unexpected JSON shape: %w", label, err)
	}
	return out, nil
}
