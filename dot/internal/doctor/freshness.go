package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

var dotSourcePathspecs = []string{
	"dot/go.mod",
	"dot/go.sum",
	":(glob)dot/**/*.go",
	":(exclude,glob)dot/**/*_test.go",
	":(exclude,glob)dot/internal/testkit/**",
	":(glob)dot/cmd/**/*.json",
	":(glob)dot/internal/**/*.json",
	":(exclude,glob)dot/**/testdata/**",
}

func formatProbeFailure(label, errMsg string, res runner.CommandResult) string {
	if errMsg != "" {
		return label + " " + errMsg
	}
	if detail := res.Diagnostic(160); detail != "" {
		return fmt.Sprintf("%s failed (exit %d: %s)", label, res.ReturnCode, detail)
	}
	return fmt.Sprintf("%s failed (exit %d)", label, res.ReturnCode)
}

func gitDiffDotSource(ctx context.Context, s *app.State, src string, args ...string) (changed bool, detail string, err error) {
	if _, ok := s.Runner.Which("git"); !ok {
		return false, "git not installed", nil
	}
	full := append(append([]string{"git", "-C", src}, args...), "--")
	full = append(full, dotSourcePathspecs...)
	res, errMsg, cerr := probeCmd(ctx, s, full, probeTimeoutFor(s))
	if cerr != nil {
		return false, "", cerr
	}
	if errMsg != "" {
		return false, formatProbeFailure("git "+args[0], errMsg, res), nil
	}
	if args[0] == "diff" {
		switch res.ReturnCode {
		case 0:
			return false, "", nil
		case 1:
			return true, "", nil
		default:
			return false, formatProbeFailure("git diff", "", res), nil
		}
	}
	if res.ReturnCode != 0 {
		return false, formatProbeFailure("git "+args[0], "", res), nil
	}
	return strings.TrimSpace(res.Stdout) != "", "", nil
}

func verifyDotTreeRef(ctx context.Context, s *app.State, binPath, src, ref, cleanMsg string) (CheckResult, error) {
	changed, detail, err := gitDiffDotSource(ctx, s, src, "diff", "--quiet", ref)
	if err != nil {
		return CheckResult{}, err
	}
	if detail != "" {
		return CheckResult{Name: "dot", Status: "fail", Details: "could not verify source tree against git ref: " + detail, Path: binPath, Condition: "broken"}, nil
	}
	if changed {
		return CheckResult{Name: "dot", Status: "fail", Details: "STALE: installed binary differs from source; run mise run deploy", Path: binPath, Condition: "stale"}, nil
	}
	untracked, detail, err := gitDiffDotSource(ctx, s, src, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return CheckResult{}, err
	}
	if detail != "" {
		return CheckResult{Name: "dot", Status: "fail", Details: "could not verify source tree against git ref: " + detail, Path: binPath, Condition: "broken"}, nil
	}
	if untracked {
		return CheckResult{Name: "dot", Status: "fail", Details: "STALE: installed binary differs from source; run mise run deploy", Path: binPath, Condition: "stale"}, nil
	}
	return CheckResult{Name: "dot", Status: "pass", Details: cleanMsg, Path: binPath, Condition: "healthy"}, nil
}

func checkDotBinaryFreshness(ctx context.Context, s *app.State, binPath, src string) (CheckResult, error) {
	if _, err := os.Stat(binPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CheckResult{Name: "dot", Status: "fail", Details: "STALE: installed binary is missing; run mise run deploy", Path: binPath, Condition: "stale"}, nil
		}
		return CheckResult{Name: "dot", Status: "fail", Details: "could not inspect installed binary: " + err.Error(), Path: binPath, Condition: "broken"}, nil
	}
	meta, err := buildinfo.ReadBinaryMeta(binPath)
	if err != nil {
		return CheckResult{Name: "dot", Status: "fail", Details: "could not verify installed Go binary", Path: binPath, Condition: "broken"}, nil //nolint:nilerr // report unreadable binary as a doctor check result
	}
	if !meta.IsGoBinary {
		return CheckResult{Name: "dot", Status: "fail", Details: "STALE: installed binary is not a Go build; run mise run deploy", Path: binPath, Condition: "stale"}, nil
	}
	if meta.VCSRevision != "" {
		if meta.VCSModified {
			changed, detail, cerr := gitDiffDotSource(ctx, s, src, "diff", "--quiet", meta.VCSRevision, "HEAD")
			if cerr != nil {
				return CheckResult{}, cerr
			}
			if detail != "" {
				return CheckResult{Name: "dot", Status: "fail", Details: "could not verify committed source drift: " + detail, Path: binPath, Condition: "broken"}, nil
			}
			if changed {
				return CheckResult{Name: "dot", Status: "fail", Details: "STALE: installed binary differs from committed source; run mise run deploy", Path: binPath, Condition: "stale"}, nil
			}
			return CheckResult{Name: "dot", Status: "warn", Details: "installed binary was built from uncommitted changes; commit and run mise run deploy to verify freshness", Path: binPath, Condition: "dirty"}, nil
		}
		return verifyDotTreeRef(ctx, s, binPath, src, meta.VCSRevision, "installed Go binary matches source")
	}
	ver := meta.ModuleVersion
	if ver == "" {
		res, errMsg, cerr := probeCmd(ctx, s, []string{binPath, "--version"}, probeTimeoutFor(s))
		if cerr != nil {
			return CheckResult{}, cerr
		}
		if errMsg != "" || res.ReturnCode != 0 {
			return CheckResult{Name: "dot", Status: "fail", Details: "could not verify installed Go binary: " + formatProbeFailure("version probe", errMsg, res), Path: binPath, Condition: "broken"}, nil
		}
		line, _, _ := strings.Cut(strings.TrimSpace(res.Stdout), "\n")
		if parsed, ok := strings.CutPrefix(strings.TrimSpace(line), "dot version "); ok && buildinfo.ValidVersion(parsed) {
			ver = parsed
		}
	}
	if ver == "" || ver == "dev" {
		return CheckResult{Name: "dot", Status: "fail", Details: "STALE: installed binary is missing build metadata; run mise run deploy", Path: binPath, Condition: "stale"}, nil
	}
	tagRes, tagErr, cerr := probeCmd(ctx, s, []string{"git", "-C", src, "describe", "--tags", "--abbrev=0", "--match", "v*"}, probeTimeoutFor(s))
	if cerr != nil {
		return CheckResult{}, cerr
	}
	if tagErr != "" || tagRes.ReturnCode != 0 {
		return CheckResult{Name: "dot", Status: "fail", Details: "could not read git tag to verify installed release binary", Path: binPath, Condition: "broken"}, nil
	}
	sourceVer := strings.TrimPrefix(strings.TrimSpace(tagRes.Stdout), "v")
	if sourceVer != "" && ver != sourceVer {
		return CheckResult{Name: "dot", Status: "fail", Details: "STALE: installed version differs from source", Path: binPath, Condition: "stale"}, nil
	}
	return verifyDotTreeRef(ctx, s, binPath, src, "v"+sourceVer, "installed release binary matches git tag")
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func installedBinaryResults(ctx context.Context, s *app.State, home, src string) ([]CheckResult, error) {
	if !isRegularFile(filepath.Join(src, "dot", "go.mod")) {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "chezmoi source is not a Go dot checkout", Condition: "skipped"}}, nil
	}
	rev, _ := buildinfo.CurrentVCS()
	if rev == "" && buildinfo.EffectiveVersion() == "dev" {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "running from a source checkout; check the deployed dot instead", Condition: "skipped"}}, nil
	}
	res, err := checkDotBinaryFreshness(ctx, s, filepath.Join(home, ".local", "bin", "dot"), src)
	if err != nil {
		return nil, err
	}
	return []CheckResult{res}, nil
}

func installResults(ctx context.Context, s *app.State, home, src string, hasChezmoi bool) ([]CheckResult, error) {
	if !hasChezmoi {
		return []CheckResult{{Name: "dot", Status: "skip", Details: "chezmoi not installed", Condition: "skipped"}}, nil
	}
	if src == "" {
		return []CheckResult{{Name: "dot", Status: "warn", Details: "could not resolve chezmoi source", Condition: "unknown"}}, nil
	}
	var results []CheckResult
	var czCfg CheckResult
	var hasCzCfg bool
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var rerr error
		results, rerr = installedBinaryResults(gctx, s, home, src)
		return rerr
	})
	g.Go(func() error {
		var rerr error
		czCfg, hasCzCfg, rerr = chezmoiConfigResult(gctx, s, home, src)
		return rerr
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if hasCzCfg {
		results = append(results, czCfg)
	}
	return results, nil
}

func chezmoiConfigResult(ctx context.Context, s *app.State, home, source string) (CheckResult, bool, error) {
	if !lexists(filepath.Join(source, ".chezmoi.toml.tmpl")) {
		return CheckResult{}, false, nil
	}
	cfg := fsx.ExpandPath("~/.config/chezmoi/chezmoi.toml", home)
	info, err := os.Stat(cfg)
	if err != nil || !info.Mode().IsRegular() {
		return CheckResult{}, false, nil //nolint:nilerr // optional chezmoi config may not exist yet
	}
	if _, ok := s.Runner.Which("git"); !ok {
		return CheckResult{}, false, nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, []string{"git", "-C", source, "log", "-1", "--format=%ct", "--", ".chezmoi.toml.tmpl"}, probeTimeoutFor(s))
	if cerr != nil {
		return CheckResult{}, false, cerr
	}
	if errMsg != "" || res.ReturnCode != 0 {
		return CheckResult{}, false, nil
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(res.Stdout), 10, 64)
	if err != nil {
		return CheckResult{}, false, nil //nolint:nilerr // ignore unparsable git timestamp for optional check
	}
	if ts > info.ModTime().Unix() {
		return CheckResult{Name: "chezmoi-config", Status: "warn", Details: "template updated since last init; run chezmoi init", Path: cfg, Condition: "stale"}, true, nil
	}
	return CheckResult{Name: "chezmoi-config", Status: "pass", Details: "up to date with .chezmoi.toml.tmpl", Path: cfg, Condition: "healthy"}, true, nil
}
