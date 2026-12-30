// Package harness launches coding-agent harnesses with clean mise shims,
// deactivated repo env, restored global mise [env] defaults, and non-interactive defaults.
package harness

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/miseutil"
	"github.com/fmind/dot/dot/internal/runctx"
	"github.com/fmind/dot/dot/internal/runner"
)

const miseTimeout = 15 * time.Second

func normalizeState(st *runctx.State) *runctx.State {
	if st == nil {
		st = runctx.New(false, nil, nil, os.Stderr)
	}
	if st.Stderr == nil {
		st.Stderr = os.Stderr
	}
	if st.Runner == nil {
		st.Runner = runner.NewOSRunner()
	}
	return st
}

func parseEnvSlice(env []string) map[string]string {
	out := make(map[string]string, len(env))
	for _, entry := range env {
		if k, v, ok := strings.Cut(entry, "="); ok {
			out[k] = v
		}
	}
	return out
}

func formatEnvMap(env map[string]string) []string {
	keys := slices.Sorted(maps.Keys(env))
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k + "=" + env[k]
	}
	return out
}

func cloneEnvWith(base map[string]string, unset []string, pairs ...string) map[string]string {
	out := make(map[string]string, len(base)+len(pairs)/2)
	maps.Copy(out, base)
	for _, k := range unset {
		delete(out, k)
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		out[pairs[i]] = pairs[i+1]
	}
	return out
}

func trimDirSlash(p string) string {
	if p == "/" {
		return p
	}
	return strings.TrimRight(p, "/")
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isRegularOrLinkedFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isValidEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		c := name[i]
		isLetter := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

func isExcludedGlobalKey(name string) bool {
	switch name {
	case "", "_", "PWD", "SHLVL", "PATH", "MANPATH", "GOBIN", "GOROOT", "CLOUDSDK_ROOT_DIR":
		return true
	default:
		return strings.HasPrefix(name, "MISE_") ||
			strings.HasPrefix(name, "__MISE_") ||
			strings.HasPrefix(name, "GOOGLE_WORKSPACE_CLI_")
	}
}

func buildCleanPath(rawPath, miseData, shims string) string {
	realData := fsx.EvalRealAncestor(miseData)
	realShims := fsx.EvalRealAncestor(shims)
	installsPrefix := realData + "/installs/"
	installsDir := realData + "/installs"
	var out []string
	if isDir(shims) {
		out = append(out, shims)
	}
	for entry := range strings.SplitSeq(rawPath, string(os.PathListSeparator)) {
		if entry == "" {
			continue
		}
		norm := fsx.EvalRealAncestor(trimDirSlash(entry))
		if norm == realShims || norm == installsDir || strings.HasPrefix(norm, installsPrefix) {
			continue
		}
		out = append(out, entry)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func lookPathIn(pathEnv, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if strings.ContainsRune(name, '/') {
		if fsx.IsExecutableRegular(name) {
			return name, true
		}
		return "", false
	}
	return fsx.LookInPath(name, pathEnv)
}

func resolveMiseTarget(shimPath, target string) string {
	if filepath.IsAbs(target) {
		return target
	}
	return filepath.Clean(filepath.Join(filepath.Dir(shimPath), target))
}

func resolveMiseBin(cleanPath, shims, tool string) string {
	if found, ok := lookPathIn(cleanPath, "mise"); ok {
		return found
	}
	shimPath := filepath.Join(shims, tool)
	if info, err := os.Lstat(shimPath); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if target, rerr := os.Readlink(shimPath); rerr == nil {
			resolved := resolveMiseTarget(shimPath, target)
			if strings.HasSuffix(resolved, "/mise") && fsx.IsExecutableRegular(resolved) {
				return resolved
			}
		}
	}
	return ""
}

func consumeSingleQuoted(s string, i int, out *strings.Builder) int {
	i++ // skip opening '
	for i < len(s) && s[i] != '\'' {
		out.WriteByte(s[i])
		i++
	}
	if i < len(s) {
		i++ // skip closing '
	}
	return i
}

func consumeANSIEscape(s string, i int, out *strings.Builder) int {
	if i >= len(s) {
		return i
	}
	switch s[i] {
	case 'n':
		out.WriteByte('\n')
	case 'r':
		out.WriteByte('\r')
	case 't':
		out.WriteByte('\t')
	case 'x':
		if i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				out.WriteByte(byte(v))
				return i + 3
			}
		}
		out.WriteByte('x')
	default:
		out.WriteByte(s[i])
	}
	return i + 1
}

func consumeDollarSingleQuoted(s string, i int, out *strings.Builder) int {
	i += 2 // skip $'
	for i < len(s) && s[i] != '\'' {
		if s[i] == '\\' && i+1 < len(s) {
			i = consumeANSIEscape(s, i+1, out)
			continue
		}
		out.WriteByte(s[i])
		i++
	}
	if i < len(s) {
		i++ // skip closing '
	}
	return i
}

func consumeDoubleQuoted(s string, i int, out *strings.Builder) int {
	i++ // skip opening "
	for i < len(s) && s[i] != '"' {
		if s[i] == '\\' && i+1 < len(s) {
			next := s[i+1]
			if next == '\n' {
				i += 2
				continue
			}
			if next == '"' || next == '\\' || next == '$' || next == '`' {
				out.WriteByte(next)
				i += 2
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	if i < len(s) {
		i++ // skip closing "
	}
	return i
}

// parseShellWord parses one POSIX/Bash shell value starting at s[i] until an unquoted newline or semicolon.
func parseShellWord(s string, i int) (val string, next int) {
	var out strings.Builder
	for i < len(s) {
		ch := s[i]
		if ch == '\n' || ch == '\r' || ch == ';' {
			break
		}
		switch {
		case ch == '\'':
			i = consumeSingleQuoted(s, i, &out)
		case ch == '$' && i+1 < len(s) && s[i+1] == '\'':
			i = consumeDollarSingleQuoted(s, i, &out)
		case ch == '"':
			i = consumeDoubleQuoted(s, i, &out)
		case ch == '\\' && i+1 < len(s):
			if s[i+1] == '\n' {
				i += 2
				continue
			}
			out.WriteByte(s[i+1])
			i += 2
		default:
			out.WriteByte(ch)
			i++
		}
	}
	for i < len(s) && (s[i] == '\r' || s[i] == '\n' || s[i] == ';') {
		i++
	}
	return out.String(), i
}

func skipToNextLine(s string, i int) int {
	if nl := strings.IndexByte(s[i:], '\n'); nl >= 0 {
		return i + nl + 1
	}
	return len(s)
}

func skipToNextStmt(s string, i int) int {
	if idx := strings.IndexAny(s[i:], ";\n"); idx >= 0 {
		return i + idx + 1
	}
	return len(s)
}

func applyMiseUnset(env map[string]string, argStr string) {
	parsingFlags := true
	for tok := range strings.FieldsSeq(strings.TrimRight(argStr, "\r\n;")) {
		tok = strings.TrimSuffix(tok, ";")
		if parsingFlags {
			switch tok {
			case "-f":
				return
			case "-v":
				continue
			case "--":
				parsingFlags = false
				continue
			}
		}
		if isValidEnvName(tok) {
			delete(env, tok)
		}
	}
}

func applyMiseExport(env map[string]string, script string, i, lineEnd int) int {
	prefixLen := len("export ")
	eq := strings.IndexByte(script[i+prefixLen:lineEnd], '=')
	if eq <= 0 {
		return lineEnd
	}
	name := script[i+prefixLen : i+prefixLen+eq]
	if !isValidEnvName(name) {
		return lineEnd
	}
	val, next := parseShellWord(script, i+prefixLen+eq+1)
	env[name] = val
	return next
}

// applyMiseDeactivate applies only top-level (column-0) `unset VAR` and `export VAR=...` mutations
// from `MISE_SHELL=bash mise deactivate`, ignoring indented blocks and shell-hook teardown without eval.
func applyMiseDeactivate(env map[string]string, script string) {
	atLineStart := true
	for i := 0; i < len(script); {
		ch := script[i]
		if ch == '\r' || ch == '\n' {
			i++
			atLineStart = true
			continue
		}
		if atLineStart && (ch == ' ' || ch == '\t') {
			i = skipToNextLine(script, i)
			atLineStart = true
			continue
		}
		if ch == ' ' || ch == '\t' || ch == ';' {
			i++
			continue
		}
		lineEnd := skipToNextLine(script, i)
		switch rest := script[i:]; {
		case strings.HasPrefix(rest, "unset "):
			stmtEnd := skipToNextStmt(script, i)
			applyMiseUnset(env, script[i+len("unset "):stmtEnd])
			i = stmtEnd
			atLineStart = i > 0 && script[i-1] == '\n'
		case strings.HasPrefix(rest, "export "):
			i = applyMiseExport(env, script, i, lineEnd)
			atLineStart = i > 0 && script[i-1] == '\n'
		default:
			i = lineEnd
			atLineStart = true
		}
	}
}

func deactivateMise(ctx context.Context, envMap map[string]string, cleanPath, miseBin, tool string, st *runctx.State) error {
	if miseBin == "" {
		return &errs.ExitError{Code: 127, Message: tool + ": mise is required to deactivate mise environment"}
	}
	res, err := st.Runner.Run(ctx, []string{miseBin, "deactivate"}, runner.RunOptions{
		Env:      cloneEnvWith(envMap, nil, "PATH", cleanPath, "MISE_SHELL", "bash"),
		ExactEnv: true,
		Timeout:  miseTimeout,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return cerr
		}
		return fmt.Errorf("failed to deactivate mise environment: %w", err)
	}
	if res.ReturnCode != 0 {
		if detail := res.Diagnostic(160); detail != "" {
			return fmt.Errorf("failed to deactivate mise environment: %s", detail)
		}
		return errors.New("failed to deactivate mise environment")
	}
	applyMiseDeactivate(envMap, res.Stdout)
	return nil
}

func readMiseShimTarget(bin string) (string, bool) {
	info, err := os.Lstat(bin)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return "", false
	}
	target, err := os.Readlink(bin)
	if err != nil || (target != "mise" && !strings.HasSuffix(target, "/mise")) {
		return "", false
	}
	return target, true
}

func bypassMiseShim(ctx context.Context, envMap map[string]string, bin, cleanPath, shims, home, tool, cachedMiseBin string, st *runctx.State) (string, error) {
	realBinDir := fsx.EvalRealAncestor(filepath.Dir(bin))
	if realBinDir != fsx.EvalRealAncestor(shims) {
		return bin, nil
	}
	target, ok := readMiseShimTarget(bin)
	if !ok {
		return bin, nil
	}
	miseBin := cachedMiseBin
	if resolvedTarget := resolveMiseTarget(bin, target); (filepath.IsAbs(target) || target != "mise") && fsx.IsExecutableRegular(resolvedTarget) {
		miseBin = resolvedTarget
	}
	if miseBin == "" {
		return "", &errs.ExitError{Code: 127, Message: fmt.Sprintf("%s: mise is required to bypass shim %s", tool, bin)}
	}
	toolName := filepath.Base(bin)
	res, err := st.Runner.Run(ctx, []string{miseBin, "-C", home, "which", "--", toolName}, runner.RunOptions{
		Env:      cloneEnvWith(envMap, miseutil.ConfigUnsetEnv, "PATH", cleanPath),
		ExactEnv: true,
		Timeout:  miseTimeout,
	})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return "", cerr
		}
		return "", &errs.ExitError{Code: 127, Message: fmt.Sprintf("%s: failed to resolve mise shim: %v", tool, err)}
	}
	if res.ReturnCode != 0 {
		msg := tool + ": failed to resolve mise shim"
		if detail := res.Diagnostic(160); detail != "" {
			msg += ": " + detail
		}
		return "", &errs.ExitError{Code: 127, Message: msg}
	}
	resolved := strings.TrimSpace(res.Stdout)
	if resolved == "" || !fsx.IsExecutableRegular(resolved) {
		return "", &errs.ExitError{Code: 127, Message: fmt.Sprintf("%s: resolved binary is not executable: %s", tool, resolved)}
	}
	return resolved, nil
}

func loadGlobalMiseEnv(ctx context.Context, envMap map[string]string, cleanPath, home, xdgConfig, miseBin string, st *runctx.State) (map[string]string, error) {
	cfgDir := envMap["MISE_CONFIG_DIR"]
	if cfgDir == "" {
		cfgDir = filepath.Join(xdgConfig, "mise")
	}
	hasCfg := isRegularOrLinkedFile(filepath.Join(cfgDir, "config.toml")) ||
		isRegularOrLinkedFile(filepath.Join(home, ".config", "mise", "config.toml"))
	if !hasCfg || miseBin == "" {
		return map[string]string{}, nil
	}
	res, err := st.Runner.Run(ctx, []string{miseBin, "-C", home, "env", "--json"}, runner.RunOptions{
		Env:      cloneEnvWith(envMap, miseutil.ConfigUnsetEnv, "PATH", cleanPath),
		ExactEnv: true,
		Timeout:  miseTimeout,
	})
	if res.Stderr != "" {
		_, _ = io.WriteString(st.Stderr, res.Stderr)
	}
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		_, _ = io.WriteString(st.Stderr, "dot harness: warning: failed to load global mise env\n")
		return map[string]string{}, nil
	}
	if res.ReturnCode != 0 {
		_, _ = io.WriteString(st.Stderr, "dot harness: warning: failed to load global mise env\n")
		return map[string]string{}, nil
	}
	var globalEnv map[string]string
	if uerr := json.Unmarshal([]byte(res.Stdout), &globalEnv); uerr != nil {
		_, _ = io.WriteString(st.Stderr, "dot harness: warning: failed to parse global mise env\n")
		return map[string]string{}, nil //nolint:nilerr // warn and proceed when global mise env JSON is invalid
	}
	return globalEnv, nil
}

func mergeGlobalMiseEnv(envMap, globalEnv map[string]string) {
	for k, v := range globalEnv {
		if isExcludedGlobalKey(k) || !isValidEnvName(k) {
			continue
		}
		if _, exists := envMap[k]; !exists {
			envMap[k] = v
		}
	}
}

func applyHarnessDefaults(envMap map[string]string, cleanPath, xdgConfig, tool string) {
	envMap["PATH"] = cleanPath
	if envMap["DO_NOT_TRACK"] == "" {
		envMap["DO_NOT_TRACK"] = "1"
	}
	envMap["GIT_EDITOR"] = "false"
	envMap["GIT_TERMINAL_PROMPT"] = "0"
	envMap["GH_PROMPT_DISABLED"] = "1"
	envMap["CLOUDSDK_CORE_DISABLE_PROMPTS"] = "1"
	envMap["FNOX_NON_INTERACTIVE"] = "1"
	envMap["PAGER"] = "cat"
	envMap["GIT_PAGER"] = "cat"
	envMap["GH_PAGER"] = "cat"
	envMap["MANPAGER"] = "cat"
	envMap["AWS_PAGER"] = ""
	envMap["BAT_PAGING"] = "never"

	agentBat := filepath.Join(xdgConfig, "bat", "agent.conf")
	if isRegularOrLinkedFile(agentBat) {
		envMap["BAT_CONFIG_PATH"] = agentBat
	}

	switch filepath.Base(tool) {
	case "copilot":
		envMap["COPILOT_DISABLE_LOGIN_SHELL_ENV"] = "1"
		envMap["COPILOT_TELEMETRY_DISABLED"] = "true"
		if _, inZellij := envMap["ZELLIJ"]; inZellij {
			envMap["COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"] = "1"
		}
	case "pi":
		envMap["PI_SKIP_VERSION_CHECK"] = "1"
	}
}

// Run prepares an isolated harness environment and replaces the current process with tool.
func Run(ctx context.Context, tool string, args []string, st *runctx.State) error {
	if tool == "" {
		return errs.NewUsage("usage: dot harness TOOL [ARGS...]")
	}
	st = normalizeState(st)
	envMap := parseEnvSlice(st.Environ())

	home := st.Home
	if home == "" {
		home = envMap["HOME"]
	}
	if home == "" {
		resolved, err := fsx.ResolveHome("")
		if err != nil {
			return err
		}
		home = resolved
	}
	home = trimDirSlash(home)

	xdgConfig := trimDirSlash(envMap["XDG_CONFIG_HOME"])
	if xdgConfig == "" {
		xdgConfig = filepath.Join(home, ".config")
	}
	miseData := miseutil.DataDir(home, func(k string) string { return envMap[k] })
	shims := filepath.Join(miseData, "shims")

	cleanPath := buildCleanPath(envMap["PATH"], miseData, shims)
	miseBin := resolveMiseBin(cleanPath, shims, tool)
	if envMap["__MISE_DIFF"] != "" {
		if err := deactivateMise(ctx, envMap, cleanPath, miseBin, tool, st); err != nil {
			return err
		}
		cleanPath = buildCleanPath(envMap["PATH"], miseData, shims)
		if miseBin == "" {
			miseBin = resolveMiseBin(cleanPath, shims, tool)
		}
	}
	for _, k := range []string{
		"MISE_SHELL", "__MISE_DIFF", "__MISE_ORIG_PATH", "__MISE_SESSION",
		"__MISE_SHIM", "__MISE_ENV_CACHE_KEY", "__MISE_EXE", "__MISE_FLAGS",
	} {
		delete(envMap, k)
	}

	bin, ok := lookPathIn(cleanPath, tool)
	if !ok {
		return &errs.ExitError{Code: 127, Message: tool + ": command not found"}
	}
	var (
		resolvedBin string
		globalEnv   map[string]string
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var berr error
		resolvedBin, berr = bypassMiseShim(gctx, envMap, bin, cleanPath, shims, home, tool, miseBin, st)
		return berr
	})
	g.Go(func() error {
		var gerr error
		globalEnv, gerr = loadGlobalMiseEnv(gctx, envMap, cleanPath, home, xdgConfig, miseBin, st)
		return gerr
	})
	if err := g.Wait(); err != nil {
		return err
	}
	bin = resolvedBin
	mergeGlobalMiseEnv(envMap, globalEnv)
	applyHarnessDefaults(envMap, cleanPath, xdgConfig, tool)

	argv := append([]string{bin}, args...)
	if err := st.Exec(bin, argv, formatEnvMap(envMap)); err != nil {
		return fmt.Errorf("failed to execute %s: %w", tool, err)
	}
	return nil
}
