package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

func newCommand(stdin io.Reader, stdout, stderr io.Writer, unknownCmd *string, flags *runFlags) *cli.Command {
	return newCommandWithExit(stdin, stdout, stderr, unknownCmd, flags, nil)
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runCLIWithExit(args, stdin, stdout, stderr, nil)
}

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
		{"context", "-V"},
		{"context", "a", "b"},
		{"context", "-p", ".", "."},
		{"doctor", "--version"},
		{"sync", "--version"},
		{"sync", "--dry-run", "--check"},
		{"sync", "--dry-run", "--diff"},
		{"nonexistent"},
		{"check"},
		{"check", "bogus"},
		{"check", "mise", "extra"},
		{"check", "skill"},
		{"check", "diff", "--base", "-bad"},
		{"check", "diff", "a", "b"},
		{"login", "bogus"},
		{"context", "--quiet", "--details"},
		{"doctor", "--headroom", "--fix"},
		{"doctor", "--details"},
		{"doctor", "--headroom", "--details", "--quiet"},
		{"config", "unexpected"},
		{"config", "show", "--check"},
		{"config", "show", "extra"},
		{"review", "--mode", "bogus", "--model", "gemini-helium"},
		{"review", "--model", "gemini-helium", "--effort", "bogus"},
		{"review", "--model", "gemini-helium-medium", "--effort", "medium"},
		{"review", "--base", "-bad"},
		{"review", "--mode", "factcheck", "--base", "main", "--extract", "/tmp/x.md"},
		{"status", "--needs-attention"},
		{"sync", "--diff", "--quiet"},
		{"sync", "-c", "/tmp/x.yaml"},
		{"sync", "completions", "extra"},
		{"sync", "completions", "--dry-run"},
		{"sync", "completions", "-c", "/tmp/x.yaml"},
		{"context", "-c", "/tmp/x.yaml"},
		{"secret", "-c", "/tmp/x.yaml", "list"},
		{"check", "mise", "-c", "/tmp/x.yaml"},
		{"check", "diff", "-c", "/tmp/x.yaml"},
		{"check", "skill", "-c", "/tmp/x.yaml", "."},
		{"tool"},
		{"tool", "bogus"},
		{"tool", "github"},
		{"tool", "github", "bogus"},
		{"tool", "gws"},
		{"tool", "gws", "bogus"},
		{"tool", "mail"},
		{"tool", "mise"},
		{"trust", "--check"},
		{"trust", "--list"},
		{"trust", "--prune"},
		{"trust", "check", "--dry-run"},
		{"trust", "check", "all"},
		{"trust", "list", "--dry-run"},
		{"trust", "list", "extra"},
		{"trust", "prune", "extra"},
	}
	for _, args := range usageCases {
		out, _, rc := execCLI(args...)
		if rc != 2 || out != "" {
			t.Fatalf("dot %v = (%q, %d), want empty/2", args, out, rc)
		}
	}

	// Explicit subcommand --no-color=false overrides root --no-color.
	var out, errBuf bytes.Buffer
	if rc := runCLI([]string{"dot", "--no-color", "config", "--no-color=false", "--json"}, strings.NewReader(""), &out, &errBuf); rc != 0 {
		t.Fatalf("subcommand --no-color=false exit = %d, stderr = %s", rc, errBuf.String())
	}

	// Clean skill directory passes `dot check skill --json` with compact pipe JSON.
	skillDir := t.TempDir()
	skillOut, _, skillRC := execCLI("check", "skill", "--json", skillDir)
	if skillRC != 0 || !strings.Contains(skillOut, `"finding_count":0`) || strings.Contains(strings.TrimSpace(skillOut), "\n") {
		t.Fatalf("check skill clean = (%q, %d), want compact JSON with finding_count:0 / exit 0", skillOut, skillRC)
	}

	// Skill directory with a symlink finding still reports JSON on stdout and empty stderr (SilentExitError).
	findingDir := t.TempDir()
	if err := os.Symlink(filepath.Join(findingDir, "missing"), filepath.Join(findingDir, "link")); err != nil {
		t.Fatal(err)
	}
	findOut, findErr, findRC := execCLI("check", "skill", "--json", findingDir)
	if findRC != 1 || findOut == "" || findErr != "" {
		t.Fatalf("check skill finding = (%q, %q, %d), want stdout JSON / empty stderr / exit 1", findOut, findErr, findRC)
	}

	// Usage error with --json exits 2 with empty stdout and structured JSON error envelope on stderr.
	usageOut, usageErr, usageRC := execCLI("config", "--json", "unexpected")
	if usageRC != 2 || usageOut != "" {
		t.Fatalf("config --json unexpected = (%q, %q, %d), want empty/2", usageOut, usageErr, usageRC)
	}
	var usageEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(usageErr), &usageEnv); err != nil || usageEnv.ErrorCode != "usage_error" || usageEnv.Message == "" || usageEnv.Hint == "" {
		t.Fatalf("unexpected usage error envelope: %v %+v (%q)", err, usageEnv, usageErr)
	}

	// Pre-report operational error with --json exits 1 with empty stdout and structured JSON error envelope on stderr.
	missingCfg := filepath.Join(t.TempDir(), "missing.yaml")
	opOut, opErr, opRC := execCLI("config", "--config", missingCfg, "--json")
	if opRC != 1 || opOut != "" {
		t.Fatalf("config missing --json = (%q, %q, %d), want empty/1", opOut, opErr, opRC)
	}
	var opEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(opErr), &opEnv); err != nil || opEnv.ErrorCode != "not_found" || opEnv.Message == "" {
		t.Fatalf("unexpected not_found error envelope: %v %+v (%q)", err, opEnv, opErr)
	}

	// Combined short flags -q -j emit structured JSON error envelope on stderr.
	qjOut, qjErr, qjRC := execCLI("doctor", "-q", "-j", "unexpected")
	if qjRC != 2 || qjOut != "" {
		t.Fatalf("doctor -q -j unexpected = (%q, %q, %d), want empty/2", qjOut, qjErr, qjRC)
	}
	var qjEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(qjErr), &qjEnv); err != nil || qjEnv.ErrorCode != "usage_error" {
		t.Fatalf("doctor -q -j unexpected error envelope = %v %+v (%q)", err, qjEnv, qjErr)
	}

	// Later --json=false overrides earlier --json and emits plain-text usage error.
	jfOut, jfErr, jfRC := execCLI("config", "--json", "--json=false", "unexpected")
	if jfRC != 2 || jfOut != "" || !strings.HasPrefix(jfErr, "dot: ") || strings.HasPrefix(strings.TrimSpace(jfErr), "{") {
		t.Fatalf("config --json --json=false unexpected = (%q, %q, %d), want plain-text exit 2", jfOut, jfErr, jfRC)
	}

	// Unrecognized single-dash flag containing 'j' must emit plain-text usage error, not JSON.
	fjOut, fjErr, fjRC := execCLI("context", "-foojet")
	if fjRC != 2 || fjOut != "" || !strings.HasPrefix(fjErr, "dot: ") || strings.HasPrefix(strings.TrimSpace(fjErr), "{") {
		t.Fatalf("context -foojet = (stdout=%q, stderr=%q, rc=%d), want plain-text exit 2", fjOut, fjErr, fjRC)
	}

	// status --json on a non-git directory emits structured JSON error envelope on stderr with empty stdout.
	plainDir := t.TempDir()
	stOut, stErr, stRC := execCLI("status", "--json", plainDir)
	if stRC != 1 || stOut != "" {
		t.Fatalf("status --json non-git = (%q, %q, %d), want empty/1", stOut, stErr, stRC)
	}
	var stEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(stErr), &stEnv); err != nil || stEnv.ErrorCode != "not_git_work_tree" {
		t.Fatalf("status --json non-git error envelope = %v %+v (%q)", err, stEnv, stErr)
	}

	// Text mode also prints recovery hints for NotGitWorkTreeError and CodedError.
	txOut, txErr, txRC := execCLI("status", plainDir)
	if txRC != 1 || txOut != "" || !strings.Contains(txErr, "hint: Run inside a Git repository") {
		t.Fatalf("status text non-git = (%q, %q, %d), want hint on stderr", txOut, txErr, txRC)
	}
	if got := textHintFor(errs.NewNotFound("missing", "Try again.")); got != "Try again." {
		t.Fatalf("textHintFor(CodedError) = %q, want %q", got, "Try again.")
	}

	// errorEnvelopeFor maps typed errors and context deadlines to stable snake_case error codes.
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

	// Uniform --json flag conflicts and end-to-end JSON paths.
	for _, args := range [][]string{{"login", "--json"}, {"sync", "--diff", "--json"}} {
		jOut, jErr, jRC := execCLI(args...)
		if jRC != 2 || jOut != "" {
			t.Fatalf("dot %v = (%q, %q, %d), want empty/2", args, jOut, jErr, jRC)
		}
		var env report.ErrorEnvelope
		if err := json.Unmarshal([]byte(jErr), &env); err != nil || env.ErrorCode != "usage_error" {
			t.Fatalf("dot %v error envelope = %v %+v (%q)", args, err, env, jErr)
		}
	}
	loginDryOut, loginDryErr, loginDryRC := execCLI("login", "gcp", "--dry-run", "--json")
	if loginDryRC != 0 || loginDryErr != "" || !strings.Contains(loginDryOut, `"mode":"dry_run"`) {
		t.Fatalf("login gcp --dry-run --json = (%q, %q, %d)", loginDryOut, loginDryErr, loginDryRC)
	}
	syncSrc := t.TempDir()
	if err := os.MkdirAll(filepath.Join(syncSrc, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	syncOut, syncErr, syncRC := execCLI("sync", "--check", "--json", "--source", syncSrc)
	if syncRC != 0 || syncErr != "" || !strings.Contains(syncOut, `"mode":"check"`) {
		t.Fatalf("sync --check --json = (%q, %q, %d)", syncOut, syncErr, syncRC)
	}
	syncDryOut, syncDryErr, syncDryRC := execCLI("sync", "--dry-run", "--json", "--source", syncSrc)
	if syncDryRC != 0 || syncDryErr != "" || !strings.Contains(syncDryOut, `"mode":"dry_run"`) {
		t.Fatalf("sync --dry-run --json = (%q, %q, %d)", syncDryOut, syncDryErr, syncDryRC)
	}
	trustDir := t.TempDir()
	trustOut, trustErr, trustRC := execCLI("trust", "check", "--json", trustDir)
	if trustRC != 1 || trustErr != "" || !strings.Contains(trustOut, `"mode":"check"`) {
		t.Fatalf("trust check --json = (%q, %q, %d)", trustOut, trustErr, trustRC)
	}

	// dot review defaults to text errors, while --json/-j emits structured JSON error envelopes.
	for _, args := range [][]string{{"review", "--base", "-bad"}, {"review", "--mode", "bogus", "--model", "gemini-helium"}} {
		rOut, rErr, rRC := execCLI(args...)
		if rRC != 2 || rOut != "" || !strings.HasPrefix(rErr, "dot: ") || strings.HasPrefix(strings.TrimSpace(rErr), "{") {
			t.Fatalf("dot %v = (%q, %q, %d), want plain-text exit 2", args, rOut, rErr, rRC)
		}
		jrOut, jrErr, jrRC := execCLI(append(slices.Clone(args), "--json")...)
		if jrRC != 2 || jrOut != "" {
			t.Fatalf("dot %v --json = (%q, %q, %d), want empty/2", args, jrOut, jrErr, jrRC)
		}
		var env report.ErrorEnvelope
		if err := json.Unmarshal([]byte(jrErr), &env); err != nil || env.ErrorCode != "usage_error" || env.Message == "" {
			t.Fatalf("dot %v --json review error envelope = %v %+v (%q)", args, err, env, jrErr)
		}
	}
	// Short -j flag also enables JSON error envelopes on dot review.
	rjOut, rjErr, rjRC := execCLI("review", "-j", "--fail-on", "bogus")
	if rjRC != 2 || rjOut != "" {
		t.Fatalf("review -j --fail-on bogus = (%q, %q, %d), want empty/2", rjOut, rjErr, rjRC)
	}
	var rjEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(rjErr), &rjEnv); err != nil || rjEnv.ErrorCode != "usage_error" {
		t.Fatalf("review -j --fail-on bogus envelope = %v %+v (%q)", err, rjEnv, rjErr)
	}

	// Unknown flag followed by --json still emits structured JSON error envelope on stderr.
	ordOut, ordErr, ordRC := execCLI("doctor", "--unknown-flag", "--json")
	if ordRC != 2 || ordOut != "" {
		t.Fatalf("doctor --unknown-flag --json = (%q, %q, %d), want empty/2", ordOut, ordErr, ordRC)
	}
	var ordEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(ordErr), &ordEnv); err != nil || ordEnv.ErrorCode != "usage_error" {
		t.Fatalf("doctor --unknown-flag --json error envelope = %v %+v (%q)", err, ordEnv, ordErr)
	}

	// --json consumed as value of --config or on root --version must emit plain-text usage error.
	for _, args := range [][]string{
		{"--config", "--json", "--unknown-flag"},
		{"--version", "--json"},
		{"--version", "doctor", "--json"},
		{"--version", "review"},
	} {
		pOut, pErr, pRC := execCLI(args...)
		if pRC != 2 || pOut != "" || !strings.HasPrefix(pErr, "dot: ") || strings.HasPrefix(strings.TrimSpace(pErr), "{") {
			t.Fatalf("dot %v = (stdout=%q, stderr=%q, rc=%d), want plain-text exit 2", args, pOut, pErr, pRC)
		}
	}

	// dot pull --json emits structured JSON envelope on stdout.
	pullOut, pullErr, pullRC := execCLI("pull", "--json")
	if pullRC != 0 || pullErr != "" {
		t.Fatalf("pull --json = (%q, %q, %d)", pullOut, pullErr, pullRC)
	}
	var pullDoc struct {
		Passed bool `json:"passed"`
	}
	if err := json.Unmarshal([]byte(pullOut), &pullDoc); err != nil || !pullDoc.Passed {
		t.Fatalf("unexpected pull --json payload: err=%v raw=%q", err, pullOut)
	}

	// Explicit --config on explicit-path pull fails closed when missing.
	pRepo := t.TempDir()
	if pOut, pErr, pRC := execCLI("pull", "-c", missingCfg, pRepo); pRC != 1 || pOut != "" || !strings.Contains(pErr, "missing.yaml") {
		t.Fatalf("pull -c missing <repo> = (%q, %q, %d), want exit 1 mentioning missing.yaml", pOut, pErr, pRC)
	}

	// DOT_CONFIG_PATH pointing at missing file does not break config-free sync.
	t.Setenv("DOT_CONFIG_PATH", missingCfg)
	if sOut, sErr, sRC := execCLI("sync", "--check", "--json", "--source", syncSrc); sRC != 0 || sErr != "" || !strings.Contains(sOut, `"mode":"check"`) {
		t.Fatalf("DOT_CONFIG_PATH=missing sync = (%q, %q, %d), want exit 0", sOut, sErr, sRC)
	}
	t.Setenv("DOT_CONFIG_PATH", "")

	// dot config --config /abs/dot.yaml works when HOME is unset (text and --json).
	absCfg := filepath.Join(t.TempDir(), "abs.yaml")
	if err := os.WriteFile(absCfg, []byte("pull:\n  directories: [~/code]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", "")
	if cOut, cErr, cRC := execCLI("config", "--config", absCfg); cRC != 0 || cErr != "" || !strings.Contains(cOut, absCfg) {
		t.Fatalf("config --config abs without HOME = (%q, %q, %d)", cOut, cErr, cRC)
	}
	if cOut, cErr, cRC := execCLI("config", "--config", absCfg, "--json"); cRC != 0 || cErr != "" || !strings.Contains(cOut, `"overrides"`) {
		t.Fatalf("config --config abs --json without HOME = (%q, %q, %d)", cOut, cErr, cRC)
	}
	t.Setenv("HOME", home)

	// dot tool github baseline always emits structured JSON error envelopes on stderr failures.
	for _, args := range [][]string{
		{"tool", "github", "baseline"},
		{"tool", "github", "baseline", "../escape", "--check"},
		{"tool", "github", "baseline", "--owner", "fmind", "--workers", "0"},
	} {
		bOut, bErr, bRC := execCLI(args...)
		if bRC != 2 || bOut != "" {
			t.Fatalf("dot %v = (%q, %q, %d), want empty/2", args, bOut, bErr, bRC)
		}
		var env report.ErrorEnvelope
		if err := json.Unmarshal([]byte(bErr), &env); err != nil || env.ErrorCode != "usage_error" {
			t.Fatalf("dot %v baseline error envelope = %v %+v (%q)", args, err, env, bErr)
		}
	}

	// Always-JSON tool subcommands emit JSON error envelopes with or without -j/--json.
	for _, args := range [][]string{
		{"tool", "gws", "chat-body"},
		{"tool", "gws", "docs-text"},
		{"tool", "gws", "mail-draft"},
		{"tool", "github", "baseline", "--json"},
		{"tool", "gws", "chat-body", "-j"},
		{"tool", "gws", "docs-text", "--json"},
		{"tool", "gws", "mail-draft", "--json"},
	} {
		aOut, aErr, aRC := execCLI(args...)
		if aRC != 2 || aOut != "" {
			t.Fatalf("dot %v = (%q, %q, %d), want empty/2", args, aOut, aErr, aRC)
		}
		var aEnv report.ErrorEnvelope
		if err := json.Unmarshal([]byte(aErr), &aEnv); err != nil || aEnv.ErrorCode != "usage_error" {
			t.Fatalf("dot %v error envelope = %v %+v (%q)", args, err, aEnv, aErr)
		}
		if strings.Contains(aEnv.Message, "flag provided but not defined") {
			t.Fatalf("dot %v unexpectedly rejected -j/--json: %q", args, aEnv.Message)
		}
	}
}

func TestExtendedCLIFlagsAndSubcommands(t *testing.T) {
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

	// Global --color=always overrides NO_COLOR=1. Invalid/conflicting combinations fail with exit 2.
	colorOut, colorErr, colorRC := execCLI("--color=always", "config")
	if colorRC != 0 || colorErr != "" || !strings.Contains(colorOut, "\x1b[") {
		t.Fatalf("--color=always config = (%q, %q, %d), want ANSI escapes and exit 0", colorOut, colorErr, colorRC)
	}
	for _, args := range [][]string{
		{"--color=bogus", "config"},
		{"--color=always", "--no-color", "config"},
		{"--no-color", "config", "--color=always"},
	} {
		out, errOut, rc := execCLI(args...)
		if rc != 2 || out != "" || errOut == "" {
			t.Fatalf("dot %v = (%q, %q, %d), want empty/non-empty/2", args, out, errOut, rc)
		}
	}
	badColorOut, badColorErr, badColorRC := execCLI("--color=bogus", "config", "--json")
	if badColorRC != 2 || badColorOut != "" {
		t.Fatalf("--color=bogus config --json = (%q, %q, %d), want empty/2", badColorOut, badColorErr, badColorRC)
	}
	var badColorEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(badColorErr), &badColorEnv); err != nil || badColorEnv.ErrorCode != "usage_error" {
		t.Fatalf("--color=bogus json envelope = %v %+v (%q)", err, badColorEnv, badColorErr)
	}

	// Non-positive --timeout fails with exit 2 on doctor, login, login gcp, status, and pull.
	for _, base := range [][]string{{"doctor"}, {"login"}, {"login", "gcp"}, {"status"}, {"pull"}} {
		for _, bad := range []string{"0s", "-5s"} {
			args := append(slices.Clone(base), "--timeout", bad)
			out, errOut, rc := execCLI(args...)
			if rc != 2 || out != "" || !strings.Contains(errOut, "--timeout must be positive") {
				t.Fatalf("dot %v = (%q, %q, %d), want --timeout usage error", args, out, errOut, rc)
			}
		}
	}

	// config show, config --check, and config init workflows.
	showOut, showErr, showRC := execCLI("config", "show", "--json")
	if showRC != 0 || showErr != "" || !strings.Contains(showOut, `"source":"defaults"`) {
		t.Fatalf("config show --json = (%q, %q, %d)", showOut, showErr, showRC)
	}
	if showTxt, showTxtErr, showTxtRC := execCLI("config", "show"); showTxtRC != 0 || showTxtErr != "" || !strings.Contains(showTxt, "defaults") {
		t.Fatalf("config show = (%q, %q, %d)", showTxt, showTxtErr, showTxtRC)
	}
	if out, errOut, rc := execCLI("config", "--quiet"); rc != 0 || errOut != "" || strings.Contains(out, "POLICY (READ-ONLY)") {
		t.Fatalf("config --quiet = (%q, %q, %d), want exit 0 without policy table", out, errOut, rc)
	}
	if out, errOut, rc := execCLI("config", "show", "-q", "--json"); rc != 0 || errOut != "" || strings.Contains(out, `"policy"`) {
		t.Fatalf("config show -q --json = (%q, %q, %d), want exit 0 without policy", out, errOut, rc)
	}
	chkOut, chkErr, chkRC := execCLI("config", "--check", "--json")
	if chkRC != 0 || chkErr != "" || !strings.Contains(chkOut, `"status":"defaults"`) {
		t.Fatalf("config --check --json (defaults) = (%q, %q, %d)", chkOut, chkErr, chkRC)
	}
	cfgDir := filepath.Join(home, ".config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "dot.bad.yaml"), []byte("unknown_key: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	badChkOut, badChkErr, badChkRC := execCLI("config", "--check", "-q", "--json")
	if badChkRC != 1 || badChkErr != "" || !strings.Contains(badChkOut, `"status":"error"`) || strings.Contains(badChkOut, `"defaults"`) {
		t.Fatalf("config --check -q --json (bad profile) = (%q, %q, %d)", badChkOut, badChkErr, badChkRC)
	}

	dryInitOut, dryInitErr, dryInitRC := execCLI("config", "init", "--dry-run")
	if dryInitRC != 0 || dryInitErr != "" || !strings.Contains(dryInitOut, "auth:") {
		t.Fatalf("config init --dry-run = (%q, %q, %d)", dryInitOut, dryInitErr, dryInitRC)
	}
	dryJSONOut, dryJSONErr, dryJSONRC := execCLI("config", "init", "--dry-run", "--json")
	if dryJSONRC != 0 || dryJSONErr != "" || !strings.Contains(dryJSONOut, `"mode":"dry_run"`) {
		t.Fatalf("config init --dry-run --json = (%q, %q, %d)", dryJSONOut, dryJSONErr, dryJSONRC)
	}

	targetA := filepath.Join(t.TempDir(), "a.yaml")
	targetB := filepath.Join(t.TempDir(), "b.yaml")
	if out, errOut, rc := execCLI("config", "-c", targetA, "init"); rc != 0 || errOut != "" || !strings.Contains(out, "created") {
		t.Fatalf("config -c <a> init = (%q, %q, %d)", out, errOut, rc)
	}
	if info, err := os.Stat(targetA); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("targetA stat = (%v, %v), want 0600", info, err)
	}
	if out, errOut, rc := execCLI("config", "init", "-c", targetB); rc != 0 || errOut != "" || !strings.Contains(out, "created") {
		t.Fatalf("config init -c <b> = (%q, %q, %d)", out, errOut, rc)
	}
	confOut, confErr, confRC := execCLI("config", "init", "-c", targetA, "--json")
	if confRC != 1 || confOut != "" {
		t.Fatalf("config init conflict = (%q, %q, %d), want empty/1", confOut, confErr, confRC)
	}
	var confEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(confErr), &confEnv); err != nil || confEnv.ErrorCode != "conflict" {
		t.Fatalf("config init conflict envelope = %v %+v (%q)", err, confEnv, confErr)
	}
	if out, errOut, rc := execCLI("config", "init", "-c", targetA, "--force", "--json"); rc != 0 || errOut != "" || !strings.Contains(out, `"overwritten":true`) {
		t.Fatalf("config init --force --json = (%q, %q, %d)", out, errOut, rc)
	}
	for _, args := range [][]string{{"config", "init", "extra"}, {"config", "init", "--check"}} {
		if out, _, rc := execCLI(args...); rc != 2 || out != "" {
			t.Fatalf("dot %v = (%q, %d), want empty/2", args, out, rc)
		}
	}

	// trust list, ls alias, prune --dry-run, and check subcommands.
	tlOut, tlErr, tlRC := execCLI("trust", "list", "--json")
	if tlRC != 0 || tlErr != "" || !strings.Contains(tlOut, `"mode":"list"`) {
		t.Fatalf("trust list --json = (%q, %q, %d)", tlOut, tlErr, tlRC)
	}
	tlsOut, tlsErr, tlsRC := execCLI("trust", "ls", "--json")
	if tlsRC != 0 || tlsErr != "" || !strings.Contains(tlsOut, `"mode":"list"`) {
		t.Fatalf("trust ls --json = (%q, %q, %d)", tlsOut, tlsErr, tlsRC)
	}
	tpOut, tpErr, tpRC := execCLI("trust", "prune", "--dry-run", "--json")
	if tpRC != 0 || tpErr != "" || !strings.Contains(tpOut, `"mode":"dry_run"`) || !strings.Contains(tpOut, `"pruned":[]`) {
		t.Fatalf("trust prune --dry-run --json = (%q, %q, %d)", tpOut, tpErr, tpRC)
	}

	// check diff --staged --base HEAD, doctor --only, review --fail-on.
	if out, _, rc := execCLI("check", "diff", "--staged", "--base", "HEAD"); rc != 2 || out != "" {
		t.Fatalf("check diff --staged --base HEAD = (%q, %d), want empty/2", out, rc)
	}
	if out, _, rc := execCLI("doctor", "--only", "bogus"); rc != 2 || out != "" {
		t.Fatalf("doctor --only bogus = (%q, %d), want empty/2", out, rc)
	}
	docOut, docErr, docRC := execCLI("doctor", "--only", "sync", "--json")
	if docRC != 0 || docErr != "" || !strings.Contains(docOut, `"checks"`) {
		t.Fatalf("doctor --only sync --json = (%q, %q, %d)", docOut, docErr, docRC)
	}
	if out, _, rc := execCLI("review", "--fail-on", "bogus"); rc != 2 || out != "" {
		t.Fatalf("review --fail-on bogus = (%q, %d), want empty/2", out, rc)
	}

	// dot context accepts optional positional [PATH].
	ctxProj := t.TempDir()
	if ctxOut, ctxErr, ctxRC := execCLI("context", ctxProj, "--json"); ctxRC != 0 || ctxErr != "" || !strings.Contains(ctxOut, `"budgets"`) {
		t.Fatalf("context <dir> --json = (%q, %q, %d)", ctxOut, ctxErr, ctxRC)
	}

	// go -C dot source hints for context, sync, and check repo.
	fakeRoot := t.TempDir()
	fakeDot := filepath.Join(fakeRoot, "dot")
	for _, d := range []string{fakeDot, filepath.Join(fakeRoot, "configs"), filepath.Join(fakeRoot, "skills")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"dot_agents/AGENTS.md", "mise.toml", "mise.lock"} {
		p := filepath.Join(fakeRoot, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(""), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"context", "--source", fakeDot},
		{"sync", "--source", fakeDot},
		{"check", "repo", "--source", fakeDot},
	} {
		hOut, hErr, hRC := execCLI(args...)
		if hRC != 1 || hOut != "" || !strings.Contains(hErr, "hint: Pass --source .. when running with go -C dot.") {
			t.Fatalf("dot %v = (%q, %q, %d), want go -C dot hint", args, hOut, hErr, hRC)
		}
		hjOut, hjErr, hjRC := execCLI(append(slices.Clone(args), "--json")...)
		if hjRC != 1 || hjOut != "" {
			t.Fatalf("dot %v --json = (%q, %q, %d), want empty/1", args, hjOut, hjErr, hjRC)
		}
		var hEnv report.ErrorEnvelope
		if err := json.Unmarshal([]byte(hjErr), &hEnv); err != nil || hEnv.ErrorCode != "not_found" || hEnv.Hint != "Pass --source .. when running with go -C dot." {
			t.Fatalf("dot %v --json envelope = %v %+v (%q)", args, err, hEnv, hjErr)
		}
	}

	// Help text invariants: root subcommands, ArgsUsage, role aliases, and always-JSON flag usage.
	if rootHelp, _, rc := execCLI("--help"); rc != 0 ||
		!strings.Contains(rootHelp, "(diff, mise, repo, skill)") ||
		!strings.Contains(rootHelp, "(gcp, github, workspace)") ||
		!strings.Contains(rootHelp, "(github, go, gws, mise)") {
		t.Fatalf("root --help missing subcommand summaries: rc=%d\n%s", rc, rootHelp)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"context", "--help"}, "[PATH]"},
		{[]string{"privacy", "--help"}, "[PATH...]"},
		{[]string{"pull", "--help"}, "[PATH...]"},
		{[]string{"status", "--help"}, "[PATH...]"},
		{[]string{"trust", "--help"}, "[PATH...|all]"},
		{[]string{"review", "--help"}, "code, design, factcheck, human, project, security, uiux, visuals"},
		{[]string{"tool", "go", "covcheck", "--help"}, "Examples:"},
		{[]string{"tool", "github", "baseline", "--help"}, "(default; no-op)"},
		{[]string{"tool", "gws", "chat-body", "--help"}, "(default; no-op)"},
		{[]string{"tool", "gws", "docs-text", "--help"}, "(default; no-op)"},
		{[]string{"tool", "gws", "mail-draft", "--help"}, "(default; no-op)"},
		{[]string{"tool", "gws", "mail-draft", "--help"}, "Examples:"},
		{[]string{"tool", "mise", "upgrade", "--help"}, "Examples:"},
		{[]string{"check", "mise", "--help"}, "Examples:"},
		{[]string{"config", "show", "--help"}, "Examples:"},
		{[]string{"sync", "completions", "--help"}, "Examples:"},
		{[]string{"trust", "prune", "--help"}, "Examples:"},
	} {
		hOut, _, rc := execCLI(tc.args...)
		if rc != 0 || !strings.Contains(hOut, tc.want) {
			t.Fatalf("dot %v missing %q: rc=%d\n%s", tc.args, tc.want, rc, hOut)
		}
	}

	// Root -c/--config is rejected on configless commands (exit 2), while DOT_CONFIG_PATH stays ignored.
	absentCfg := filepath.Join(home, "absent.yaml")
	for _, args := range [][]string{
		{"-c", absentCfg, "--version"},
		{"-c", absentCfg, "sync", "--check"},
		{"-c", absentCfg, "sync", "completions", "--check"},
		{"-c", absentCfg, "context"},
		{"-c", absentCfg, "secret", "list"},
		{"-c", absentCfg, "check", "diff"},
		{"-c", absentCfg, "check", "mise"},
		{"-c", absentCfg, "completion", "fish"},
	} {
		if out, errOut, rc := execCLI(args...); rc != 2 || out != "" || !strings.Contains(errOut, "--config is not supported") {
			t.Fatalf("dot %v = (%q, %q, %d), want --config usage error (exit 2)", args, out, errOut, rc)
		}
	}
	for _, args := range [][]string{
		{"-c", absentCfg, "tool", "github", "baseline", "owner/repo"},
		{"-c", absentCfg, "tool", "go", "covcheck", "--json"},
		{"-c", absentCfg, "tool", "gws", "chat-body", "-"},
		{"-c", absentCfg, "secret", "list", "--json"},
	} {
		out, errOut, rc := execCLI(args...)
		if rc != 2 || out != "" {
			t.Fatalf("dot %v = (%q, %q, %d), want empty stdout and exit 2", args, out, errOut, rc)
		}
		var env report.ErrorEnvelope
		if err := json.Unmarshal([]byte(errOut), &env); err != nil || env.ErrorCode != "usage_error" || !strings.Contains(env.Message, "--config is not supported") {
			t.Fatalf("dot %v stderr = %q (err=%v, env=%+v), want JSON usage_error", args, errOut, err, env)
		}
	}
	t.Setenv("DOT_CONFIG_PATH", absentCfg)
	for _, args := range [][]string{{"--version"}, {"secret", "list"}, {"completion", "fish"}} {
		if _, errOut, rc := execCLI(args...); rc != 0 {
			t.Fatalf("DOT_CONFIG_PATH ignored check dot %v failed: rc=%d err=%q", args, rc, errOut)
		}
	}
}

func TestToolSubcommandDispatch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DOT_CONFIG_PATH", "")
	tmp := t.TempDir()
	t.Setenv("PATH", tmp)

	writeFile := func(name, content string) string {
		t.Helper()
		p := filepath.Join(tmp, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	bodyFile := writeFile("body.html", `<p>ok</p>`)
	docJSON := writeFile("doc.json", `{"body":{"content":[{"paragraph":{"elements":[{"textRun":{"content":"hi"}}]}}]}}`)
	mailHTML := writeFile("mail.html", `<p>Hello.</p>`)

	// Usage paths across remaining tool groups and leaf commands.
	for _, args := range [][]string{
		{"tool", "github"},
		{"tool", "gws", "drive-upload"},
		{"tool", "mail"},
		{"tool", "mise"},
		{"check", "mise", "extra"},
	} {
		var out, errBuf bytes.Buffer
		if rc := runCLI(append([]string{"dot"}, args...), strings.NewReader("hi"), &out, &errBuf); rc != 2 || out.Len() != 0 {
			t.Fatalf("dot %v = (%q, %d), want empty/2", args, out.String(), rc)
		}
	}

	// Dispatch paths for all 6 leaf actions (offline, no live tools required).
	cases := []struct {
		args   []string
		wantRC int
	}{
		{[]string{"tool", "github", "baseline", "owner/repo", "--check"}, 1},
		{[]string{"tool", "gws", "chat-body", "-"}, 0},
		{[]string{"tool", "gws", "docs-text", docJSON}, 0},
		{[]string{"tool", "gws", "drive-upload", bodyFile, "--drive-folder", "folder_12345678", "--dry-run", "--json"}, 0},
		{[]string{"tool", "gws", "mail-draft", mailHTML, "--to", "alice@example.com", "--subject", "Hi", "--dry-run"}, 1},
		{[]string{"check", "mise", "--dir", tmp}, 1},
	}
	for _, tc := range cases {
		var out, errBuf bytes.Buffer
		rc := runCLI(append([]string{"dot"}, tc.args...), strings.NewReader("hi"), &out, &errBuf)
		if rc != tc.wantRC {
			t.Fatalf("dot %v exit = %d (want %d), stdout=%q stderr=%q", tc.args, rc, tc.wantRC, out.String(), errBuf.String())
		}
	}
}
