package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/configsync"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/misecheck"
	"github.com/fmind/dot/dot/internal/privacy"
	"github.com/fmind/dot/dot/internal/runner"
)

func initTempChezmoiConfig(ctx context.Context, root string, r runner.Runner) (tmp, dest, cfg, state string, err error) {
	tmp, err = os.MkdirTemp("", "dot-chezmoi-*")
	if err != nil {
		return "", "", "", "", err
	}
	dest = filepath.Join(tmp, "dest")
	if err = os.MkdirAll(dest, 0o700); err != nil {
		_ = os.RemoveAll(tmp)
		return "", "", "", "", err
	}
	cfg = filepath.Join(tmp, "chezmoi.toml")
	state = filepath.Join(tmp, "state.boltdb")
	initArgs := []string{"chezmoi", "init", "--source", ".", "--config-path", cfg, "--persistent-state", state, "--promptDefaults"}
	if _, err = runCheckedTask(ctx, r, initArgs, runner.RunOptions{Dir: root, Timeout: 60 * time.Second}, "chezmoi init"); err != nil {
		_ = os.RemoveAll(tmp)
		return "", "", "", "", err
	}
	return tmp, dest, cfg, state, nil
}

// checkChezmoiRender validates chezmoi init and dry-run apply in an isolated temp directory.
func checkChezmoiRender(ctx context.Context, root string, r runner.Runner) error {
	tmp, dest, cfg, state, err := initTempChezmoiConfig(ctx, root, r)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	applyArgs := []string{"chezmoi", "apply", "--dry-run", "--force", "--source", ".", "--destination", dest, "--config", cfg, "--persistent-state", state}
	_, err = runCheckedTask(ctx, r, applyArgs, runner.RunOptions{Dir: root, Timeout: 60 * time.Second}, "chezmoi apply --dry-run")
	return err
}

// checkFish syntax-checks every *.fish file under dot_config/fish individually, collecting all failures.
// fish --no-execute only inspects its first positional argument, so each file needs its own call.
func checkFish(ctx context.Context, root string, r runner.Runner) error {
	fishRoot := filepath.Join(root, "dot_config", "fish")
	if !isDir(fishRoot) {
		return nil
	}
	var files []string
	err := filepath.WalkDir(fishRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".fish") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	slices.Sort(files)
	type fishCheckOutcome struct{ err error }
	perFile, err := runner.RunParallel(ctx, max(1, runtime.NumCPU()), files, func(c context.Context, f string) (fishCheckOutcome, error) {
		rel, rerr := filepath.Rel(root, f)
		if rerr != nil {
			rel = f
		}
		if _, err := runCheckedTask(c, r, []string{"fish", "--no-config", "--no-execute", "--", f}, runner.RunOptions{Timeout: 30 * time.Second}, "fish "+filepath.ToSlash(rel)); err != nil {
			if cerr := runner.CanceledErr(c, err); cerr != nil {
				return fishCheckOutcome{}, cerr
			}
			return fishCheckOutcome{err: err}, nil
		}
		return fishCheckOutcome{}, nil
	})
	if err != nil {
		return err
	}
	errsList := make([]error, 0, len(perFile))
	for _, out := range perFile {
		if out.err != nil {
			errsList = append(errsList, out.err)
		}
	}
	return errors.Join(errsList...)
}

// checkShell discovers plain shell scripts via shfmt -f, lints and format-checks them,
// and renders run_*.sh.tmpl templates before linting non-empty output with shellcheck.
func checkShell(ctx context.Context, root string, r runner.Runner) error {
	rcfile := filepath.Join(root, "dot_config", "shellcheckrc")
	res, err := runCheckedTask(ctx, r, []string{"shfmt", "-f", "."}, runner.RunOptions{Dir: root, Timeout: 30 * time.Second}, "shfmt -f")
	if err != nil {
		return err
	}
	var scripts []string
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		if p := strings.TrimSpace(line); p != "" {
			scripts = append(scripts, p)
		}
	}
	slices.Sort(scripts)
	if len(scripts) > 0 {
		scArgs := append([]string{"shellcheck", "--format=gcc", "--rcfile", rcfile, "--"}, scripts...)
		if _, err := runCheckedTask(ctx, r, scArgs, runner.RunOptions{Dir: root, Timeout: 60 * time.Second}, "shellcheck"); err != nil {
			return err
		}
		fmtArgs := append([]string{"shfmt", "-d", "-i", "2", "-s", "--"}, scripts...)
		if _, err := runCheckedTask(ctx, r, fmtArgs, runner.RunOptions{Dir: root, Timeout: 30 * time.Second}, "shfmt -d"); err != nil {
			return err
		}
	}
	tmpls, err := filepath.Glob(filepath.Join(root, "run_*.sh.tmpl"))
	if err != nil {
		return err
	}
	slices.Sort(tmpls)
	if len(tmpls) == 0 {
		return nil
	}
	tmp, _, cfg, state, err := initTempChezmoiConfig(ctx, root, r)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for _, tmpl := range tmpls {
		if !isFile(tmpl) {
			continue
		}
		rel, err := filepath.Rel(root, tmpl)
		if err != nil {
			return err
		}
		data, err := fsx.ReadRootFile(root, rel)
		if err != nil {
			return err
		}
		rendered, err := runCheckedTask(ctx, r, []string{"chezmoi", "--source", ".", "--config", cfg, "--persistent-state", state, "execute-template"}, runner.RunOptions{Dir: root, Input: string(data), Timeout: 30 * time.Second}, "chezmoi execute-template "+rel)
		if err != nil {
			return err
		}
		if strings.TrimSpace(rendered.Stdout) == "" {
			continue
		}
		if _, err := runCheckedTask(ctx, r, []string{"shellcheck", "--format=gcc", "--rcfile", rcfile, "--shell=sh", "-"}, runner.RunOptions{Dir: root, Input: rendered.Stdout, Timeout: 30 * time.Second}, "shellcheck "+rel); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
	}
	return nil
}

func remapShellYAMLResult(res runner.CommandResult, replacements map[string]string) runner.CommandResult {
	for tmpPath, label := range replacements {
		res.Stdout = strings.ReplaceAll(res.Stdout, tmpPath, label)
		res.Stderr = strings.ReplaceAll(res.Stderr, tmpPath, label)
	}
	return res
}

func runShellYAMLCheck(ctx context.Context, r runner.Runner, args []string, label string, labels map[string]string) error {
	res, err := r.Run(ctx, args, runner.RunOptions{Timeout: 30 * time.Second, Check: false})
	if err != nil {
		return err
	}
	if res.ReturnCode != 0 {
		return formatTaskFailure(label, remapShellYAMLResult(res, labels))
	}
	return nil
}

// checkShellYAML lints managed shell blocks from configs/shell.yaml with shellcheck.
func checkShellYAML(ctx context.Context, root string, r runner.Runner) error {
	shellRel := filepath.Join("configs", "shell.yaml")
	if !isFile(filepath.Join(root, shellRel)) {
		return nil
	}
	entries, err := configsync.LoadShellSpecs(filepath.Join(root, shellRel))
	if err != nil {
		return err
	}
	rcfile := filepath.Join(root, "dot_config", "shellcheckrc")
	tmp, err := os.MkdirTemp("", "dot-shell-yaml-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	labels := make(map[string]string, len(entries))
	var bashFiles []string
	for idx, entry := range entries {
		isSH := entry.Target != "~/.bashrc"
		stem := strings.ReplaceAll(strings.TrimLeft(strings.TrimPrefix(entry.Target, "~/"), "."), "/", "_")
		ext := ".bash"
		if isSH {
			ext = ".sh"
		}
		out := filepath.Join(tmp, fmt.Sprintf("%02d_%s%s", idx, stem, ext))
		labels[out] = "configs/shell.yaml (" + entry.Target + ")"
		var buf strings.Builder
		for i, b := range entry.Blocks {
			if i > 0 {
				buf.WriteByte('\n')
			}
			buf.WriteString(b.Body)
		}
		if err := os.WriteFile(out, []byte(buf.String()), 0o600); err != nil {
			return err
		}
		if isSH {
			if err := runShellYAMLCheck(ctx, r, []string{"shellcheck", "--format=gcc", "--rcfile", rcfile, "--shell=sh", out}, "shellcheck "+labels[out], labels); err != nil {
				return err
			}
		} else {
			bashFiles = append(bashFiles, out)
		}
	}
	if len(bashFiles) > 0 {
		args := append([]string{"shellcheck", "--format=gcc", "--rcfile", rcfile}, bashFiles...)
		return runShellYAMLCheck(ctx, r, args, "shellcheck configs/shell.yaml", labels)
	}
	return nil
}

// checkMiseAudit audits repo and global mise locks, warning on unfixed advisories and failing on fixable ones.
func checkMiseAudit(ctx context.Context, root string, r runner.Runner, stderr io.Writer) error {
	tmp, err := os.MkdirTemp("", "dot-mise-audit-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	ws, _ := filepath.EvalSymlinks(tmp)
	if ws == "" {
		ws = tmp
	}
	cfg := filepath.Join(ws, ".config", "mise")
	if err := stageMiseSource(filepath.Join(root, "dot_config", "mise"), cfg); err != nil {
		return err
	}
	globalEnv := miseEnv(cfg, ws)
	globalEnv["MISE_LOCKED"] = "1"
	targets := []misecheck.AuditTarget{
		{Label: "repo", Dir: root, Cmd: []string{"mise", "audit", "--no-global", "--json"}, Env: scrubbedMiseEnv()},
		{Label: "global", Dir: cfg, Cmd: []string{"mise", "audit", "--json"}, Env: globalEnv},
	}
	res, err := misecheck.RunAuditTargets(ctx, r, targets)
	if err != nil {
		return err
	}
	if stderr != nil {
		for _, f := range res.Unfixed {
			_, _ = fmt.Fprintf(stderr, "warn: %s\n", misecheck.FormatFinding(f))
		}
		for _, f := range res.Fixable {
			_, _ = fmt.Fprintf(stderr, "fail: %s\n", misecheck.FormatFinding(f))
		}
	}
	if !res.Passed {
		return errors.New("fixable vulnerabilities found in mise audit")
	}
	return nil
}

func resolveTofuPluginCache(tmp string) (string, error) {
	if cacheDir := strings.TrimSpace(os.Getenv("TF_PLUGIN_CACHE_DIR")); cacheDir != "" {
		return cacheDir, nil
	}
	if home, herr := os.UserHomeDir(); herr == nil {
		cand := filepath.Join(home, ".terraform.d", "plugin-cache")
		if isDir(cand) {
			return cand, nil
		}
	}
	cacheDir := filepath.Join(tmp, "plugin-cache")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return "", err
	}
	return cacheDir, nil
}

func copyStagedTofuFile(stageRoot *os.Root, srcDir, name, rel, dstRel string) error {
	data, err := os.ReadFile(filepath.Join(srcDir, name)) //nolint:gosec // G304: bounded repo template files
	if err != nil {
		return fmt.Errorf("%s/%s: %w", rel, name, err)
	}
	return stageRoot.WriteFile(dstRel, data, 0o600)
}

func stageTofuFile(stageRoot *os.Root, srcDir, name, rel string, hasVersions, hasProviders, hasTests *bool) error {
	if strings.HasSuffix(name, ".tftest.hcl") {
		if !*hasTests {
			if err := stageRoot.Mkdir("tests", 0o700); err != nil {
				return err
			}
			*hasTests = true
		}
		return copyStagedTofuFile(stageRoot, srcDir, name, rel, filepath.Join("tests", name))
	}
	if !strings.HasSuffix(name, ".tf") {
		return nil
	}
	if name == "versions.tf" {
		*hasVersions = true
	}
	if name == "providers.tf" {
		*hasProviders = true
	}
	return copyStagedTofuFile(stageRoot, srcDir, name, rel, name)
}

func stageTofuDir(srcDir, lockPath, stage, rel string) (bool, error) {
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return false, err
	}
	lockData, err := os.ReadFile(lockPath) //nolint:gosec // G304: canonical repo OpenTofu lockfile
	if err != nil {
		return false, fmt.Errorf("%s: read .terraform.lock.hcl: %w", rel, err)
	}
	stageRoot, err := os.OpenRoot(stage)
	if err != nil {
		return false, err
	}
	defer func() { _ = stageRoot.Close() }()
	if err := stageRoot.WriteFile(".terraform.lock.hcl", lockData, 0o600); err != nil {
		return false, err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return false, fmt.Errorf("%s: %w", rel, err)
	}
	var hasVersions, hasProviders, hasTests bool
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := stageTofuFile(stageRoot, srcDir, filepath.Base(e.Name()), rel, &hasVersions, &hasProviders, &hasTests); err != nil {
			return false, err
		}
	}
	if !hasVersions && !hasProviders {
		stub := "terraform {\n  required_providers {\n    google = {\n      source  = \"hashicorp/google\"\n      version = \"~> 8.0\"\n    }\n  }\n}\n"
		if werr := stageRoot.WriteFile("providers.tf", []byte(stub), 0o600); werr != nil {
			return false, werr
		}
	}
	return hasTests, nil
}

// checkTofuValidate stages each OpenTofu template directory with the canonical hash-locked provider file
// and runs `tofu init -backend=false -lockfile=readonly` and `tofu validate`.
func checkTofuValidate(ctx context.Context, root string, r runner.Runner) error {
	templateDirs := []string{
		"skills/infra/references/opentofu/templates",
		"skills/gcloud/references/observability-sre/templates",
		"skills/gcloud/references/data-resilience/templates",
		"skills/gcloud/references/networking-edge/templates",
	}
	lockPath := filepath.Join(root, "skills", "infra", "references", "opentofu", "templates", ".terraform.lock.hcl")
	tmp, err := os.MkdirTemp("", "dot-tofu-validate-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	cacheDir, err := resolveTofuPluginCache(tmp)
	if err != nil {
		return err
	}
	env := map[string]string{
		"TF_PLUGIN_CACHE_DIR": cacheDir,
		"TF_IN_AUTOMATION":    "1",
	}
	for i, rel := range templateDirs {
		stage := filepath.Join(tmp, fmt.Sprintf("t%d", i))
		hasTests, serr := stageTofuDir(filepath.Join(root, filepath.FromSlash(rel)), lockPath, stage, rel)
		if serr != nil {
			return serr
		}
		if _, err := runCheckedTask(ctx, r, []string{"tofu", "-chdir=" + stage, "init", "-backend=false", "-input=false", "-lockfile=readonly", "-no-color"}, runner.RunOptions{
			Dir:     root,
			Env:     env,
			Timeout: 180 * time.Second,
		}, rel+": tofu init"); err != nil {
			return err
		}
		if _, err := runCheckedTask(ctx, r, []string{"tofu", "-chdir=" + stage, "validate", "-no-color"}, runner.RunOptions{
			Dir:     root,
			Env:     env,
			Timeout: 60 * time.Second,
		}, rel+": tofu validate"); err != nil {
			return err
		}
		if hasTests {
			if _, err := runCheckedTask(ctx, r, []string{"tofu", "-chdir=" + stage, "test", "-no-color"}, runner.RunOptions{
				Dir:     root,
				Env:     env,
				Timeout: 120 * time.Second,
			}, rel+": tofu test"); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkPrivacy scans the repository working tree for privacy regressions using the shared privacy checker.
func checkPrivacy(ctx context.Context, root string, r runner.Runner, stdin io.Reader, stdout, stderr io.Writer) error {
	s := app.New("", false, stdin, stdout, stderr)
	s.Runner = r
	return privacy.Run(ctx, s, privacy.Options{Paths: []string{root}, Quiet: true})
}
