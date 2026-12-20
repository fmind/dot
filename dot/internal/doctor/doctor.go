package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/auth"
	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot doctor --json`.
const Schema = "dot.diagnostics/v1"

const (
	giB              = 1024 * 1024 * 1024
	diskFailGiB      = 10
	diskWarnGiB      = 20
	memoryFailGiB    = 1
	probeConcurrency = 4
	probeTimeout     = 45 * time.Second
	signingPrivKey   = "~/.ssh/id_ed25519_signing"
	signingPubKey    = "~/.ssh/id_ed25519_signing.pub"
	dotSecretsDir    = "~/.config/dot/secrets"  // #nosec G101 -- directory path, not a credential
	sonarSecretsDir  = "~/.sonar/sonarqube-cli" // #nosec G101 -- directory path, not a credential
	sharedPersona    = "~/.agents/AGENTS.md"
	sharedSkills     = "~/.agents/skills"
)

var (
	optionalSecrets = []string{"~/.private.fish", "~/.pi/agent/auth.json", "~/.pi/agent/mcp-auth.json"}
	agentHosts      = map[string][2]string{
		"agy":     {"~/.gemini/GEMINI.md", "~/.gemini/config/skills"},
		"copilot": {"~/.copilot/copilot-instructions.md", ""},
		"pi":      {"~/.pi/agent/AGENTS.md", ""},
	}
	agentReviewers = map[string][2]string{
		"agy":     {"~/.gemini/config/agents", "fmind-review-*.md"},
		"copilot": {"~/.copilot/agents", "fmind-review-*.agent.md"},
		"pi":      {"~/.pi/agent/agents", "fmind-review-*.md"},
	}
	gwsSecretSuffixes = map[string]struct{}{".enc": {}, ".json": {}, ".key": {}, ".pem": {}}
	gwsSecretKeywords = []string{"cred", "key", "secret", "token"}
)

// Options configures `dot doctor`.
type Options struct {
	Fix      bool
	Deep     bool
	Headroom bool
	AsJSON   bool
	Quiet    bool
}

// CheckResult represents one workstation health check outcome.
type CheckResult struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Condition string `json:"condition,omitempty"`
	Path      string `json:"path,omitempty"`
	Details   string `json:"details,omitempty"`
	Group     string `json:"group,omitempty"`
}

func inspectSecret(home, label string, fix bool) CheckResult {
	p := config.ExpandPath(label, home)
	info, err := os.Lstat(p) // #nosec G703 -- inspects configured local secret paths
	if err != nil {
		if os.IsNotExist(err) {
			return CheckResult{Name: label, Status: "warn", Details: "MISSING"}
		}
		return CheckResult{Name: label, Status: "fail", Details: "unable to inspect file"}
	}
	if !info.Mode().IsRegular() {
		return CheckResult{Name: label, Status: "fail", Details: "not a regular file"}
	}
	if !isOwned(info) {
		return CheckResult{Name: label, Status: "fail", Details: "not owned by current user"}
	}
	cur := info.Mode().Perm()
	if cur&^0o600 == 0 {
		return CheckResult{Name: label, Status: "pass", Details: fmt.Sprintf("secure (permissions: %04o)", cur)}
	}
	if !fix {
		return CheckResult{Name: label, Status: "fail", Details: fmt.Sprintf("INSECURE permissions: %04o (expected 0600)", cur)}
	}
	if msg := fsx.RepairRegularFile(p, cur, 0o600); msg != "" {
		if msg == "repair failed" {
			return CheckResult{Name: label, Status: "fail", Details: fmt.Sprintf("INSECURE permissions: %04o (repair failed; expected 0600)", cur)}
		}
		return CheckResult{Name: label, Status: "fail", Details: msg}
	}
	return CheckResult{Name: label, Status: "pass", Details: "repaired (permissions: 0600)"}
}

func isOwned(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && uint64(st.Uid) == uint64(os.Getuid()) // #nosec G115 -- uid is non-negative
}

func isGWSSecretFile(name string) bool {
	low := strings.ToLower(name)
	if _, ok := gwsSecretSuffixes[filepath.Ext(low)]; ok {
		return true
	}
	for _, kw := range gwsSecretKeywords {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func inspectSecretDir(home, label, overridePath string, fix bool, match func(string) bool, skipDirs bool) CheckResult {
	target := overridePath
	if target == "" {
		target = config.ExpandPath(label, home)
	}
	dirFD, dirSt, err := fsx.OpenOwnedDir(target)
	if err != nil {
		switch {
		case errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ELOOP):
			return CheckResult{Name: label, Status: "fail", Details: "not a directory"}
		case strings.Contains(err.Error(), fsx.ErrOwnership.Error()):
			return CheckResult{Name: label, Status: "fail", Details: "not owned by current user"}
		default:
			return CheckResult{Name: label, Status: "fail", Details: "unable to inspect directory"}
		}
	}
	defer func() { _ = unix.Close(dirFD) }()

	repaired := false
	var failures []string
	dirMode := os.FileMode(dirSt.Mode & 0o777)
	if dirMode&^0o700 != 0 {
		if !fix {
			failures = append(failures, fmt.Sprintf("INSECURE permissions: %04o (expected 0700)", dirMode))
		} else if err := unix.Fchmod(dirFD, 0o700); err != nil {
			failures = append(failures, fmt.Sprintf("INSECURE permissions: %04o (repair failed; expected 0700)", dirMode))
		} else {
			repaired = true
		}
	}
	names, rerr := fsx.ReadDirNamesFD(dirFD, target)
	if rerr != nil {
		failures = append(failures, "unable to list directory")
	} else {
		slices.Sort(names)
		for _, name := range names {
			if !match(name) {
				continue
			}
			var st unix.Stat_t
			if err := unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
				failures = append(failures, "unable to inspect "+name)
				continue
			}
			if skipDirs && st.Mode&unix.S_IFMT == unix.S_IFDIR {
				continue
			}
			if st.Mode&unix.S_IFMT != unix.S_IFREG {
				failures = append(failures, name+": not a regular file")
				continue
			}
			if uint64(st.Uid) != uint64(os.Getuid()) { // #nosec G115 -- uid is non-negative
				failures = append(failures, name+": not owned by current user")
				continue
			}
			cur := os.FileMode(st.Mode & 0o777)
			if cur&^0o600 == 0 {
				continue
			}
			if !fix {
				failures = append(failures, fmt.Sprintf("%s: INSECURE permissions: %04o (expected 0600)", name, cur))
				continue
			}
			if msg := fsx.RepairFileInDir(dirFD, name, cur, 0o600); msg != "" {
				failures = append(failures, fmt.Sprintf("%s: INSECURE permissions: %04o (%s; expected 0600)", name, cur, msg))
				continue
			}
			repaired = true
		}
	}
	if len(failures) > 0 {
		return CheckResult{Name: label, Status: "fail", Details: strings.Join(failures, "; ")}
	}
	if repaired {
		return CheckResult{Name: label, Status: "pass", Details: "repaired (permissions: 0700/0600)"}
	}
	return CheckResult{Name: label, Status: "pass", Details: fmt.Sprintf("secure (permissions: %04o)", dirMode)}
}

func lexists(p string) bool {
	_, err := os.Lstat(p) // #nosec G703 -- checks local config/secret path existence
	return err == nil
}

func secretResults(home string, fix bool) []CheckResult {
	results := []CheckResult{inspectSecret(home, signingPrivKey, fix)}
	if info, err := os.Stat(config.ExpandPath(signingPrivKey, home)); err == nil && info.Mode().IsRegular() && !lexists(config.ExpandPath(signingPubKey, home)) {
		results = append(results, CheckResult{Name: signingPubKey, Status: "warn", Details: "MISSING"})
	}
	for _, sec := range optionalSecrets {
		if lexists(config.ExpandPath(sec, home)) {
			results = append(results, inspectSecret(home, sec, fix))
		}
	}
	dotSec := config.ExpandPath(dotSecretsDir, home)
	if lexists(dotSec) {
		results = append(results, inspectSecretDir(home, dotSecretsDir, dotSec, fix, func(string) bool { return true }, false))
	}
	sonarDir := config.ExpandPath(sonarSecretsDir, home)
	if lexists(sonarDir) {
		results = append(results, inspectSecretDir(home, sonarSecretsDir, sonarDir, fix, func(n string) bool { return n == "tokens.json" }, false))
	}
	if customEnv := os.Getenv("SONARQUBE_CLI_KEYCHAIN_FILE"); customEnv != "" {
		defSonar := filepath.Clean(filepath.Join(sonarDir, "tokens.json"))
		customSonar := filepath.Clean(config.ExpandPath(customEnv, home))
		if customSonar != defSonar && lexists(customSonar) {
			results = append(results, inspectSecret(home, report.DisplayPath(customSonar), fix))
		}
	}
	cfgDir := config.ExpandPath("~/.config", home)
	seen := make(map[string]struct{})
	if entries, err := os.ReadDir(cfgDir); err == nil {
		for _, e := range entries {
			if e.Name() == "gws" || strings.HasPrefix(e.Name(), "gws-") {
				full := filepath.Join(cfgDir, e.Name())
				seen[filepath.Clean(full)] = struct{}{}
				results = append(results, inspectSecretDir(home, "~/.config/"+e.Name(), full, fix, isGWSSecretFile, true))
			}
		}
	}
	if os.Getenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR") != "" {
		custom := filepath.Clean(config.EnvPath("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", filepath.Join(cfgDir, "gws")))
		if _, dup := seen[custom]; !dup && lexists(custom) {
			results = append(results, inspectSecretDir(home, report.DisplayPath(custom), custom, fix, isGWSSecretFile, true))
		}
	}
	return results
}

func probeCmd(ctx context.Context, s *state.State, args []string, timeout time.Duration) (runner.CommandResult, string) {
	res, err := s.Runner.Run(ctx, args, runner.RunOptions{Timeout: timeout, Check: false})
	if err != nil {
		if _, isTimeout := errors.AsType[*errs.TimeoutError](err); isTimeout {
			return res, fmt.Sprintf("timed out (%gs)", timeout.Seconds())
		}
		return res, "failed"
	}
	return res, ""
}

// ParseMiseBinPaths joins absolute directories from `mise bin-paths` using OS path list separator.
func ParseMiseBinPaths(stdout string) string {
	var dirs []string
	for line := range strings.SplitSeq(stdout, "\n") {
		d := strings.TrimSpace(line)
		if d == "" {
			continue
		}
		if !filepath.IsAbs(d) {
			return ""
		}
		dirs = append(dirs, d)
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

func lookIn(tool, pathList string) (string, bool) {
	for dir := range strings.SplitSeq(pathList, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, tool)
		if info, err := os.Stat(cand); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return cand, true
		}
	}
	return "", false
}

func toolResults(ctx context.Context, s *state.State, deep bool) []CheckResult {
	var miseBin, misePath string
	if deep {
		if p, ok := s.Runner.Which("mise"); ok {
			miseBin = p
			res, errMsg := probeCmd(ctx, s, []string{p, "bin-paths"}, 15*time.Second)
			if errMsg == "" && res.ReturnCode == 0 {
				misePath = ParseMiseBinPaths(res.Stdout)
			}
		}
	}
	check := func(c context.Context, tool string) (CheckResult, error) {
		p, ok := s.Runner.Which(tool)
		if !ok {
			return CheckResult{Name: tool, Status: "fail", Details: "command not found", Condition: "missing"}, nil
		}
		if deep && tool != "mise" && miseBin != "" && misePath != "" {
			rp, _ := filepath.EvalSymlinks(p)
			rm, _ := filepath.EvalSymlinks(miseBin)
			if rp != "" && rp == rm {
				if direct, found := lookIn(tool, misePath); found {
					p = direct
				}
			}
		}
		if !deep {
			return CheckResult{Name: tool, Status: "pass", Details: "installed", Path: p, Condition: "healthy"}, nil
		}
		res, errMsg := probeCmd(c, s, []string{p, "--version"}, probeTimeout)
		if errMsg != "" {
			return CheckResult{Name: tool, Status: "fail", Details: "capability probe " + errMsg, Path: p, Condition: "broken"}, nil
		}
		if res.ReturnCode == 0 {
			return CheckResult{Name: tool, Status: "pass", Details: "capability probe passed", Path: p, Condition: "healthy"}, nil
		}
		detail := runner.DiagnosticLine(res.Stderr, 160)
		if detail == "" {
			detail = runner.DiagnosticLine(res.Stdout, 160)
		}
		suffix := fmt.Sprintf(" (exit %d)", res.ReturnCode)
		if detail != "" {
			suffix = fmt.Sprintf(" (exit %d: %s)", res.ReturnCode, detail)
		}
		return CheckResult{Name: tool, Status: "fail", Details: "capability probe failed" + suffix, Path: p, Condition: "broken"}, nil
	}
	if !deep {
		out := make([]CheckResult, len(policy.DoctorTools))
		for i, tool := range policy.DoctorTools {
			out[i], _ = check(ctx, tool)
		}
		return out
	}
	out, _ := runner.RunParallel(ctx, probeConcurrency, policy.DoctorTools, check)
	return out
}

func authResults(ctx context.Context, s *state.State) []CheckResult {
	cfg, err := s.Config()
	if err != nil {
		return []CheckResult{{Name: "authentication", Status: "fail", Details: err.Error(), Condition: "broken"}}
	}
	type spec struct {
		label   string
		tool    string
		enabled bool
		fn      func(context.Context) (bool, *CheckResult, error)
	}
	specs := []spec{
		{
			label: "gh", tool: "gh", enabled: slices.Contains(cfg.Auth.Login, "github"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				entry, err := auth.GitHubStatus(c, s)
				if err != nil {
					return false, nil, err
				}
				ready, err := auth.GitHubReady(entry, true, nil)
				if err != nil || !ready {
					return false, nil, err
				}
				if !auth.GitHubTokenPlaintext(entry) {
					return true, nil, nil
				}
				if auth.GitHubPlaintextHeadlessOK(entry) {
					return true, &CheckResult{Name: "gh", Status: "pass", Details: "authenticated (headless 0600 hosts.yml)", Condition: "healthy"}, nil
				}
				return true, &CheckResult{Name: "gh", Status: "warn", Details: "authenticated; token in plaintext hosts.yml: unlock the system keyring, then run gh auth logout and dot login github", Condition: "insecure"}, nil
			},
		},
		{
			label: "gcloud", tool: "gcloud", enabled: slices.Contains(cfg.Auth.Login, "gcp"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				ok, err := auth.GcloudReady(c, s, auth.GcloudCLITokenCmd())
				return ok, nil, err
			},
		},
		{
			label: "gcloud-adc", tool: "gcloud", enabled: slices.Contains(cfg.Auth.Login, "gcp"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				ok, err := auth.ADCReady(c, s)
				return ok, nil, err
			},
		},
		{
			label: "gws", tool: "gws", enabled: slices.Contains(cfg.Auth.Login, "workspace"),
			fn: func(c context.Context) (bool, *CheckResult, error) {
				ok, err := auth.WorkspaceReady(c, s, nil)
				return ok, nil, err
			},
		},
	}
	res, _ := runner.RunParallel(ctx, probeConcurrency, specs, func(c context.Context, sp spec) (CheckResult, error) {
		if !sp.enabled {
			return CheckResult{Name: sp.label, Status: "skip", Details: "not configured in auth.login", Condition: "skipped"}, nil
		}
		toolPath, ok := s.Runner.Which(sp.tool)
		if !ok {
			return CheckResult{Name: sp.label, Status: "skip", Details: sp.tool + " not installed", Condition: "skipped"}, nil
		}
		ready, custom, err := sp.fn(c)
		if err != nil {
			if _, isTimeout := errors.AsType[*errs.TimeoutError](err); isTimeout {
				return CheckResult{Name: sp.label, Status: "fail", Details: "auth check timed out; state unknown", Path: toolPath, Condition: "broken"}, nil
			}
			return CheckResult{Name: sp.label, Status: "fail", Details: fmt.Sprintf("auth check failed (%v)", err), Path: toolPath, Condition: "broken"}, nil
		}
		if custom != nil {
			custom.Path = toolPath
			return *custom, nil
		}
		if ready {
			return CheckResult{Name: sp.label, Status: "pass", Details: "authenticated", Path: toolPath, Condition: "healthy"}, nil
		}
		return CheckResult{Name: sp.label, Status: "fail", Details: "NOT authenticated", Path: toolPath, Condition: "unauthenticated"}, nil
	})
	return res
}

func dockerResults(ctx context.Context, s *state.State) []CheckResult {
	p, ok := s.Runner.Which("docker")
	if !ok {
		return []CheckResult{{Name: "docker", Status: "skip", Details: "not installed (optional)", Condition: "skipped"}}
	}
	res, errMsg := probeCmd(ctx, s, []string{"docker", "info"}, probeTimeout)
	if errMsg != "" {
		return []CheckResult{{Name: "docker", Status: "fail", Details: "service probe " + errMsg, Path: p, Condition: "broken"}}
	}
	if res.ReturnCode == 0 {
		return []CheckResult{{Name: "docker", Status: "pass", Details: "running", Path: p, Condition: "healthy"}}
	}
	return []CheckResult{{Name: "docker", Status: "warn", Details: "not running", Path: p, Condition: "stopped"}}
}

func checkBinaryFreshness(name, binPath, sourceDotDir, sourceVersion, sourceDigest string) CheckResult {
	if _, err := os.Stat(binPath); err != nil {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary is missing; run mise run deploy", Path: binPath, Condition: "stale"}
	}
	ver, dig, isGo, err := buildinfo.ReadBinaryMeta(binPath)
	if err != nil {
		return CheckResult{Name: name, Status: "fail", Details: "could not verify installed Go binary", Path: binPath, Condition: "broken"}
	}
	if !isGo {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary is not a Go build; run mise run deploy", Path: binPath, Condition: "stale"}
	}
	if ver == "dev" || ver == "" {
		return CheckResult{Name: name, Status: "skip", Details: "running from a source checkout; check the deployed " + name + " instead", Path: binPath, Condition: "skipped"}
	}
	if sourceDigest != "" && dig != "" {
		if dig != sourceDigest {
			return CheckResult{Name: name, Status: "fail", Details: "STALE: installed binary differs from source; run mise run deploy", Path: binPath, Condition: "stale"}
		}
		return CheckResult{Name: name, Status: "pass", Details: "installed Go binary matches source", Path: binPath, Condition: "healthy"}
	}
	if sourceVersion != "" && ver != sourceVersion {
		return CheckResult{Name: name, Status: "fail", Details: "STALE: installed version differs from source", Path: binPath, Condition: "stale"}
	}
	if sourceDotDir != "" && dig == "" {
		return CheckResult{Name: name, Status: "pass", Details: "installed release binary matches VERSION", Path: binPath, Condition: "healthy"}
	}
	return CheckResult{Name: name, Status: "pass", Details: "installed Go binary matches source", Path: binPath, Condition: "healthy"}
}

func installResults(ctx context.Context, s *state.State) []CheckResult {
	home := s.HomeDir()
	if _, ok := s.Runner.Which("chezmoi"); !ok {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "chezmoi not installed", Condition: "skipped"}}
	}
	srcRes, errMsg := probeCmd(ctx, s, []string{"chezmoi", "source-path"}, probeTimeout)
	src := ""
	if errMsg == "" && srcRes.ReturnCode == 0 {
		src = strings.TrimSpace(srcRes.Stdout)
	}
	if src == "" || strings.Contains(src, "\n") {
		return []CheckResult{{Name: "dot", Status: "warn", Details: "could not resolve chezmoi source", Condition: "unknown"}}
	}
	dotDir := filepath.Join(src, "dot")
	goMod := filepath.Join(dotDir, "go.mod")
	if info, err := os.Stat(goMod); err != nil || !info.Mode().IsRegular() {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "chezmoi source is not a Go dot checkout", Condition: "skipped"}}
	}
	var results []CheckResult
	if buildinfo.EffectiveVersion() == "dev" {
		results = append(results, CheckResult{Name: "dot", Status: "skip", Details: "running from a source checkout; check the deployed dot instead", Condition: "skipped"})
	} else {
		sourceVer := ""
		if vBytes, err := os.ReadFile(filepath.Join(dotDir, "VERSION")); err == nil { // #nosec G304 -- checkout VERSION file
			sourceVer = strings.TrimSpace(string(vBytes))
		}
		sourceDig, digErr := buildinfo.ComputeSourceDigest(dotDir)
		if digErr != nil {
			results = append(results, CheckResult{Name: "dot", Status: "fail", Details: "could not hash Go source tree", Condition: "broken"})
		} else {
			dotBin := filepath.Join(home, ".local", "bin", "dot")
			wsBin := filepath.Join(home, ".local", "bin", "with-secret")
			results = append(results, checkBinaryFreshness("dot", dotBin, dotDir, sourceVer, sourceDig))
			results = append(results, checkBinaryFreshness("with-secret", wsBin, dotDir, sourceVer, sourceDig))
		}
	}
	if czCfg := chezmoiConfigResult(ctx, s, home, src); czCfg != nil {
		results = append(results, *czCfg)
	}
	return results
}

func chezmoiConfigResult(ctx context.Context, s *state.State, home, source string) *CheckResult {
	if !lexists(filepath.Join(source, ".chezmoi.toml.tmpl")) {
		return nil
	}
	cfg := config.ExpandPath("~/.config/chezmoi/chezmoi.toml", home)
	info, err := os.Stat(cfg)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if _, ok := s.Runner.Which("git"); !ok {
		return nil
	}
	res, errMsg := probeCmd(ctx, s, []string{"git", "-C", source, "log", "-1", "--format=%ct", "--", ".chezmoi.toml.tmpl"}, probeTimeout)
	if errMsg != "" || res.ReturnCode != 0 {
		return nil
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(res.Stdout), 10, 64)
	if err != nil {
		return nil
	}
	if ts > info.ModTime().Unix() {
		return &CheckResult{Name: "chezmoi-config", Status: "warn", Details: "template updated since last init; run chezmoi init", Path: cfg, Condition: "stale"}
	}
	return &CheckResult{Name: "chezmoi-config", Status: "pass", Details: "up to date with .chezmoi.toml.tmpl", Path: cfg, Condition: "healthy"}
}

func sameFile(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func hasGlobMatch(dir, pattern string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if ok, _ := filepath.Match(pattern, e.Name()); ok {
			return true
		}
	}
	return false
}

func hasSkillDir(skillsDir string) bool {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if info, err := os.Stat(filepath.Join(skillsDir, e.Name(), "SKILL.md")); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func inspectAgent(home, name string) CheckResult {
	spec := agentHosts[name]
	shared := config.ExpandPath(sharedSkills, home)
	personaOK := sameFile(config.ExpandPath(spec[0], home), config.ExpandPath(sharedPersona, home))
	skillsTarget := spec[1]
	if skillsTarget == "" {
		skillsTarget = sharedSkills
	}
	skillsOK := sameFile(config.ExpandPath(skillsTarget, home), shared) && hasSkillDir(shared)
	var problems []string
	if !personaOK {
		problems = append(problems, "persona")
	}
	if !skillsOK {
		problems = append(problems, "skills")
	}
	if rev, ok := agentReviewers[name]; ok {
		if !hasGlobMatch(config.ExpandPath(rev[0], home), rev[1]) {
			problems = append(problems, "reviewers")
		}
	}
	if len(problems) > 0 {
		return CheckResult{Name: name, Status: "fail", Details: "discovery broken (" + strings.Join(problems, ",") + "); run chezmoi apply --force", Condition: "broken"}
	}
	return CheckResult{Name: name, Status: "pass", Details: "persona, skills, and reviewers configured", Condition: "healthy"}
}

func diskResults(home string) []CheckResult {
	cwd, _ := os.Getwd()
	candidates := []string{cwd, home, "/var/tmp"}
	if tmpdir := os.Getenv("TMPDIR"); tmpdir != "" {
		candidates = append(candidates, tmpdir)
	}
	seen := make(map[string]struct{})
	var devOrder []uint64
	members := make(map[uint64][]string)
	var results []CheckResult
	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		abs, err := filepath.Abs(cand)
		if err != nil {
			continue
		}
		resolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			results = append(results, CheckResult{Name: "disk", Status: "warn", Details: fmt.Sprintf("inaccessible path: %v", err), Path: cand})
			continue
		}
		if _, dup := seen[resolved]; dup {
			continue
		}
		info, err := os.Stat(resolved) // #nosec G703 -- read-only disk usage probe on resolved directory
		if err != nil || !info.IsDir() {
			continue
		}
		seen[resolved] = struct{}{}
		dev, free, err := diskFreeBytes(resolved)
		if err != nil {
			results = append(results, CheckResult{Name: "disk", Status: "warn", Details: fmt.Sprintf("disk usage unavailable: %v", err), Path: resolved})
			continue
		}
		if _, exists := members[dev]; !exists {
			devOrder = append(devOrder, dev)
			members[dev] = []string{resolved}
		} else {
			members[dev] = append(members[dev], resolved)
		}
		_ = free
	}
	for _, dev := range devOrder {
		paths := members[dev]
		_, free, err := diskFreeBytes(paths[0])
		if err != nil {
			results = append(results, CheckResult{Name: "disk", Status: "warn", Details: fmt.Sprintf("disk usage unavailable: %v", err), Path: strings.Join(paths, ", ")})
			continue
		}
		freeGiB := float64(free) / float64(giB)
		st := "pass"
		if freeGiB < diskFailGiB {
			st = "fail"
		} else if freeGiB < diskWarnGiB {
			st = "warn"
		}
		results = append(results, CheckResult{Name: "disk", Status: st, Details: fmt.Sprintf("%.1f GiB free", freeGiB), Path: strings.Join(paths, ", ")})
	}
	return results
}

func headroomResults(home string) []CheckResult {
	results := diskResults(home)
	avail, ok := availableMemoryBytes()
	if !ok {
		return append(results, CheckResult{Name: "memory", Status: "warn", Details: "available memory unknown on this platform"})
	}
	gibs := float64(avail) / float64(giB)
	st := "pass"
	if gibs < memoryFailGiB {
		st = "fail"
	}
	return append(results, CheckResult{Name: "memory", Status: st, Details: fmt.Sprintf("%.1f GiB available", gibs)})
}

func runDoctor(ctx context.Context, s *state.State, fix, deep bool) []CheckResult {
	home := s.HomeDir()
	remedy := "free disk space or verify with `dot doctor --headroom`"
	disk := diskResults(home)
	for i := range disk {
		if disk[i].Status != "pass" {
			disk[i].Details += "; " + remedy
		}
	}
	type task struct {
		group string
		fn    func(context.Context) []CheckResult
	}
	tasks := []task{
		{"docker", func(c context.Context) []CheckResult { return dockerResults(c, s) }},
		{"tools", func(c context.Context) []CheckResult { return toolResults(c, s, deep) }},
		{"install", func(c context.Context) []CheckResult { return installResults(c, s) }},
		{"agents", func(_ context.Context) []CheckResult {
			names := []string{"agy", "copilot", "pi"}
			out := make([]CheckResult, len(names))
			for i, n := range names {
				out[i] = inspectAgent(home, n)
			}
			return out
		}},
	}
	if deep {
		tasks = append([]task{{"auth", func(c context.Context) []CheckResult { return authResults(c, s) }}}, tasks...)
	}
	probedList, _ := runner.RunParallel(ctx, len(tasks), tasks, func(c context.Context, t task) ([]CheckResult, error) {
		return t.fn(c), nil
	})
	probed := make(map[string][]CheckResult, len(tasks))
	for i, t := range tasks {
		probed[t.group] = probedList[i]
	}
	authGroup := probed["auth"]
	if len(authGroup) == 0 {
		authGroup = []CheckResult{{Name: "authentication", Status: "skip", Details: "use --deep to probe providers"}}
	}
	ordered := []struct {
		group string
		items []CheckResult
	}{
		{"auth", authGroup},
		{"secrets", secretResults(home, fix)},
		{"docker", probed["docker"]},
		{"resources", disk},
		{"tools", probed["tools"]},
		{"install", probed["install"]},
		{"agents", probed["agents"]},
	}
	var out []CheckResult
	for _, sec := range ordered {
		for _, item := range sec.items {
			item.Group = sec.group
			out = append(out, item)
		}
	}
	return out
}

func filterAttention(results []CheckResult, quiet bool) []CheckResult {
	if !quiet {
		return results
	}
	out := make([]CheckResult, 0)
	for _, r := range results {
		if r.Status == "fail" || r.Status == "warn" {
			out = append(out, r)
		}
	}
	return out
}

func writeDiagnosticJSON(w io.Writer, scope string, checks []CheckResult) error {
	passed := true
	for _, c := range checks {
		if c.Status == "fail" {
			passed = false
			break
		}
	}
	if checks == nil {
		checks = []CheckResult{}
	}
	return report.WriteJSON(w, struct {
		Schema string        `json:"schema"`
		Scope  string        `json:"scope"`
		Passed bool          `json:"passed"`
		Checks []CheckResult `json:"checks"`
	}{
		Schema: Schema,
		Scope:  scope,
		Passed: passed,
		Checks: checks,
	})
}

func writeHeadroom(s *state.State, results []CheckResult, asJSON, quiet bool) error {
	shown := filterAttention(results, quiet)
	if asJSON {
		for i := range shown {
			shown[i].Group = "resources"
		}
		return writeDiagnosticJSON(s.Stdout, "headroom", shown)
	}
	verdict := "PASS"
	for _, st := range []string{"fail", "warn"} {
		if slices.ContainsFunc(results, func(r CheckResult) bool { return r.Status == st }) {
			verdict = strings.ToUpper(st)
			break
		}
	}
	parts := make([]string, 0, len(shown))
	for _, r := range shown {
		part := r.Name + " " + r.Details
		if r.Path != "" {
			part += " (" + r.Path + ")"
		}
		if r.Status != "pass" {
			part += " [" + r.Status + "]"
		}
		parts = append(parts, part)
	}
	summary := fmt.Sprintf("%d passed", len(results))
	if len(parts) > 0 {
		summary = strings.Join(parts, "; ")
	}
	lim := ""
	if verdict != "PASS" {
		lim = fmt.Sprintf(" (limits: disk %d GiB, warn %d GiB; memory %d GiB)", diskFailGiB, diskWarnGiB, memoryFailGiB)
	}
	badge := report.Style(verdict, strings.ToLower(verdict), report.UseColor(s.Stdout, s.NoColor))
	_, err := fmt.Fprintf(s.Stdout, "%s headroom: %s%s\n", badge, summary, lim)
	return err
}

func writeWorkstationText(s *state.State, results []CheckResult, quiet bool) error {
	shown := filterAttention(results, quiet)
	if len(shown) > 0 {
		var rows [][]string
		passedTools := 0
		for _, item := range shown {
			if !quiet && item.Group == "tools" && item.Status == "pass" {
				passedTools++
				continue
			}
			detail := item.Details
			if item.Name == "disk" && item.Path != "" {
				detail = item.Details + " (" + item.Path + ")"
			}
			rows = append(rows, []string{item.Group, item.Name, strings.ToUpper(item.Status), detail})
		}
		if passedTools > 0 {
			insertAt := len(rows)
			for i, r := range rows {
				if r[0] == "install" || r[0] == "agents" {
					insertAt = i
					break
				}
			}
			summaryRow := []string{"tools", fmt.Sprintf("tools (%d)", passedTools), "PASS", "all checked tools ready"}
			rows = slices.Insert(rows, insertAt, summaryRow)
		}
		if err := report.WriteTable(s.Stdout, []string{"GROUP", "CHECK", "STATUS", "DETAILS"}, rows, report.TableOptions{
			NoColor: s.NoColor,
			Clip:    true,
			CellStyle: func(r, c int, cell string) string {
				switch c {
				case 0:
					return "dim"
				case 1:
					return "bold"
				case 2:
					return strings.ToLower(cell)
				default:
					if rows[r][2] == "SKIP" {
						return "dim"
					}
					return ""
				}
			},
		}); err != nil {
			return err
		}
	}
	if quiet {
		verdict := "PASS"
		for _, st := range []string{"fail", "warn"} {
			if slices.ContainsFunc(results, func(r CheckResult) bool { return r.Status == st }) {
				verdict = strings.ToUpper(st)
				break
			}
		}
		var parts []string
		for _, pair := range [][2]string{{"fail", "failed"}, {"warn", "warned"}, {"pass", "passed"}, {"skip", "skipped"}} {
			n := 0
			for _, r := range results {
				if r.Status == pair[0] {
					n++
				}
			}
			if n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", n, pair[1]))
			}
		}
		badge := report.Style(verdict, strings.ToLower(verdict), report.UseColor(s.Stdout, s.NoColor))
		_, err := fmt.Fprintf(s.Stdout, "%s doctor: %s\n", badge, strings.Join(parts, ", "))
		return err
	}
	return nil
}

// Run executes `dot doctor` and writes text or JSON output.
func Run(ctx context.Context, s *state.State, opts Options) error {
	var results []CheckResult
	if opts.Headroom {
		if opts.Fix || opts.Deep {
			return errs.NewUsage("--headroom cannot be combined with --fix or --deep")
		}
		results = headroomResults(s.HomeDir())
		if err := writeHeadroom(s, results, opts.AsJSON, opts.Quiet); err != nil {
			return err
		}
	} else {
		if _, err := s.Config(); err != nil {
			return err
		}
		cleanup := func() {}
		if opts.Deep && !opts.AsJSON {
			cleanup = report.StatusLine(s.Stderr, "Running workstation & auth diagnostics...", s.NoColor)
		}
		results = runDoctor(ctx, s, opts.Fix, opts.Deep)
		cleanup()
		if opts.AsJSON {
			if err := writeDiagnosticJSON(s.Stdout, "workstation", filterAttention(results, opts.Quiet)); err != nil {
				return err
			}
		} else if err := writeWorkstationText(s, results, opts.Quiet); err != nil {
			return err
		}
	}
	if slices.ContainsFunc(results, func(r CheckResult) bool { return r.Status == "fail" }) {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
