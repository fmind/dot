package tasks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/misetool"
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
	if _, err = r.Run(ctx, initArgs, runner.RunOptions{Dir: root, Timeout: 60 * time.Second, Check: true}); err != nil {
		_ = os.RemoveAll(tmp)
		return "", "", "", "", err
	}
	return tmp, dest, cfg, state, nil
}

// CheckChezmoiRender validates chezmoi init and dry-run apply in an isolated temp directory.
func CheckChezmoiRender(ctx context.Context, root string, r runner.Runner) error {
	tmp, dest, cfg, state, err := initTempChezmoiConfig(ctx, root, r)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	applyArgs := []string{"chezmoi", "apply", "--dry-run", "--force", "--source", ".", "--destination", dest, "--config", cfg, "--persistent-state", state}
	_, err = r.Run(ctx, applyArgs, runner.RunOptions{Dir: root, Timeout: 60 * time.Second, Check: true})
	return err
}

// CheckFish syntax-checks every *.fish file under dot_config/fish individually.
// fish --no-execute only inspects its first positional argument, so each file needs its own call.
func CheckFish(ctx context.Context, root string, r runner.Runner) error {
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
	for _, f := range files {
		if _, err := r.Run(ctx, []string{"fish", "--no-config", "--no-execute", "--", f}, runner.RunOptions{Timeout: 30 * time.Second, Check: true}); err != nil {
			return err
		}
	}
	return nil
}

// CheckShell discovers plain shell scripts via shfmt -f, lints and format-checks them,
// and renders run_*.sh.tmpl templates before linting non-empty output with shellcheck.
func CheckShell(ctx context.Context, root string, r runner.Runner) error {
	rcfile := filepath.Join(root, "dot_config", "shellcheckrc")
	res, err := r.Run(ctx, []string{"shfmt", "-f", "."}, runner.RunOptions{Dir: root, Timeout: 30 * time.Second, Check: true})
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
		scArgs := append([]string{"shellcheck", "--rcfile", rcfile}, scripts...)
		if _, err := r.Run(ctx, scArgs, runner.RunOptions{Dir: root, Timeout: 60 * time.Second, Check: true}); err != nil {
			return err
		}
		fmtArgs := append([]string{"shfmt", "-d", "-i", "2", "-s"}, scripts...)
		if _, err := r.Run(ctx, fmtArgs, runner.RunOptions{Dir: root, Timeout: 30 * time.Second, Check: true}); err != nil {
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
		rendered, err := r.Run(ctx, []string{"chezmoi", "--source", ".", "--config", cfg, "--persistent-state", state, "execute-template"}, runner.RunOptions{Dir: root, Input: string(data), Timeout: 30 * time.Second, Check: true})
		if err != nil {
			return err
		}
		if strings.TrimSpace(rendered.Stdout) == "" {
			continue
		}
		if _, err := r.Run(ctx, []string{"shellcheck", "--rcfile", rcfile, "--shell=sh", "-"}, runner.RunOptions{Dir: root, Input: rendered.Stdout, Timeout: 30 * time.Second, Check: true}); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
	}
	return nil
}

// CheckShellYAML lints managed shell blocks from configs/shell.yaml with shellcheck.
func CheckShellYAML(ctx context.Context, root string, r runner.Runner) error {
	shellRel := filepath.Join("configs", "shell.yaml")
	if !isFile(filepath.Join(root, shellRel)) {
		return nil
	}
	data, err := fsx.ReadRootFile(root, shellRel)
	if err != nil {
		return err
	}
	var entries []struct {
		Target string `yaml:"target"`
		Blocks []struct {
			Body string `yaml:"body"`
		} `yaml:"blocks"`
	}
	if err := yaml.Unmarshal(data, &entries); err != nil {
		return err
	}
	rcfile := filepath.Join(root, "dot_config", "shellcheckrc")
	tmp, err := os.MkdirTemp("", "dot-shell-yaml-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	var bashFiles []string
	for idx, entry := range entries {
		isSH := entry.Target != "~/.bashrc"
		stem := strings.ReplaceAll(strings.TrimLeft(strings.TrimPrefix(entry.Target, "~/"), "."), "/", "_")
		ext := ".bash"
		if isSH {
			ext = ".sh"
		}
		out := filepath.Join(tmp, fmt.Sprintf("%02d_%s%s", idx, stem, ext))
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
			if _, err := r.Run(ctx, []string{"shellcheck", "--rcfile", rcfile, "--shell=sh", out}, runner.RunOptions{Timeout: 30 * time.Second, Check: true}); err != nil {
				return err
			}
		} else {
			bashFiles = append(bashFiles, out)
		}
	}
	if len(bashFiles) > 0 {
		args := append([]string{"shellcheck", "--rcfile", rcfile}, bashFiles...)
		_, err := r.Run(ctx, args, runner.RunOptions{Timeout: 30 * time.Second, Check: true})
		return err
	}
	return nil
}

// CheckMiseAudit audits repo and global mise locks, warning on unfixed advisories and failing on fixable ones.
func CheckMiseAudit(ctx context.Context, root string, r runner.Runner, stderr io.Writer) error {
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
	targets := []misetool.AuditTarget{
		{Label: "repo", Dir: root, Cmd: []string{"mise", "audit", "--no-global", "--json"}, Env: scrubbedMiseEnv()},
		{Label: "global", Dir: cfg, Cmd: []string{"mise", "audit", "--json"}, Env: globalEnv},
	}
	res, err := misetool.RunAuditTargets(ctx, r, targets)
	if err != nil {
		return err
	}
	if stderr != nil {
		for _, f := range res.Unfixed {
			_, _ = fmt.Fprintf(stderr, "warn: %s\n", misetool.FormatFinding(f))
		}
		for _, f := range res.Fixable {
			_, _ = fmt.Fprintf(stderr, "fail: %s\n", misetool.FormatFinding(f))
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

func stageTofuDir(srcDir, stage, rel string) error {
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	hasVersions := false
	for _, e := range entries {
		name := filepath.Base(e.Name())
		if e.IsDir() || !strings.HasSuffix(name, ".tf") {
			continue
		}
		if name == "versions.tf" {
			hasVersions = true
		}
		data, rerr := os.ReadFile(filepath.Join(srcDir, name)) //nolint:gosec // G304: bounded repo template files
		if rerr != nil {
			return fmt.Errorf("%s/%s: %w", rel, name, rerr)
		}
		dst := filepath.Join(stage, name)
		if werr := os.WriteFile(dst, data, 0o600); werr != nil { //nolint:gosec // G703: name sanitized with filepath.Base inside temp stage dir
			return werr
		}
	}
	if !hasVersions {
		stub := "terraform {\n  required_providers {\n    google = {\n      source = \"hashicorp/google\"\n    }\n  }\n}\n"
		if werr := os.WriteFile(filepath.Join(stage, "providers.tf"), []byte(stub), 0o600); werr != nil {
			return werr
		}
	}
	return nil
}

// CheckTofuValidate stages each OpenTofu template directory and runs `tofu init -backend=false` and `tofu validate`.
func CheckTofuValidate(ctx context.Context, root string, r runner.Runner) error {
	templateDirs := []string{
		"skills/infra/references/opentofu/templates",
		"skills/gcloud/references/observability-sre/templates",
		"skills/gcloud/references/data-resilience/templates",
		"skills/gcloud/references/networking-edge/templates",
	}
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
		if err := stageTofuDir(filepath.Join(root, filepath.FromSlash(rel)), stage, rel); err != nil {
			return err
		}
		if _, err := r.Run(ctx, []string{"tofu", "init", "-backend=false", "-input=false", "-no-color"}, runner.RunOptions{
			Dir:     stage,
			Env:     env,
			Timeout: 180 * time.Second,
			Check:   true,
		}); err != nil {
			return fmt.Errorf("%s: tofu init failed: %w", rel, err)
		}
		if _, err := r.Run(ctx, []string{"tofu", "validate", "-no-color"}, runner.RunOptions{
			Dir:     stage,
			Env:     env,
			Timeout: 60 * time.Second,
			Check:   true,
		}); err != nil {
			return fmt.Errorf("%s: tofu validate failed: %w", rel, err)
		}
	}
	return nil
}

// CheckPrivacy scans the repository working tree for privacy regressions using the shared privacy checker.
func CheckPrivacy(ctx context.Context, root string, r runner.Runner, stdin io.Reader, stdout, stderr io.Writer) error {
	s := cli.New("", false, stdin, stdout, stderr)
	s.Runner = r
	return privacy.Run(ctx, s, privacy.Options{Paths: []string{root}, Quiet: true})
}

// FindRoot returns the repository root (walking up from cwd until dot/go.mod and mise.toml exist).
func FindRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return FindRootFrom(cwd)
}

// FindRootFrom walks up from dir until mise.toml and dot/go.mod exist, failing closed otherwise.
func FindRootFrom(dir string) (string, error) {
	cur := dir
	for {
		if isFile(filepath.Join(cur, "mise.toml")) && isFile(filepath.Join(cur, "dot", "go.mod")) {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errors.New("could not locate repository root (missing mise.toml and dot/go.mod)")
		}
		cur = parent
	}
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func isSymlink(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
