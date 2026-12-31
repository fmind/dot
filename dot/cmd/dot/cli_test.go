package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/testkit"
)

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

func TestRunCLIInProcess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DOT_CONFIG_PATH", "")

	execCLI := func(args ...string) (string, string, int) {
		t.Helper()
		var out, errBuf bytes.Buffer
		code := runCLI(append([]string{"dot"}, args...), strings.NewReader(""), &out, &errBuf)
		return out.String(), errBuf.String(), code
	}

	if out, errOut, code := execCLI("--version"); code != 0 || !strings.HasPrefix(out, "dot version ") || errOut != "" {
		t.Fatalf("--version = (%q, %q, %d)", out, errOut, code)
	}
	origVer := version
	t.Cleanup(func() { version = origVer })
	version = "v9.9.9"
	if got := effectiveVersion(); got != "9.9.9" {
		t.Fatalf("effectiveVersion(v9.9.9) = %q, want 9.9.9", got)
	}
	version = "bad ver"
	if got := effectiveVersion(); got != defaultVersion {
		t.Fatalf("effectiveVersion(invalid) = %q, want %q", got, defaultVersion)
	}
	version = origVer
	if out, _, code := execCLI("--help"); code != 0 || !strings.Contains(out, "config") {
		t.Fatalf("--help = (%q, %d)", out, code)
	}

	cfgOut, _, code := execCLI("config", "--no-color", "--json")
	if code != 0 {
		t.Fatalf("config --json exit %d", code)
	}
	var cfgDoc map[string]any
	if err := json.Unmarshal([]byte(cfgOut), &cfgDoc); err != nil || cfgDoc["source"] != "defaults" {
		t.Fatalf("unexpected config json: %v %s", err, cfgOut)
	}

	usageCases := [][]string{
		{"--unknown-flag"},
		{"--version", "extra"},
		{"-V", "extra"},
		{"context", "--version"},
		{"context", "a", "b"},
		{"context", "-p", ".", "."},
		{"context", "--quiet", "--details"},
		{"doctor", "unexpected"},
		{"config", "unexpected"},
		{"nonexistent"},
		{"check"},
		{"gws"},
		{"harness"},
		{"login"},
		{"review"},
		{"trust", "list", "extra"},
		{"trust", "prune", "extra"},
	}
	for _, args := range usageCases {
		out, _, rc := execCLI(args...)
		if rc != 2 || out != "" {
			t.Fatalf("dot %v = (%q, %d), want empty/2", args, out, rc)
		}
	}

	// Usage error with --json exits 2 with empty stdout and structured JSON error envelope on stderr.
	usageOut, usageErr, usageRC := execCLI("config", "--json", "unexpected")
	if usageRC != 2 || usageOut != "" {
		t.Fatalf("config --json unexpected = (%q, %q, %d), want empty/2", usageOut, usageErr, usageRC)
	}
	var usageEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(usageErr), &usageEnv); err != nil || usageEnv.ErrorCode != "usage_error" || usageEnv.Message == "" {
		t.Fatalf("unexpected usage error envelope: %v %+v (%q)", err, usageEnv, usageErr)
	}

	// Operational error with --json exits 1 with structured JSON error envelope on stderr.
	missingCfg := filepath.Join(t.TempDir(), "missing.yaml")
	opOut, opErr, opRC := execCLI("config", "--config", missingCfg, "--json")
	if opRC != 1 || opOut != "" {
		t.Fatalf("config missing --json = (%q, %q, %d), want empty/1", opOut, opErr, opRC)
	}
	var opEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(opErr), &opEnv); err != nil || opEnv.ErrorCode != "not_found" {
		t.Fatalf("unexpected not_found error envelope: %v %+v (%q)", err, opEnv, opErr)
	}

	// Later --json=false overrides earlier --json and emits plain-text usage error.
	jfOut, jfErr, jfRC := execCLI("config", "--json", "--json=false", "unexpected")
	if jfRC != 2 || jfOut != "" || !strings.HasPrefix(jfErr, "dot: ") || strings.HasPrefix(strings.TrimSpace(jfErr), "{") {
		t.Fatalf("config --json --json=false unexpected = (%q, %q, %d), want plain-text exit 2", jfOut, jfErr, jfRC)
	}

	// status --json on a non-git directory emits structured JSON error envelope on stderr.
	plainDir := t.TempDir()
	stOut, stErr, stRC := execCLI("status", "--json", plainDir)
	if stRC != 1 || stOut != "" {
		t.Fatalf("status --json non-git = (%q, %q, %d), want empty/1", stOut, stErr, stRC)
	}
	var stEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(stErr), &stEnv); err != nil || stEnv.ErrorCode != "not_git_work_tree" {
		t.Fatalf("status --json non-git error envelope = %v %+v (%q)", err, stEnv, stErr)
	}

	// Text mode prints recovery hints for NotGitWorkTreeError and CodedError.
	txOut, txErr, txRC := execCLI("status", plainDir)
	if txRC != 1 || txOut != "" || !strings.Contains(txErr, "hint: Run inside a Git repository") {
		t.Fatalf("status text non-git = (%q, %q, %d), want hint on stderr", txOut, txErr, txRC)
	}
	if got := textHintFor(errs.NewNotFound("missing", "Try again.")); got != "Try again." {
		t.Fatalf("textHintFor(CodedError) = %q, want %q", got, "Try again.")
	}

	for _, tc := range []struct {
		err      error
		exitCode int
		want     string
	}{
		{context.DeadlineExceeded, 1, "timeout"},
		{&errs.TimeoutError{Command: "git"}, 1, "timeout"},
		{&errs.NotGitWorkTreeError{Path: "/tmp"}, 1, "not_git_work_tree"},
		{errs.NewUsage("bad"), 2, "usage_error"},
	} {
		if got, _ := errorEnvelopeFor(tc.err, tc.exitCode); got != tc.want {
			t.Fatalf("errorEnvelopeFor(%v, %d) = %q, want %q", tc.err, tc.exitCode, got, tc.want)
		}
	}

	// Broken stdout pipe (EPIPE) maps to exit 0.
	if rc := runCLI([]string{"dot", "config", "--no-color"}, strings.NewReader(""), errWriter{syscall.EPIPE}, &bytes.Buffer{}); rc != 0 {
		t.Fatalf("EPIPE exit = %d, want 0", rc)
	}

	// Flag values resembling -j must not falsely switch error output to JSON.
	valOut, valErr, valRC := execCLI("context", "--project", "-j")
	if valRC != 1 || valOut != "" || strings.HasPrefix(strings.TrimSpace(valErr), "{") {
		t.Fatalf("context --project -j = (%q, %q, %d), want plain-text exit 1", valOut, valErr, valRC)
	}

	// End-to-end JSON paths for trust, pull, doctor, and context.
	if out, errOut, rc := execCLI("trust", "--json", "list"); rc != 0 || errOut != "" || !strings.Contains(out, `"mode":"list"`) {
		t.Fatalf("trust --json list = (%q, %q, %d)", out, errOut, rc)
	}
	if out, errOut, rc := execCLI("trust", "ls", "--json"); rc != 0 || errOut != "" || !strings.Contains(out, `"mode":"list"`) {
		t.Fatalf("trust ls --json = (%q, %q, %d)", out, errOut, rc)
	}
	if out, errOut, rc := execCLI("trust", "prune", "--dry-run", "--json"); rc != 0 || errOut != "" || !strings.Contains(out, `"mode":"dry_run"`) {
		t.Fatalf("trust prune --dry-run --json = (%q, %q, %d)", out, errOut, rc)
	}
	// Parent --dry-run/-n before prune must stay dry-run and leave harness files untouched.
	piTrust := filepath.Join(home, ".pi", "agent", "trust.json")
	if err := os.MkdirAll(filepath.Dir(piTrust), 0o700); err != nil {
		t.Fatal(err)
	}
	wantPiTrust := "{\"/nonexistent/stale\":true}\n"
	if err := os.WriteFile(piTrust, []byte(wantPiTrust), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"trust", "--dry-run", "prune", "--json"},
		{"trust", "-n", "prune", "--json"},
	} {
		out, errOut, rc := execCLI(args...)
		if rc != 0 || errOut != "" || !strings.Contains(out, `"mode":"dry_run"`) {
			t.Fatalf("dot %v = (%q, %q, %d), want dry_run/0", args, out, errOut, rc)
		}
		got, err := os.ReadFile(piTrust)
		if err != nil || string(got) != wantPiTrust {
			t.Fatalf("dot %v mutated %s: got %q (err=%v), want %q", args, piTrust, string(got), err, wantPiTrust)
		}
	}
	_ = os.Remove(piTrust)
	if out, errOut, rc := execCLI("pull", "--json"); rc != 0 || errOut != "" || !strings.Contains(out, `"passed":true`) {
		t.Fatalf("pull --json = (%q, %q, %d)", out, errOut, rc)
	}
	if out, errOut, rc := execCLI("doctor", "--json"); (rc != 0 && rc != 1) || errOut != "" || !strings.Contains(out, `"checks"`) {
		t.Fatalf("doctor --json = (%q, %q, %d)", out, errOut, rc)
	}
	if out, errOut, rc := execCLI("context", plainDir, "--json"); rc != 0 || errOut != "" || !strings.Contains(out, `"budgets"`) {
		t.Fatalf("context <dir> --json = (%q, %q, %d)", out, errOut, rc)
	}

	// DOT_CONFIG_PATH pointing at missing file does not break config-free commands or explicit-path status.
	gitDir := filepath.Join(t.TempDir(), "sample-repo")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	initCmd := exec.CommandContext(t.Context(), "git", "init", "-q", "-b", "main")
	initCmd.Dir = gitDir
	initCmd.Env = testkit.CleanGitEnv(home, "")
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init failed: %v\n%s", err, out)
	}
	t.Setenv("DOT_CONFIG_PATH", missingCfg)
	if out, errOut, rc := execCLI("doctor", "--json"); (rc != 0 && rc != 1) || errOut != "" || !strings.Contains(out, `"checks"`) {
		t.Fatalf("DOT_CONFIG_PATH=missing doctor = (%q, %q, %d)", out, errOut, rc)
	}
	if out, errOut, rc := execCLI("context", "--json", "--project", plainDir); rc != 0 || errOut != "" || !strings.Contains(out, `"passed":true`) {
		t.Fatalf("DOT_CONFIG_PATH=missing context = (%q, %q, %d)", out, errOut, rc)
	}
	if out, errOut, rc := execCLI("status", "--json", gitDir); rc != 0 || errOut != "" || !strings.Contains(out, `"repositories"`) {
		t.Fatalf("DOT_CONFIG_PATH=missing status <repo> = (%q, %q, %d), want 0", out, errOut, rc)
	}
	// Missing config fails closed on commands that read dot.yaml.
	if out, errOut, rc := execCLI("status", "--config", missingCfg, "--json"); rc != 1 || out != "" || !strings.Contains(errOut, `"not_found"`) {
		t.Fatalf("status --config missing = (%q, %q, %d), want exit 1 not_found", out, errOut, rc)
	}
	// Explicit empty --config="" overrides DOT_CONFIG_PATH for privacy.
	if out, errOut, rc := execCLI("privacy", "--config=", "--json", plainDir); rc != 0 || errOut != "" || !strings.Contains(out, `"passed":true`) {
		t.Fatalf("privacy --config= <dir> = (%q, %q, %d), want 0", out, errOut, rc)
	}
	t.Setenv("DOT_CONFIG_PATH", "")

	// dot config --config /abs/dot.yaml works when HOME is unset.
	absCfg := filepath.Join(t.TempDir(), "abs.yaml")
	if err := os.WriteFile(absCfg, []byte("pull:\n  directories: [~/code]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", "")
	if out, errOut, rc := execCLI("config", "--config", absCfg); rc != 0 || errOut != "" || !strings.Contains(out, absCfg) {
		t.Fatalf("config --config abs without HOME = (%q, %q, %d)", out, errOut, rc)
	}
	if out, errOut, rc := execCLI("config", "--config", absCfg, "--json"); rc != 0 || errOut != "" || !strings.Contains(out, `"source":"file"`) {
		t.Fatalf("config --config abs --json without HOME = (%q, %q, %d)", out, errOut, rc)
	}
	t.Setenv("HOME", home)
}

func TestMainDocMatchesRegisteredCommands(t *testing.T) {
	t.Parallel()
	mainSrc, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	cmdLineRe := regexp.MustCompile(`(?m)^//\t([a-z][a-z0-9-]*)\s{2,}`)
	docMatches := cmdLineRe.FindAllStringSubmatch(string(mainSrc), -1)
	docCommands := make([]string, 0, len(docMatches))
	for _, m := range docMatches {
		docCommands = append(docCommands, m[1])
	}
	cmdCallRe := regexp.MustCompile(`(?m)^\t{3}([a-z][a-z0-9-]*)Cmd\(`)
	liveMatches := cmdCallRe.FindAllStringSubmatch(string(mainSrc), -1)
	liveCommands := make([]string, 0, len(liveMatches))
	for _, m := range liveMatches {
		liveCommands = append(liveCommands, m[1])
	}
	slices.Sort(docCommands)
	slices.Sort(liveCommands)
	if len(liveCommands) == 0 || !slices.Equal(docCommands, liveCommands) {
		t.Fatalf("cmd/dot/main.go doc commands %v != registered commands %v", docCommands, liveCommands)
	}
}
