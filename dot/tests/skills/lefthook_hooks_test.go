package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestSecretScanCoversUntrackedFiles(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	betterleaks := testkit.RequireNativeBinary(t, "betterleaks")
	for _, starter := range starterNames {
		t.Run(starter, func(t *testing.T) {
			t.Parallel()
			cfg := readTOMLMap(t, filepath.Join(root, starters[starter]))
			tasks, _ := cfg["tasks"].(map[string]any)
			chk, _ := tasks["check"].(map[string]any)
			runs, _ := chk["run"].([]any)
			leakCmd := ""
			for _, v := range runs {
				if s, ok := v.(string); ok && strings.HasPrefix(s, "betterleaks fs .") {
					leakCmd = s
					break
				}
			}
			if leakCmd == "" {
				t.Fatalf("%s missing betterleaks fs . command", starter)
			}
			tmp := t.TempDir()
			env := testkit.CleanGitEnv(tmp, filepath.Dir(betterleaks)+string(os.PathListSeparator)+"/usr/bin:/bin")
			if res := runStarterCmd(t, tmp, env, "git", "init", "-q"); res.ExitCode != 0 {
				t.Fatalf("git init failed: %s", res.Stderr)
			}
			writeFile(t, tmp, ".betterleaks.toml", "[[rules]]\nid = \"fixture\"\ndescription = \"Synthetic fixture\"\nregex = \"fixture-credential-[0-9]+\"\n")
			if res := runStarterCmd(t, tmp, env, "sh", "-c", leakCmd); res.ExitCode != 0 {
				t.Fatalf("clean leak scan failed: %s%s", res.Stdout, res.Stderr)
			}
			writeFile(t, tmp, "untracked.txt", "fixture-credential-12345\n")
			untracked := runStarterCmd(t, tmp, env, "sh", "-c", leakCmd)
			if untracked.ExitCode == 0 || strings.Contains(untracked.Stdout+untracked.Stderr, "fixture-credential-12345") {
				t.Fatalf("untracked leak check failed or leaked secret: %+v", untracked)
			}
		})
	}
}

func TestPythonStagedFormattersPreserveFileArguments(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	env := routeUVToRuff(t, tmp, materializeStarter(t, tmp, "python", ""))
	selected := filepath.Join(tmp, "chosen space ' ; $(touch injected).py")
	unrelated := filepath.Join(tmp, "unrelated.py")
	src := "import sys\nimport os\nx=1\n"
	writeFile(t, tmp, filepath.Base(selected), src)
	writeFile(t, tmp, filepath.Base(unrelated), src)

	lh := readYAMLMap(t, filepath.Join(root, "skills/python/references/foundation/templates/lefthook.yml"))
	pc, _ := lh["pre-commit"].(map[string]any)
	jobs, _ := pc["jobs"].([]any)
	var found int
	for _, raw := range jobs {
		j, _ := raw.(map[string]any)
		glob, _ := j["glob"].(string)
		if !strings.Contains(glob, "*.py") {
			continue
		}
		found++
		run, _ := j["run"].(string)
		stageFixed, _ := j["stage_fixed"].(bool)
		if !strings.Contains(run, "{staged_files}") || !stageFixed {
			t.Fatalf("bad python formatter hook: %v", j)
		}
		cmd := strings.ReplaceAll(run, "{staged_files}", shellSingleQuote(filepath.Base(selected)))
		if res := runStarterCmd(t, tmp, env, "sh", "-c", cmd); res.ExitCode != 0 {
			t.Fatalf("hook %q failed: %s%s", cmd, res.Stdout, res.Stderr)
		}
	}
	if found != 2 {
		t.Fatalf("expected 2 python format hooks, got %d", found)
	}
	gotSel, _ := os.ReadFile(selected)
	gotUnrel, _ := os.ReadFile(unrelated)
	if string(gotSel) != "import os\nimport sys\n\nx = 1\n" || string(gotUnrel) != src {
		t.Fatalf("sel=%q unrel=%q", string(gotSel), string(gotUnrel))
	}
	if _, err := os.Stat(filepath.Join(tmp, "injected")); err == nil {
		t.Fatal("command injection succeeded")
	}
	writeFile(t, tmp, filepath.Base(selected), "invalid (\n")
	if res := runStarterCmd(t, tmp, env, "mise", "run", "format"); res.ExitCode == 0 {
		t.Fatal("expected mise run format to fail on syntax error")
	}
}

func TestGoStagedFormatterPreservesUnselectedFiles(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	env := materializeStarter(t, tmp, "go", "")
	gci := testkit.RequireNativeBinary(t, "golangci-lint")
	env = testkit.PrependPath(env, filepath.Dir(gci))
	env = testkit.EnvWith(env, goToolCacheEnv(t, tmp)...)
	writeFile(t, tmp, "go.mod", "module example.com/fmttest\n\ngo 1.27\n")
	gciCfgBytes, err := os.ReadFile(filepath.Join(root, "skills/go/references/foundation/templates/golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(gciCfgBytes), "<import_path>") {
		t.Fatal("golangci.yml template must not contain <import_path>")
	}
	writeFile(t, tmp, ".golangci.yml", string(gciCfgBytes))
	selName := "chosen space ' ; $(touch injected).go"
	src := "package fmttest\nimport \"fmt\"\nfunc F(a int, b int){fmt.Println(a,b)}\n"
	selected := writeFile(t, tmp, selName, src)
	unrelated := writeFile(t, tmp, "unrelated.go", src)

	lh := readYAMLMap(t, filepath.Join(root, "skills/go/references/foundation/templates/lefthook.yml"))
	pc, _ := lh["pre-commit"].(map[string]any)
	jobs, _ := pc["jobs"].([]any)
	var goHook map[string]any
	for _, raw := range jobs {
		if j, ok := raw.(map[string]any); ok && j["name"] == "format Go" {
			goHook = j
			break
		}
	}
	run, _ := goHook["run"].(string)
	stageFixed, _ := goHook["stage_fixed"].(bool)
	if !strings.Contains(run, "{staged_files}") || !stageFixed {
		t.Fatalf("bad go hook: %v", goHook)
	}
	cmd := strings.ReplaceAll(run, "{staged_files}", shellSingleQuote(selName))
	if res := runStarterCmd(t, tmp, env, "sh", "-c", cmd); res.ExitCode != 0 {
		t.Fatalf("go hook failed: %s%s", res.Stdout, res.Stderr)
	}
	gotSel, _ := os.ReadFile(selected)
	gotUnrel, _ := os.ReadFile(unrelated)
	if string(gotSel) == src || string(gotUnrel) != src {
		t.Fatalf("sel changed=%v unrel unchanged=%v", string(gotSel) != src, string(gotUnrel) == src)
	}
	if _, err := os.Stat(filepath.Join(tmp, "injected")); err == nil {
		t.Fatal("command injection succeeded")
	}
}

func TestRepositoryLefthookFormattersPreserveUnselectedFiles(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	miseCfg := readTOMLMap(t, filepath.Join(root, "mise.toml"))
	tasks, _ := miseCfg["tasks"].(map[string]any)
	fmtTask, _ := tasks["format"].(map[string]any)
	fmtRuns, _ := fmtTask["run"].([]any)
	lh := readYAMLMap(t, filepath.Join(root, "lefthook.yml"))
	pc, _ := lh["pre-commit"].(map[string]any)
	jobs, _ := pc["jobs"].([]any)

	cases := []struct {
		kind, tool, matchKey, matchVal, relDir, selName, unrelName, src, cmdNeedle string
	}{
		{"go", "golangci-lint", "name", "format Go", "dot", "selected space ' ; $(touch injected).go", "unrelated.go", "package p\n\nvar x=1+2\n", "golangci-lint fmt"},
		{"python", "ruff", "glob", "**/*.py", "", "chosen space ' ; $(touch injected).py", "unrelated.py", "import os\nx=1\n", "ruff format"},
		{"lua", "stylua", "glob", "**/*.lua", "dot_config/nvim", "selected space.lua", "unrelated.lua", "local x={1,2,3}\n", "stylua "},
		{"shell", "shfmt", "name", "format shell scripts", "", "run_selected space ' ; $(touch injected).sh", "run_unrelated.sh", "#!/bin/sh\nprintf   '%s\\n'   hello\n", "shfmt "},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()
			if tc.kind == "go" {
				testkit.AcquireHeavy(t)
			}
			tmp := t.TempDir()
			env := materializeStarter(t, tmp, "mise.toml", "format")
			env = testkit.PrependPath(env, filepath.Dir(testkit.RequireNativeBinary(t, tc.tool)))
			targetDir := tmp
			if tc.relDir != "" {
				targetDir = filepath.Join(tmp, tc.relDir)
			}
			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.kind == "go" {
				copyFile(t, filepath.Join(root, "dot/.golangci.yml"), filepath.Join(targetDir, ".golangci.yml"))
				writeFile(t, targetDir, "go.mod", "module example.com/fixture\n\ngo 1.27\n")
				env = testkit.PrependPath(env, filepath.Dir(testkit.RequireNativeBinary(t, "go")))
				env = testkit.EnvWith(env, append([]string{"GOTOOLCHAIN=local"}, goToolCacheEnv(t, tmp)...)...)
			}
			selected := writeFile(t, targetDir, tc.selName, tc.src)
			unrelated := writeFile(t, targetDir, tc.unrelName, tc.src)

			var matched []map[string]any
			for _, raw := range jobs {
				j, _ := raw.(map[string]any)
				if s, ok := j[tc.matchKey].(string); ok && strings.Contains(s, tc.matchVal) {
					matched = append(matched, j)
				}
			}
			if len(matched) == 0 {
				t.Fatalf("no hook matched %s=%q", tc.matchKey, tc.matchVal)
			}
			for _, hook := range matched {
				run, _ := hook["run"].(string)
				stageFixed, _ := hook["stage_fixed"].(bool)
				if !strings.HasSuffix(run, " -- {staged_files}") || !stageFixed {
					t.Fatalf("bad hook %v", hook)
				}
				if tc.kind == "shell" {
					fileTypes, _ := hook["file_types"].([]any)
					if len(fileTypes) != 2 || fileTypes[0] != "text/x-sh" || fileTypes[1] != "text/x-shellscript" {
						t.Fatalf("shell file_types = %v, want [text/x-sh text/x-shellscript]", fileTypes)
					}
					if hook["exclude"] != "**/*.tmpl" {
						t.Fatalf("shell exclude = %v, want %q", hook["exclude"], "**/*.tmpl")
					}
					if _, hasGlob := hook["glob"]; hasGlob {
						t.Fatalf("shell hook must not hand-pick glob: %v", hook["glob"])
					}
				}
				hookDir := tmp
				if hookRoot, _ := hook["root"].(string); hookRoot != "" {
					hookDir = filepath.Join(tmp, filepath.FromSlash(hookRoot))
				}
				relArg, err := filepath.Rel(hookDir, selected)
				if err != nil {
					t.Fatal(err)
				}
				cmd := strings.ReplaceAll(run, "{staged_files}", shellSingleQuote(relArg))
				if res := runStarterCmd(t, hookDir, env, "sh", "-c", cmd); res.ExitCode != 0 {
					t.Fatalf("hook failed: %s%s", res.Stdout, res.Stderr)
				}
			}
			gotSel, _ := os.ReadFile(selected)
			gotUnrel, _ := os.ReadFile(unrelated)
			if string(gotSel) == tc.src || string(gotUnrel) != tc.src {
				t.Fatalf("sel changed=%v unrel unchanged=%v", string(gotSel) != tc.src, string(gotUnrel) == tc.src)
			}
			for _, injected := range []string{filepath.Join(tmp, "injected"), filepath.Join(targetDir, "injected")} {
				if _, err := os.Stat(injected); err == nil {
					t.Fatalf("command injection succeeded at %s", injected)
				}
			}
			if tc.cmdNeedle != "" {
				if tc.kind == "shell" {
					writeFile(t, tmp, "install.sh", tc.src)
					writeFile(t, tmp, "dot_local/bin/executable_nvim-tty", tc.src)
					writeFile(t, tmp, "dot_local/libexec/systemd/executable_fixture", tc.src)
				}
				var matchedCmds []string
				for _, raw := range fmtRuns {
					if s, ok := raw.(string); ok && strings.Contains(s, tc.cmdNeedle) {
						matchedCmds = append(matchedCmds, s)
					}
				}
				if len(matchedCmds) == 0 {
					t.Fatalf("no format command matched %q", tc.cmdNeedle)
				}
				for _, rawCmd := range matchedCmds {
					if res := runStarterCmd(t, tmp, env, "sh", "-c", rawCmd); res.ExitCode != 0 {
						t.Fatalf("format command %q failed: %s%s", rawCmd, res.Stdout, res.Stderr)
					}
				}
				gotUnrelAfter, _ := os.ReadFile(unrelated)
				if string(gotUnrelAfter) == tc.src {
					t.Fatalf("expected mise format to modify unrelated file for %s", tc.kind)
				}
			}
		})
	}
}

func TestTerraformFormatterForwardsFilesAndFailures(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	tmp := t.TempDir()
	env := materializeStarter(t, tmp, "terraform", "")
	py := testkit.RequireNativeBinary(t, "python3")
	binDir := filepath.Join(tmp, "bin")
	for _, name := range []string{"tofu", "dprint"} {
		shim := fmt.Sprintf("#!%s\nimport json, os, sys\nfrom pathlib import Path\nPath(%q).write_text(json.dumps(sys.argv[1:]))\nsys.exit(int(os.environ.get(%q, '0')))\n", py, name+"_args.json", strings.ToUpper(name)+"_EXIT")
		testkit.WriteExecutable(t, filepath.Join(binDir, name), shim, 0o755)
	}
	env = testkit.PrependPath(env, binDir)
	lh := readYAMLMap(t, filepath.Join(root, "skills/infra/references/opentofu/templates/lefthook.yml"))
	pc, _ := lh["pre-commit"].(map[string]any)
	jobs, _ := pc["jobs"].([]any)
	var tofuHook map[string]any
	for _, raw := range jobs {
		if j, ok := raw.(map[string]any); ok && j["name"] == "format OpenTofu" {
			tofuHook = j
			break
		}
	}
	if stageFixed, _ := tofuHook["stage_fixed"].(bool); !stageFixed {
		t.Fatal("tofu hook must set stage_fixed")
	}
	selected := "selected space.tf"
	run, _ := tofuHook["run"].(string)
	cmd := strings.ReplaceAll(run, "{staged_files}", shellSingleQuote(selected))
	if res := runStarterCmd(t, tmp, env, "sh", "-c", cmd); res.ExitCode != 0 {
		t.Fatalf("tofu hook failed: %s%s", res.Stdout, res.Stderr)
	}
	checkArgs := func(file string, want ...string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(tmp, file))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Fatalf("%s = %v, want %v", file, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s = %v, want %v", file, got, want)
			}
		}
	}
	checkArgs("tofu_args.json", "fmt", "--", selected)
	if res := runStarterCmd(t, tmp, env, "mise", "run", "format"); res.ExitCode != 0 {
		t.Fatalf("mise run format failed: %s%s", res.Stdout, res.Stderr)
	}
	checkArgs("tofu_args.json", "fmt", "-recursive")
	checkArgs("dprint_args.json", "fmt", "--allow-no-files")
	if res := runStarterCmd(t, tmp, testkit.EnvWith(env, "TOFU_EXIT=1"), "sh", "-c", cmd); res.ExitCode == 0 {
		t.Fatal("expected tofu hook failure to propagate")
	}
}

func TestStagedBetterleaksHookCatchesSecretAndPassesCleanDiff(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	lh := readYAMLMap(t, filepath.Join(root, "lefthook.yml"))
	pc, _ := lh["pre-commit"].(map[string]any)
	jobs, _ := pc["jobs"].([]any)
	cmdTmpl := ""
	for _, raw := range jobs {
		j, _ := raw.(map[string]any)
		if j["name"] != "safety checks" {
			continue
		}
		grp, _ := j["group"].(map[string]any)
		sub, _ := grp["jobs"].([]any)
		for _, sr := range sub {
			sj, _ := sr.(map[string]any)
			if sj["name"] == "check leaks (staged)" {
				cmdTmpl, _ = sj["run"].(string)
			}
		}
	}
	betterleaks := testkit.RequireNativeBinary(t, "betterleaks")
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitEnv := testkit.CleanGitEnv(tmp, filepath.Dir(betterleaks)+string(os.PathListSeparator)+os.Getenv("PATH"))
	if res := runStarterCmd(t, repo, gitEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	copyFile(t, filepath.Join(root, ".betterleaks.toml"), filepath.Join(repo, ".betterleaks.toml"))
	writeFile(t, repo, "clean space.txt", "hello world\n")
	if res := runStarterCmd(t, repo, gitEnv, "git", "add", "clean space.txt"); res.ExitCode != 0 {
		t.Fatalf("git add failed: %s", res.Stderr)
	}
	runHook := func() testkit.Result {
		staged := runStarterCmd(t, repo, gitEnv, "git", "diff", "--cached", "--name-only", "--diff-filter=ACMR")
		var quoted []string
		for _, name := range splitLines(staged.Stdout) {
			if name != "" {
				quoted = append(quoted, shellSingleQuote(name))
			}
		}
		cmd := strings.ReplaceAll(cmdTmpl, "{staged_files}", strings.Join(quoted, " "))
		return runStarterCmd(t, repo, gitEnv, "sh", "-c", cmd)
	}
	if res := runHook(); res.ExitCode != 0 {
		t.Fatalf("clean staged scan failed: %s%s", res.Stdout, res.Stderr)
	}
	fakeTok := "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
	writeFile(t, repo, "leak.txt", "TOKEN="+fakeTok+"\n")
	if res := runStarterCmd(t, repo, gitEnv, "git", "add", "leak.txt"); res.ExitCode != 0 {
		t.Fatalf("git add leak failed: %s", res.Stderr)
	}
	leakRes := runHook()
	if leakRes.ExitCode == 0 || strings.Contains(leakRes.Stdout+leakRes.Stderr, fakeTok) {
		t.Fatalf("expected staged leak failure without disclosing secret: %+v", leakRes)
	}
	if res := runStarterCmd(t, repo, gitEnv, "git", "reset", "-q", "HEAD", "--", "leak.txt"); res.ExitCode != 0 {
		t.Fatalf("git reset leak.txt failed: %s", res.Stderr)
	}

	// Secrets in files marked `-diff` via .gitattributes and NUL-byte binary files must still be caught.
	writeFile(t, repo, ".gitattributes", "*.env -diff\n")
	writeFile(t, repo, "secret.env", "TOKEN="+fakeTok+"\n")
	writeFile(t, repo, "blob.bin", "\x00TOKEN="+fakeTok+"\n")
	if res := runStarterCmd(t, repo, gitEnv, "git", "add", ".gitattributes", "secret.env", "blob.bin"); res.ExitCode != 0 {
		t.Fatalf("git add binary/nodiff failed: %s", res.Stderr)
	}
	// Overwrite working tree with clean bytes without re-staging: hook must scan the staged index.
	writeFile(t, repo, "secret.env", "CLEAN=1\n")
	writeFile(t, repo, "blob.bin", "\x00CLEAN=1\n")
	binRes := runHook()
	if binRes.ExitCode == 0 || !strings.Contains(binRes.Stdout+binRes.Stderr, "leaks found: 2") || strings.Contains(binRes.Stdout+binRes.Stderr, fakeTok) {
		t.Fatalf("expected both -diff and NUL-byte staged secrets to be caught without disclosure: %+v", binRes)
	}
}
