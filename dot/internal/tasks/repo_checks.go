package tasks

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

// CheckChezmoi renders the chezmoi source tree into an isolated destination and state DB.
func CheckChezmoi(ctx context.Context, root string, r runner.Runner) error {
	tmp, err := os.MkdirTemp("", "dot-chezmoi-check-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	dest := filepath.Join(tmp, "dest")
	if err := os.MkdirAll(dest, 0o755); err != nil { // #nosec G301 -- temp test dest
		return err
	}
	cfg := filepath.Join(tmp, "chezmoi.toml")
	stateDB := filepath.Join(tmp, "state.boltdb")
	if _, err := r.Run(ctx, []string{
		"chezmoi", "init", "--source", root, "--config-path", cfg, "--persistent-state", stateDB, "--promptDefaults",
	}, runner.RunOptions{Dir: root, Timeout: 60 * time.Second, Check: true}); err != nil {
		return err
	}
	_, err = r.Run(ctx, []string{
		"chezmoi", "apply", "--dry-run", "--force", "--source", root, "--destination", dest, "--config", cfg, "--persistent-state", stateDB,
	}, runner.RunOptions{Dir: root, Timeout: 60 * time.Second, Check: true})
	return err
}

// CheckShellYAML lints managed shell blocks from configs/shell.yaml with shellcheck.
func CheckShellYAML(ctx context.Context, root string, r runner.Runner) error {
	shellSpec := filepath.Join(root, "configs", "shell.yaml")
	if !isFile(shellSpec) {
		return nil
	}
	// #nosec G304 -- checkout configs/shell.yaml.
	data, err := os.ReadFile(shellSpec)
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
	for _, entry := range entries {
		isSH := entry.Target != "~/.bashrc"
		stem := strings.ReplaceAll(strings.TrimLeft(strings.TrimPrefix(entry.Target, "~/"), "."), "/", "_")
		ext := ".bash"
		if isSH {
			ext = ".sh"
		}
		out := filepath.Join(tmp, stem+ext)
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

func scrubbedMiseEnv() map[string]string {
	env := make(map[string]string)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "MISE_") {
			if _, keep := allowedAmbientMiseVars[k]; !keep {
				continue
			}
		}
		env[k] = v
	}
	return env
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
		return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("mise audit (%s): exit %d: %s", t.label, res.ReturnCode, detail))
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
		return nil, errs.Wrap(errs.CodeRuntime, fmt.Sprintf("mise audit (%s): invalid JSON: %v", t.label, err), err)
	}
	if payload.Vulnerabilities == nil {
		return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("mise audit (%s): missing vulnerabilities list", t.label))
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
		return errs.New(errs.CodeRuntime, "fixable vulnerabilities found in mise audit")
	}
	return nil
}
