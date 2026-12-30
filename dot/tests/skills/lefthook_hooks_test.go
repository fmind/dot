package skills_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func flattenLefthookJobs(rawJobs []any, parentGlob, parentRoot string) []map[string]any {
	var out []map[string]any
	for _, raw := range rawJobs {
		j, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		glob := parentGlob
		if s, ok := j["glob"].(string); ok && s != "" {
			glob = s
		}
		root := parentRoot
		if s, ok := j["root"].(string); ok && s != "" {
			root = s
		}
		if grp, ok := j["group"].(map[string]any); ok {
			sub, _ := grp["jobs"].([]any)
			out = append(out, flattenLefthookJobs(sub, glob, root)...)
			continue
		}
		cloned := maps.Clone(j)
		if glob != "" {
			cloned["glob"] = glob
		}
		if root != "" {
			cloned["root"] = root
		}
		out = append(out, cloned)
	}
	return out
}

func TestStagedBetterleaksHookCatchesSecretAndPassesCleanDiff(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	lh := testkit.ReadYAMLMap(t, filepath.Join(root, "lefthook.yml"))
	pc, _ := lh["pre-commit"].(map[string]any)
	jobs, _ := pc["jobs"].([]any)
	cmdTmpl := ""
	var checksParallel bool
	for _, j := range flattenLefthookJobs(jobs, "", "") {
		name, _ := j["name"].(string)
		run, _ := j["run"].(string)
		if name == "skill contracts" || strings.Contains(run, "skill-contracts") {
			t.Fatalf("pre-commit must not run skill-contracts (runs in pre-push mise run test): %v", j)
		}
	}
	for _, raw := range jobs {
		j, _ := raw.(map[string]any)
		if j["name"] != "check" {
			continue
		}
		grp, _ := j["group"].(map[string]any)
		checksParallel, _ = grp["parallel"].(bool)
		sub, _ := grp["jobs"].([]any)
		for _, sr := range sub {
			sj, _ := sr.(map[string]any)
			if sj["name"] == "leaks" {
				cmdTmpl, _ = sj["run"].(string)
			}
		}
	}
	if !checksParallel {
		t.Fatal("lefthook.yml check group must set parallel: true")
	}
	const wantCmd = "betterleaks fs --config .betterleaks.toml -l warn --redact=100 --no-banner -- {staged_files}"
	if cmdTmpl != wantCmd {
		t.Fatalf("leaks run = %q, want %q", cmdTmpl, wantCmd)
	}
	betterleaks := testkit.RequireNativeBinary(t, "betterleaks")
	lefthook := testkit.RequireNativeBinary(t, "lefthook")
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	pathEnv := filepath.Dir(lefthook) + string(os.PathListSeparator) + filepath.Dir(betterleaks) + string(os.PathListSeparator) + os.Getenv("PATH")
	gitEnv := testkit.CleanGitEnv(tmp, pathEnv)
	if res := runStarterCmd(t, repo, gitEnv, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	for _, args := range [][]string{
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
	} {
		if res := runStarterCmd(t, repo, gitEnv, "git", args...); res.ExitCode != 0 {
			t.Fatalf("git %v failed: %s", args, res.Stderr)
		}
	}
	testkit.CopyFile(t, filepath.Join(root, ".betterleaks.toml"), filepath.Join(repo, ".betterleaks.toml"))
	testkit.CopyFile(t, filepath.Join(root, "lefthook.yml"), filepath.Join(repo, "lefthook.yml"))
	writeFile(t, repo, "init.txt", "init\n")
	if res := runStarterCmd(t, repo, gitEnv, "git", "add", "init.txt"); res.ExitCode != 0 {
		t.Fatalf("git add init.txt failed: %s", res.Stderr)
	}
	if res := runStarterCmd(t, repo, gitEnv, "git", "-c", "commit.gpgsign=false", "commit", "-qm", "init"); res.ExitCode != 0 {
		t.Fatalf("git commit init failed: %s", res.Stderr)
	}
	writeFile(t, repo, "clean space.txt", "hello world\n")
	if res := runStarterCmd(t, repo, gitEnv, "git", "add", "clean space.txt"); res.ExitCode != 0 {
		t.Fatalf("git add failed: %s", res.Stderr)
	}
	runHook := func() testkit.Result {
		return runStarterCmd(t, repo, gitEnv, lefthook, "run", "pre-commit", "--no-auto-install", "--job", "leaks")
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
	for name, want := range map[string]string{
		"secret.env": "CLEAN=1\n",
		"blob.bin":   "\x00CLEAN=1\n",
	} {
		got, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			t.Fatalf("read %s after hook: %v", name, err)
		}
		if string(got) != want {
			t.Fatalf("%s after hook = %q, want %q (unstaged edit not restored)", name, string(got), want)
		}
	}
}

func TestBetterleaksTemplatePrefilterSkipsSiteAndDist(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	betterleaks := testkit.RequireNativeBinary(t, "betterleaks")
	tmp := t.TempDir()
	base, err := os.ReadFile(filepath.Join(root, "skills/code-security/templates/betterleaks.toml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(base) + "\n[[rules]]\nid = \"fixture\"\ndescription = \"Synthetic\"\nregex = \"fixture-credential-[0-9]+\"\n"
	writeFile(t, tmp, ".betterleaks.toml", cfg)
	writeFile(t, tmp, "site/built.html", "fixture-credential-11111\n")
	writeFile(t, tmp, "dist/out.txt", "fixture-credential-22222\n")
	writeFile(t, tmp, "infra/.terraform/providers/fake.txt", "fixture-credential-44444\n")
	env := testkit.CleanGitEnv(tmp, filepath.Dir(betterleaks)+string(os.PathListSeparator)+"/usr/bin:/bin")
	if res := runStarterCmd(t, tmp, env, "git", "init", "-q"); res.ExitCode != 0 {
		t.Fatalf("git init failed: %s", res.Stderr)
	}
	if res := runStarterCmd(t, tmp, env, betterleaks, "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner"); res.ExitCode != 0 {
		t.Fatalf("expected site/, dist/, and nested .terraform/ skipped by prefilter, got: %+v", res)
	}
	writeFile(t, tmp, ".cache/leak.txt", "fixture-credential-33333\n")
	if res := runStarterCmd(t, tmp, env, betterleaks, "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner"); res.ExitCode == 0 {
		t.Fatalf("expected .cache/ NOT skipped by prefilter, got exit 0: %+v", res)
	}
}
