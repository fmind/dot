package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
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
		{"nonexistent"},
		{"check", "--tier", "bogus"},
		{"login", "bogus"},
		{"context", "--quiet", "--details"},
		{"doctor", "--headroom", "--fix"},
		{"doctor", "--details"},
		{"config", "unexpected"},
		{"config", "show", "--check"},
		{"config", "show", "extra"},
		{"review", "--mode", "bogus", "--model", "gemini-helium"},
		{"review", "--model", "gemini-helium", "--effort", "bogus"},
		{"review", "--model", "gemini-helium-medium", "--effort", "medium"},
		{"review", "--base", "-bad"},
		{"review", "--mode", "factcheck", "--base", "main", "--extract", "/tmp/x.md"},
		{"status", "--needs-attention"},
		{"context", "-c", "/tmp/x.yaml"},
		{"secret"},
		{"sync"},
		{"tool"},
		{"gws"},
		{"gws", "bogus"},
		{"gws", "-c", "/tmp/x.yaml", "docs-text", "-"},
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
	for _, args := range [][]string{{"login", "--json"}, {"context", "--quiet", "--details", "--json"}} {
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
	for _, args := range [][]string{
		{"doctor", "--unknown-flag", "--json"},
		{"gws", "drive-upload", "--unknown-flag", "--json"},
	} {
		ordOut, ordErr, ordRC := execCLI(args...)
		if ordRC != 2 || ordOut != "" {
			t.Fatalf("dot %v = (%q, %q, %d), want empty/2", args, ordOut, ordErr, ordRC)
		}
		var ordEnv report.ErrorEnvelope
		if err := json.Unmarshal([]byte(ordErr), &ordEnv); err != nil || ordEnv.ErrorCode != "usage_error" {
			t.Fatalf("dot %v error envelope = %v %+v (%q)", args, err, ordEnv, ordErr)
		}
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

	// DOT_CONFIG_PATH pointing at missing file does not break config-free commands.
	t.Setenv("DOT_CONFIG_PATH", missingCfg)
	if cOut, cErr, cRC := execCLI("context", "--json", "--project", pRepo); cRC != 0 || cErr != "" || !strings.Contains(cOut, `"passed":true`) {
		t.Fatalf("DOT_CONFIG_PATH=missing context = (%q, %q, %d), want exit 0", cOut, cErr, cRC)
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

	// Always-JSON gws subcommands emit JSON error envelopes with or without -j/--json.
	for _, args := range [][]string{
		{"gws", "docs-text"},
		{"gws", "docs-text", "-j"},
		{"gws", "docs-text", "--json"},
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

	// doctor --only, review --fail-on.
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

	// go -C dot source hints for context and check.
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
		{"check", "--source", fakeDot},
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
		!strings.Contains(rootHelp, "(gcp, github, workspace)") ||
		!strings.Contains(rootHelp, "(docs-text, drive-upload)") {
		t.Fatalf("root --help missing subcommand summaries: rc=%d\n%s", rc, rootHelp)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"check", "--help"}, "[PATH...]"},
		{[]string{"check", "--help"}, "Examples:"},
		{[]string{"context", "--help"}, "[PATH]"},
		{[]string{"privacy", "--help"}, "[PATH...]"},
		{[]string{"pull", "--help"}, "[PATH...]"},
		{[]string{"status", "--help"}, "[PATH...]"},
		{[]string{"trust", "--help"}, "[PATH...|all]"},
		{[]string{"review", "--help"}, "--harness"},
		{[]string{"gws", "docs-text", "--help"}, "(default; no-op)"},
		{[]string{"gws", "docs-text", "--help"}, "Examples:"},
		{[]string{"config", "show", "--help"}, "Examples:"},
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
		{"-c", absentCfg, "context"},
		{"-c", absentCfg, "completion", "fish"},
	} {
		if out, errOut, rc := execCLI(args...); rc != 2 || out != "" || !strings.Contains(errOut, "--config is not supported") {
			t.Fatalf("dot %v = (%q, %q, %d), want --config usage error (exit 2)", args, out, errOut, rc)
		}
	}
	for _, args := range [][]string{
		{"-c", absentCfg, "gws", "docs-text", "-"},
		{"-c", absentCfg, "context", "--json"},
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
	for _, args := range [][]string{{"--version"}, {"completion", "fish"}} {
		if _, errOut, rc := execCLI(args...); rc != 0 {
			t.Fatalf("DOT_CONFIG_PATH ignored check dot %v failed: rc=%d err=%q", args, rc, errOut)
		}
	}
}

func TestGWSSubcommandDispatch(t *testing.T) {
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

	// Usage paths for gws and retired tool command.
	for _, args := range [][]string{
		{"tool"},
		{"gws"},
		{"gws", "drive-upload"},
		{"gws", "bogus"},
	} {
		var out, errBuf bytes.Buffer
		if rc := runCLI(append([]string{"dot"}, args...), strings.NewReader("hi"), &out, &errBuf); rc != 2 || out.Len() != 0 {
			t.Fatalf("dot %v = (%q, %d), want empty/2", args, out.String(), rc)
		}
	}

	// Dispatch paths for gws leaf actions (offline, no live tools required).
	cases := []struct {
		args   []string
		wantRC int
	}{
		{[]string{"gws", "docs-text", docJSON}, 0},
		{[]string{"gws", "drive-upload", bodyFile, "--drive-folder", "folder_12345678", "--dry-run", "--json"}, 0},
	}
	for _, tc := range cases {
		var out, errBuf bytes.Buffer
		rc := runCLI(append([]string{"dot"}, tc.args...), strings.NewReader("hi"), &out, &errBuf)
		if rc != tc.wantRC {
			t.Fatalf("dot %v exit = %d (want %d), stdout=%q stderr=%q", tc.args, rc, tc.wantRC, out.String(), errBuf.String())
		}
	}
}

func TestParentFlagsPropagateBeforeSubcommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DOT_CONFIG_PATH", "")

	for _, args := range [][]string{
		{"config", "--json", "show"},
		{"config", "--json", "init", "--dry-run"},
		{"trust", "--json", "list"},
	} {
		var out, errBuf bytes.Buffer
		rc := runCLI(append([]string{"dot"}, args...), strings.NewReader(""), &out, &errBuf)
		var decoded map[string]any
		if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
			t.Fatalf("dot %v (rc=%d) did not emit JSON: err=%v stdout=%q stderr=%q", args, rc, err, out.String(), errBuf.String())
		}
	}

	var out, errBuf bytes.Buffer
	if rc := runCLI([]string{"dot", "trust", "-q", "list"}, strings.NewReader(""), &out, &errBuf); rc != 0 || out.Len() != 0 {
		t.Fatalf("dot trust -q list = (rc=%d, stdout=%q, stderr=%q), want silent rc=0", rc, out.String(), errBuf.String())
	}
}

func TestRepocheckDotCLIPatternParity(t *testing.T) {
	t.Parallel()
	mainSrc, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	alignSrc, err := os.ReadFile(filepath.Join("..", "..", "internal", "repocheck", "alignment.go"))
	if err != nil {
		t.Fatal(err)
	}
	// Parse top-level command names both from main.go's Commands doc block and live Commands: []*cli.Command{...} registration.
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
	if len(liveCommands) == 0 {
		t.Fatal("failed to extract registered top-level commands from cmd/dot/main.go")
	}
	if !slices.Equal(docCommands, liveCommands) {
		t.Fatalf("cmd/dot/main.go doc commands %v != registered commands %v", docCommands, liveCommands)
	}
	commands := slices.Clone(liveCommands)
	if !slices.Contains(commands, "completion") {
		commands = append(commands, "completion")
	}
	slices.Sort(commands)
	alignText := string(alignSrc)
	for _, varName := range []string{"dotCLICmdRe", "dotCLIArgvRe"} {
		re := regexp.MustCompile(varName + `[^\n]*\((?:\?:)?check\|[^)]+\)`)
		match := re.FindString(alignText)
		if match == "" {
			t.Fatalf("could not locate %s alternation in internal/repocheck/alignment.go", varName)
		}
		for _, cmd := range commands {
			if !regexp.MustCompile(`(?:[|(:])` + regexp.QuoteMeta(cmd) + `(?:[|)])`).MatchString(match) {
				t.Errorf("%s in internal/repocheck/alignment.go is missing top-level command %q", varName, cmd)
			}
		}
	}
}
