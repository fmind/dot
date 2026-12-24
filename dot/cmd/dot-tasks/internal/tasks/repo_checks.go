package tasks

import (
	"context"
	"encoding/json/v2"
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

	"github.com/fmind/dot/dot/internal/fsx"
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

type fixedVersions []string

func (f *fixedVersions) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = nil
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []string
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		*f = list
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err != nil {
		return err
	}
	if single != "" {
		*f = []string{single}
	}
	return nil
}

type miseAuditTarget struct {
	label string
	dir   string
	cmd   []string
	env   map[string]string
}

func runMiseAuditTarget(ctx context.Context, r runner.Runner, t miseAuditTarget, stderr io.Writer) ([]string, error) {
	res, err := r.Run(ctx, t.cmd, runner.RunOptions{Dir: t.dir, Env: t.env, ExactEnv: true, Timeout: 120 * time.Second, Check: false})
	if err != nil {
		return nil, err
	}
	if res.ReturnCode != 0 && res.ReturnCode != 1 {
		detail := runner.DiagnosticLine(res.Stderr, 200)
		if detail == "" {
			detail = runner.DiagnosticLine(res.Stdout, 200)
		}
		return nil, fmt.Errorf("mise audit (%s): exit %d: %s", t.label, res.ReturnCode, detail)
	}
	var payload struct {
		Vulnerabilities []struct {
			Tool    string        `json:"tool"`
			Version string        `json:"version"`
			ID      string        `json:"id"`
			Fixed   fixedVersions `json:"fixed"`
		} `json:"vulnerabilities"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &payload); err != nil {
		detail := runner.DiagnosticLine(res.Stderr, 200)
		if res.ReturnCode != 0 && detail != "" {
			return nil, fmt.Errorf("mise audit (%s): exit %d: %s", t.label, res.ReturnCode, detail)
		}
		if detail != "" {
			return nil, fmt.Errorf("mise audit (%s): invalid JSON: %w (%s)", t.label, err, detail)
		}
		return nil, fmt.Errorf("mise audit (%s): invalid JSON: %w", t.label, err)
	}
	if payload.Vulnerabilities == nil {
		return nil, fmt.Errorf("mise audit (%s): missing vulnerabilities list", t.label)
	}
	var fixed []string
	for _, v := range payload.Vulnerabilities {
		desc := fmt.Sprintf("%s: %s %s %s", t.label, v.Tool, v.Version, v.ID)
		var nonEmpty []string
		for _, fv := range v.Fixed {
			if strings.TrimSpace(fv) != "" {
				nonEmpty = append(nonEmpty, strings.TrimSpace(fv))
			}
		}
		if len(nonEmpty) > 0 {
			fixed = append(fixed, desc+" fixed in "+strings.Join(nonEmpty, ", "))
		} else if stderr != nil {
			_, _ = fmt.Fprintf(stderr, "warn: %s (unfixed)\n", desc)
		}
	}
	return fixed, nil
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
	targets := []miseAuditTarget{
		{label: "repo", dir: root, cmd: []string{"mise", "audit", "--no-global", "--json"}, env: scrubbedMiseEnv()},
		{label: "global", dir: cfg, cmd: []string{"mise", "audit", "--json"}, env: globalEnv},
	}
	var fixed []string
	for _, t := range targets {
		found, err := runMiseAuditTarget(ctx, r, t, stderr)
		if err != nil {
			return err
		}
		fixed = append(fixed, found...)
	}
	if len(fixed) > 0 {
		for _, item := range fixed {
			if stderr != nil {
				_, _ = fmt.Fprintf(stderr, "fail: %s\n", item)
			}
		}
		return errors.New("fixable vulnerabilities found in mise audit")
	}
	return nil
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
