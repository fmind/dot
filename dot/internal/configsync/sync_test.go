package configsync_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/configsync"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestSyncConfigsCheckDiffJSONAndSkillPruning(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	src := filepath.Join(home, "src")
	t.Setenv("HOME", home)

	if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	spec := `{"target":"~/.app/settings.json","mode":"0600","defaults":{"keep":true},"managed":{"enforced":"on"},"remove":["old"]}`
	if err := os.WriteFile(filepath.Join(src, "configs/app.json"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(src, "skills/demo")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# Demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	skillsCatalog := filepath.Join(home, ".agents/skills")
	if err := os.MkdirAll(skillsCatalog, 0o755); err != nil {
		t.Fatal(err)
	}
	retiredLink := filepath.Join(skillsCatalog, "retired")
	retiredTarget := filepath.Join(src, "skills/retired")
	if err := os.Symlink(retiredTarget, retiredLink); err != nil {
		t.Fatal(err)
	}
	foreignLink := filepath.Join(skillsCatalog, "other")
	foreignTarget := filepath.Join(home, "external-skill")
	if err := os.Symlink(foreignTarget, foreignLink); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(home, ".app/settings.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(`{"old":1,"custom":9007199254740993}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &errBuf)
	s.Home = home

	if _, ok := errors.AsType[*errs.UsageError](configsync.Run(t.Context(), s, configsync.Options{Source: src, Diff: true, Quiet: true})); !ok {
		t.Fatalf("expected usage error for --diff --quiet")
	}
	if _, ok := errors.AsType[*errs.UsageError](configsync.Run(t.Context(), s, configsync.Options{Source: src, Diff: true, AsJSON: true})); !ok {
		t.Fatalf("expected usage error for --diff --json")
	}
	if _, ok := errors.AsType[*errs.UsageError](configsync.Run(t.Context(), s, configsync.Options{Source: src, Diff: true, DryRun: true})); !ok {
		t.Fatalf("expected usage error for --diff --dry-run")
	}
	if _, ok := errors.AsType[*errs.UsageError](configsync.Run(t.Context(), s, configsync.Options{Source: src, Check: true, DryRun: true})); !ok {
		t.Fatalf("expected usage error for --check --dry-run")
	}

	// --dry-run previews changes with exit 0 in both text and JSON without mutating target.
	out.Reset()
	if err := configsync.Run(t.Context(), s, configsync.Options{Source: src, DryRun: true}); err != nil {
		t.Fatalf("dry-run text failed: %v", err)
	}
	if !strings.Contains(out.String(), "would update") {
		t.Fatalf("unexpected dry-run text output:\n%s", out.String())
	}
	out.Reset()
	if err := configsync.Run(t.Context(), s, configsync.Options{Source: src, DryRun: true, AsJSON: true}); err != nil {
		t.Fatalf("dry-run json failed: %v", err)
	}
	var dryDoc struct {
		Mode    string `json:"mode"`
		Changed bool   `json:"changed"`
		Passed  bool   `json:"passed"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &dryDoc); uerr != nil || dryDoc.Mode != "dry_run" || !dryDoc.Changed || !dryDoc.Passed {
		t.Fatalf("unexpected dry-run json: err=%v doc=%+v raw=%s", uerr, dryDoc, out.String())
	}
	if rawTarget, rerr := os.ReadFile(target); rerr != nil || !strings.Contains(string(rawTarget), `"old"`) {
		t.Fatalf("dry-run mutated target: %q (err=%v)", string(rawTarget), rerr)
	}

	out.Reset()
	if err := configsync.Run(t.Context(), s, configsync.Options{Source: src, Diff: true}); err != nil {
		t.Fatalf("standalone --diff failed: %v", err)
	}
	diffOut := out.String()
	for _, want := range []string{
		"--- a/~/.app/settings.json",
		`+  "enforced": "on"`,
		"+ symlink ~/.agents/skills/demo -> " + skillDir,
		"+ symlink ~/.gemini/config/skills -> ../../.agents/skills",
		"- symlink ~/.agents/skills/retired -> " + retiredTarget,
	} {
		if !strings.Contains(diffOut, want) {
			t.Fatalf("--diff output missing %q:\n%s", want, diffOut)
		}
	}
	out.Reset()

	err := configsync.Run(t.Context(), s, configsync.Options{Source: src, Check: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}
	if !strings.Contains(out.String(), "would update") {
		t.Fatalf("unexpected sync check output:\n%s", out.String())
	}

	// JSON check (drifted + quiet filter), then JSON apply (changed then clean).
	out.Reset()
	errBuf.Reset()
	err = configsync.Run(t.Context(), s, configsync.Options{Source: src, Check: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || errBuf.Len() != 0 {
		t.Fatalf("sync --check --json = (err=%v, stderr=%q), want SilentExitError(1)/empty stderr", err, errBuf.String())
	}
	var syncDoc struct {
		Mode    string              `json:"mode"`
		Changed bool                `json:"changed"`
		Passed  bool                `json:"passed"`
		Results []configsync.Result `json:"results"`
	}
	if uerr := json.Unmarshal(out.Bytes(), &syncDoc); uerr != nil {
		t.Fatalf("decode sync check json: %v\n%s", uerr, out.String())
	}
	if syncDoc.Mode != "check" || !syncDoc.Changed || syncDoc.Passed || len(syncDoc.Results) == 0 {
		t.Fatalf("unexpected sync check json: %+v", syncDoc)
	}

	out.Reset()
	err = configsync.Run(t.Context(), s, configsync.Options{Source: src, Check: true, AsJSON: true, Quiet: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("sync --check --json -q = %v", err)
	}
	if uerr := json.Unmarshal(out.Bytes(), &syncDoc); uerr != nil {
		t.Fatal(uerr)
	}
	for _, r := range syncDoc.Results {
		if r.Status != "changed" {
			t.Fatalf("quiet sync check --json included non-changed result: %+v", r)
		}
	}

	out.Reset()
	if err := configsync.Run(t.Context(), s, configsync.Options{Source: src, AsJSON: true}); err != nil {
		t.Fatalf("sync apply --json failed: %v", err)
	}
	if uerr := json.Unmarshal(out.Bytes(), &syncDoc); uerr != nil || syncDoc.Mode != "apply" || !syncDoc.Changed || !syncDoc.Passed {
		t.Fatalf("unexpected sync apply json: %v %+v", uerr, syncDoc)
	}
	out.Reset()
	if err := configsync.Run(t.Context(), s, configsync.Options{Source: src, AsJSON: true}); err != nil {
		t.Fatalf("sync clean apply --json failed: %v", err)
	}
	if uerr := json.Unmarshal(out.Bytes(), &syncDoc); uerr != nil || syncDoc.Mode != "apply" || syncDoc.Changed || !syncDoc.Passed {
		t.Fatalf("unexpected sync clean apply json: %v %+v", uerr, syncDoc)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, `"old"`) || !strings.Contains(text, `"keep": true`) || !strings.Contains(text, `"enforced": "on"`) || !strings.Contains(text, "9007199254740993") {
		t.Fatalf("unexpected merged target:\n%s", text)
	}
	if got, err := os.Readlink(filepath.Join(skillsCatalog, "demo")); err != nil || got != skillDir {
		t.Fatalf("demo skill link = (%q, %v), want %q", got, err, skillDir)
	}
	if got, err := os.Readlink(filepath.Join(home, ".gemini/config/skills")); err != nil || got != "../../.agents/skills" {
		t.Fatalf("gemini skills link = (%q, %v), want ../../.agents/skills", got, err)
	}
	if _, err := os.Lstat(retiredLink); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retired symlink was not pruned: err=%v", err)
	}
	if got, err := os.Readlink(foreignLink); err != nil || got != foreignTarget {
		t.Fatalf("foreign symlink modified: (%q, %v), want %q", got, err, foreignTarget)
	}
}

func TestUnifiedDiffContextPrefixIsSpace(t *testing.T) {
	t.Parallel()

	diff := configsync.UnifiedDiff("line1\nold\nline3\n", "line1\nnew\nline3\n", "a/file", "b/file")
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	if len(lines) < 5 {
		t.Fatalf("unexpected diff:\n%s", diff)
	}
	want := []string{"--- a/file", "+++ b/file", "@@ -1,3 +1,3 @@", " line1", "-old", "+new", " line3"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("diff =\n%q\nwant\n%q", lines, want)
	}
}

func TestShellYAMLRejectsMultiDocumentStream(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	multi := "- target: \"~/.profile\"\n  blocks:\n    - name: a\n      position: bottom\n      body: \"export A=1\"\n---\n- target: \"~/.bashrc\"\n  blocks:\n    - name: b\n      position: bottom\n      body: \"export B=2\"\n"
	if err := os.WriteFile(filepath.Join(src, "configs/shell.yaml"), []byte(multi), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux"}); err == nil {
		t.Fatal("expected multi-document shell.yaml rejection")
	}
}

func TestModeValidationAndSpecShellSkillEdgeCases(t *testing.T) {
	t.Parallel()

	// Reject 4-digit non-zero-prefixed octal modes (e.g. "1600", "4755", "04755") on both JSON specs and shell.yaml.
	for _, badMode := range []string{"1600", "4755", "04755"} {
		t.Run("json_bad_mode_"+badMode, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			src := filepath.Join(tmp, "src")
			home := filepath.Join(tmp, "home")
			if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatal(err)
			}
			spec := `{"target":"~/.app/settings.json","mode":"` + badMode + `","defaults":{"a":1}}`
			if err := os.WriteFile(filepath.Join(src, "configs/app.json"), []byte(spec), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true}); err == nil {
				t.Fatalf("expected JSON spec mode %q to be rejected", badMode)
			}
		})
		t.Run("shell_bad_mode_"+badMode, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			src := filepath.Join(tmp, "src")
			home := filepath.Join(tmp, "home")
			if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatal(err)
			}
			shellYAML := "- target: \"~/.profile\"\n  mode: \"" + badMode + "\"\n  blocks:\n    - name: a\n      position: bottom\n      body: \"export A=1\"\n"
			if err := os.WriteFile(filepath.Join(src, "configs/shell.yaml"), []byte(shellYAML), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true}); err == nil {
				t.Fatalf("expected shell.yaml mode %q to be rejected", badMode)
			}
		})
	}

	// Valid modes ("0600", "600", "0644"), ${path:~/...} expansion, OS filter skip, and mode repair.
	t.Run("expand_os_skip_and_mode_repair", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		if resolved, err := filepath.EvalSymlinks(tmp); err == nil {
			tmp = resolved
		}
		home := filepath.Join(tmp, "home")
		src := filepath.Join(tmp, "src")
		if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		spec := `{"target":"~/.app/cfg.json","mode":"600","managed":{"bin":"${path:~/.local/bin/tool}"}}`
		if err := os.WriteFile(filepath.Join(src, "configs/app.json"), []byte(spec), 0o600); err != nil {
			t.Fatal(err)
		}
		shellYAML := "- target: \"~/.profile\"\n  mode: \"0600\"\n  blocks:\n    - name: a\n      position: bottom\n      body: \"export A=1\"\n" +
			"- target: \"~/.zprofile\"\n  os: darwin\n  blocks:\n    - name: b\n      position: bottom\n      body: \"export B=1\"\n"
		if err := os.WriteFile(filepath.Join(src, "configs/shell.yaml"), []byte(shellYAML), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true})
		if err != nil {
			t.Fatalf("SyncConfigs failed: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(home, ".app/cfg.json"))
		if err != nil || !strings.Contains(string(data), filepath.Join(home, ".local/bin/tool")) {
			t.Fatalf("expanded path missing: %q (err=%v)", data, err)
		}
		var sawSkip bool
		for _, r := range res {
			if r.Status == "skipped" && strings.Contains(r.Reason, "darwin") {
				sawSkip = true
			}
		}
		if !sawSkip {
			t.Fatalf("expected darwin shell entry skipped on linux: %+v", res)
		}
		// Loosen mode on existing profile and cfg.json, verify mode repair brings both back to 0600.
		for _, rel := range []string{".profile", ".app/cfg.json"} {
			p := filepath.Join(home, rel)
			if err := os.Chmod(p, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		res2, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true})
		if err != nil {
			t.Fatalf("mode repair failed: %v", err)
		}
		for _, r := range res2 {
			if r.Status == "skipped" {
				continue
			}
			if !strings.Contains(r.Reason, "mode 0644 -> 0600") {
				t.Fatalf("expected mode repair reason for %+v", r)
			}
		}
		for _, rel := range []string{".profile", ".app/cfg.json"} {
			info, err := os.Stat(filepath.Join(home, rel))
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("%s mode = %v (err=%v), want 0600", rel, info.Mode().Perm(), err)
			}
		}
	})

	// Unknown placeholder, traversal, and schema validation errors.
	t.Run("spec_errors", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			spec string
			want string
		}{
			{"unknown_key", `{"target":"~/.a.json","bogus":1}`, "unknown spec keys"},
			{"unknown_placeholder", `{"target":"~/.a.json","managed":{"x":"${env:HOME}"}}`, "unknown placeholder"},
			{"path_traversal", `{"target":"~/.a.json","managed":{"x":"${path:~/../etc/passwd}"}}`, "escapes home"},
			{"target_home_root", `{"target":"~/."}`, "home directory root"},
			{"bad_remove", `{"target":"~/.a.json","remove":[1]}`, "remove must be a list of strings"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				tmp := t.TempDir()
				src := filepath.Join(tmp, "src")
				home := filepath.Join(tmp, "home")
				if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(home, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(src, "configs/bad.json"), []byte(tc.spec), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux"}); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("%s: err = %v, want %q", tc.name, err, tc.want)
				}
			})
		}
	})

	// Skill symlink conflict (non-symlink existing file and foreign symlink) fail closed.
	t.Run("skill_link_conflicts", func(t *testing.T) {
		t.Parallel()
		for _, foreign := range []bool{false, true} {
			tmp := t.TempDir()
			src := filepath.Join(tmp, "src")
			home := filepath.Join(tmp, "home")
			for _, d := range []string{filepath.Join(src, "configs"), filepath.Join(src, "skills/demo"), filepath.Join(home, ".agents/skills")} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(src, "skills/demo/SKILL.md"), []byte("# Demo\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(home, ".agents/skills/demo")
			if foreign {
				if err := os.Symlink(filepath.Join(tmp, "other"), dst); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(dst, []byte("conflict"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux"}); err == nil {
				t.Fatalf("foreign=%v: expected skill conflict error", foreign)
			}
		}
	})

	t.Run("two_phase_prevents_partial_writes", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		src := filepath.Join(tmp, "src")
		home := filepath.Join(tmp, "home")
		if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "configs/a.json"), []byte(`{"target":"~/.a.json","managed":{"x":1}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "configs/b.json"), []byte(`{"target":"~/.b.json","unknown":1}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true}); err == nil {
			t.Fatal("expected error from invalid b.json")
		}
		if _, err := os.Stat(filepath.Join(home, ".a.json")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a.json must not be written when b.json fails validation: err=%v", err)
		}
	})

	t.Run("duplicate_targets_and_duplicate_block_names_rejected", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		src := filepath.Join(tmp, "src")
		home := filepath.Join(tmp, "home")
		if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "configs/a.json"), []byte(`{"target":"~/.same.json","managed":{"x":1}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "configs/b.json"), []byte(`{"target":"~/.same.json","managed":{"y":2}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true}); err == nil || !strings.Contains(err.Error(), "duplicate target") {
			t.Fatalf("expected duplicate target error, got %v", err)
		}

		_ = os.Remove(filepath.Join(src, "configs/b.json"))
		dupBlock := "- target: \"~/.profile\"\n  blocks:\n    - name: dup\n      position: bottom\n      body: \"export A=1\"\n    - name: dup\n      position: bottom\n      body: \"export B=2\"\n"
		if err := os.WriteFile(filepath.Join(src, "configs/shell.yaml"), []byte(dupBlock), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true}); err == nil || !strings.Contains(err.Error(), "duplicate block") {
			t.Fatalf("expected duplicate block error, got %v", err)
		}
	})

	t.Run("broken_shell_yaml_and_skills_dir_fail_closed", func(t *testing.T) {
		t.Parallel()
		for _, kind := range []string{"shell_symlink", "shell_dir", "skills_file", "skills_symlink"} {
			t.Run(kind, func(t *testing.T) {
				t.Parallel()
				tmp := t.TempDir()
				src := filepath.Join(tmp, "src")
				home := filepath.Join(tmp, "home")
				if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(home, 0o755); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "shell_symlink":
					if err := os.Symlink(filepath.Join(tmp, "missing.yaml"), filepath.Join(src, "configs/shell.yaml")); err != nil {
						t.Fatal(err)
					}
				case "shell_dir":
					if err := os.MkdirAll(filepath.Join(src, "configs/shell.yaml"), 0o755); err != nil {
						t.Fatal(err)
					}
				case "skills_file":
					if err := os.WriteFile(filepath.Join(src, "skills"), []byte("nope"), 0o600); err != nil {
						t.Fatal(err)
					}
				case "skills_symlink":
					if err := os.Symlink(filepath.Join(tmp, "missing-skills"), filepath.Join(src, "skills")); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true}); err == nil {
					t.Fatalf("%s: expected fail-closed error", kind)
				}
			})
		}
	})

	t.Run("retired_skill_without_skill_md_pruned_and_empty_skills_safe", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		if resolved, err := filepath.EvalSymlinks(tmp); err == nil {
			tmp = resolved
		}
		home := filepath.Join(tmp, "home")
		src := filepath.Join(tmp, "src")
		leftover := filepath.Join(src, "skills/retired")
		if err := os.MkdirAll(filepath.Join(src, "configs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(leftover, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(leftover, ".DS_Store"), []byte("junk"), 0o600); err != nil {
			t.Fatal(err)
		}
		catalog := filepath.Join(home, ".agents/skills")
		if err := os.MkdirAll(catalog, 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(catalog, "retired")
		if err := os.Symlink(leftover, link); err != nil {
			t.Fatal(err)
		}
		if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src, Home: home, OSName: "linux", Write: true}); err != nil {
			t.Fatalf("SyncConfigs leftover skill failed: %v", err)
		}
		if _, err := os.Lstat(link); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected retired symlink pruned when SKILL.md removed, err=%v", err)
		}

		// Empty skills dir with no ~/.agents/skills yet must not leave a dangling ~/.gemini/config/skills link.
		home2 := filepath.Join(tmp, "home2")
		src2 := filepath.Join(tmp, "src2")
		for _, d := range []string{home2, filepath.Join(src2, "configs"), filepath.Join(src2, "skills")} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: src2, Home: home2, OSName: "linux", Write: true}); err != nil {
			t.Fatalf("SyncConfigs empty skills failed: %v", err)
		}
		hostLink := filepath.Join(home2, ".gemini/config/skills")
		if _, err := os.Stat(hostLink); err != nil {
			t.Fatalf("expected ~/.gemini/config/skills target to exist (not dangling), err=%v", err)
		}
	})
}

func TestSyncRunUsesChezmoiSourcePath(t *testing.T) {
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	t.Setenv("HOME", home)
	t.Setenv("CHEZMOI_SOURCE_DIR", "")
	customSrc := filepath.Join(home, "custom-dot")
	if err := os.MkdirAll(filepath.Join(customSrc, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customSrc, "configs/app.json"), []byte(`{"target":"~/.custom.json","managed":{"ok":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	s := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home
	s.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"chezmoi": "/usr/bin/chezmoi"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			if len(args) == 2 && args[0] == "chezmoi" && args[1] == "source-path" {
				return runner.CommandResult{Stdout: customSrc + "\n"}, nil
			}
			return runner.CommandResult{ReturnCode: 1}, nil
		},
	}
	if err := configsync.Run(t.Context(), s, configsync.Options{Check: true, AsJSON: true}); err != nil {
		if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
			t.Fatalf("expected SilentExitError(1) from custom chezmoi source, got %v", err)
		}
	} else {
		t.Fatal("expected drift from custom chezmoi source-path")
	}
	if !strings.Contains(out.String(), ".custom.json") {
		t.Fatalf("expected .custom.json in sync output, got %s", out.String())
	}
}

func TestSyncMissingConfigsHintForDotSubdir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	sub := filepath.Join(root, "dot")
	for _, d := range []string{home, sub, filepath.Join(root, "configs")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_, err := configsync.SyncConfigs(t.Context(), configsync.ConfigsOptions{Source: sub, Home: home, OSName: "linux"})
	coded, ok := errors.AsType[*errs.CodedError](err)
	if !ok || coded.Code != "not_found" || coded.Hint != "Pass --source .. when running with go -C dot." {
		t.Fatalf("got err=%v, want CodedError(not_found) with go -C dot hint", err)
	}
}
