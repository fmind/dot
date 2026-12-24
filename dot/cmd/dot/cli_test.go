package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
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
		{"doctor", "--version"},
		{"sync", "--version"},
		{"nonexistent"},
		{"check"},
		{"check", "bogus"},
		{"check", "skill"},
		{"check", "diff", "--base", "-bad"},
		{"check", "diff", "a", "b"},
		{"login", "bogus"},
		{"context", "--quiet", "--details"},
		{"doctor", "--headroom", "--fix"},
		{"doctor", "--details"},
		{"doctor", "--headroom", "--details", "--quiet"},
		{"config", "unexpected"},
		{"review", "--mode", "bogus", "--model", "gemini-helium"},
		{"review", "--model", "gemini-helium", "--effort", "bogus"},
		{"review", "--model", "gemini-helium-medium", "--effort", "medium"},
		{"review", "--base", "-bad"},
		{"review", "--mode", "factcheck", "--base", "main", "--extract", "/tmp/x.md"},
		{"status", "--needs-attention"},
		{"sync", "--diff", "--quiet"},
		{"tool"},
		{"tool", "bogus"},
		{"tool", "github", "verify-release"},
		{"tool", "gws"},
		{"tool", "gws", "bogus"},
		{"tool", "mise"},
		{"tool", "mise", "bogus"},
		{"tool", "mise", "audit", "extra"},
		{"tool", "mise", "upgrade", "extra"},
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
	if err := json.Unmarshal([]byte(opErr), &opEnv); err != nil || opEnv.ErrorCode != "runtime_error" || opEnv.Message == "" {
		t.Fatalf("unexpected runtime error envelope: %v %+v (%q)", err, opEnv, opErr)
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

	// errorCodeFor maps typed errors and context deadlines to stable snake_case error codes.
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
		if got := errorCodeFor(tc.err, tc.exitCode); got != tc.want {
			t.Fatalf("errorCodeFor(%v, %d) = %q, want %q", tc.err, tc.exitCode, got, tc.want)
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
	trustDir := t.TempDir()
	trustOut, trustErr, trustRC := execCLI("trust", "--check", "--json", trustDir)
	if trustRC != 1 || trustErr != "" || !strings.Contains(trustOut, `"mode":"check"`) {
		t.Fatalf("trust --check --json = (%q, %q, %d)", trustOut, trustErr, trustRC)
	}

	// dot review always emits structured JSON error envelopes on stderr failures.
	for _, args := range [][]string{{"review", "--base", "-bad"}, {"review", "--mode", "bogus", "--model", "gemini-helium"}} {
		rOut, rErr, rRC := execCLI(args...)
		if rRC != 2 || rOut != "" {
			t.Fatalf("dot %v = (%q, %q, %d), want empty/2", args, rOut, rErr, rRC)
		}
		var env report.ErrorEnvelope
		if err := json.Unmarshal([]byte(rErr), &env); err != nil || env.ErrorCode != "usage_error" || env.Message == "" {
			t.Fatalf("dot %v review error envelope = %v %+v (%q)", args, err, env, rErr)
		}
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

	// dot tool finops tco --json emits structured JSON error envelopes on usage errors.
	tOut, tErr, tRC := execCLI("tool", "finops", "tco", "-", "--months", "0", "--json")
	if tRC != 2 || tOut != "" {
		t.Fatalf("finops tco --months 0 --json = (%q, %q, %d), want empty/2", tOut, tErr, tRC)
	}
	var tEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(tErr), &tEnv); err != nil || tEnv.ErrorCode != "usage_error" {
		t.Fatalf("finops tco error envelope = %v %+v (%q)", err, tEnv, tErr)
	}

	// dot tool html check --json emits structured JSON error envelopes on missing files.
	hOut, hErr, hRC := execCLI("tool", "html", "check", filepath.Join(t.TempDir(), "missing.html"), "--json")
	if hRC != 1 || hOut != "" {
		t.Fatalf("html check missing --json = (%q, %q, %d), want empty/1", hOut, hErr, hRC)
	}
	var hEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(hErr), &hEnv); err != nil || hEnv.ErrorCode != "not_found" {
		t.Fatalf("html check error envelope = %v %+v (%q)", err, hEnv, hErr)
	}

	// dot tool mise upgrade extra --json emits structured JSON error envelopes on usage errors.
	mOut, mErr, mRC := execCLI("tool", "mise", "upgrade", "extra", "--json")
	if mRC != 2 || mOut != "" {
		t.Fatalf("mise upgrade extra --json = (%q, %q, %d), want empty/2", mOut, mErr, mRC)
	}
	var mEnv report.ErrorEnvelope
	if err := json.Unmarshal([]byte(mErr), &mEnv); err != nil || mEnv.ErrorCode != "usage_error" {
		t.Fatalf("mise upgrade error envelope = %v %+v (%q)", err, mEnv, mErr)
	}

	// Always-JSON tool subcommands emit JSON error envelopes even without -j/--json.
	for _, args := range [][]string{
		{"tool", "gws", "chat-body"},
		{"tool", "gws", "docs-text"},
		{"tool", "gws", "pages", "--items", "files"},
		{"tool", "mail", "draft"},
	} {
		aOut, aErr, aRC := execCLI(args...)
		if aRC != 2 || aOut != "" {
			t.Fatalf("dot %v = (%q, %q, %d), want empty/2", args, aOut, aErr, aRC)
		}
		var aEnv report.ErrorEnvelope
		if err := json.Unmarshal([]byte(aErr), &aEnv); err != nil || aEnv.ErrorCode != "usage_error" {
			t.Fatalf("dot %v error envelope = %v %+v (%q)", args, err, aEnv, aErr)
		}
	}
}
