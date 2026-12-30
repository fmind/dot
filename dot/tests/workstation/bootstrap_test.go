package workstation_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

const bootstrapTimeout = 60 * time.Second

type bootstrapCall struct {
	Tool        string   `json:"tool"`
	Args        []string `json:"args"`
	IgnoredMise *string  `json:"ignored_mise"`
}

func appendBootstrapLog(tool string, args []string, ignoredMise *string) error {
	logPath := os.Getenv("BOOTSTRAP_LOG")
	data, err := json.Marshal(bootstrapCall{Tool: tool, Args: args, IgnoredMise: ignoredMise})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = f.Write(append(data, '\n'))
	return err
}

func stubBootstrapTool(invokedPath string, args []string) int {
	tool := filepath.Base(invokedPath)
	var ignored *string
	if v, ok := os.LookupEnv("MISE_IGNORED_CONFIG_PATHS"); ok {
		ignored = &v
	}
	if err := appendBootstrapLog(tool, args, ignored); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	switch {
	case tool == "git" && len(args) >= 3 && args[0] == "clone":
		if err := os.MkdirAll(args[len(args)-1], 0o755); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			return 1
		}
	case tool == "mise" && slices.Contains(args, "which") && len(args) > 0 && args[len(args)-1] == "chezmoi":
		fmt.Println(os.Getenv("FAKE_CHEZMOI_BIN"))
	case tool == "curl":
		if _, hasStock := os.LookupEnv("FAKE_MISE_STOCK"); !hasStock {
			return 99
		}
		idx := slices.Index(args, "-o")
		if idx < 0 || idx+1 >= len(args) || len(args) == 0 {
			return 2
		}
		dest, url := args[idx+1], args[len(args)-1]
		if err := os.WriteFile(os.Getenv("BOOTSTRAP_LOG")+".requested", []byte(url), 0o600); err != nil {
			return 1
		}
		if os.Getenv("FAKE_MISE_TRUNCATED") != "" {
			_ = os.WriteFile(dest, []byte("#!/bin/sh\n# partial"), 0o600)
			return 18
		}
		payload := "#!/bin/sh\nexit 0\n"
		if os.Getenv("FAKE_MISE_TAMPERED") != "" {
			payload = "echo tampered\n"
		}
		if err := os.WriteFile(dest, []byte(payload), 0o600); err != nil {
			return 1
		}
	}
	return 0
}

func stubBootstrapCurlFile(_ string, args []string) int {
	if err := appendBootstrapLog("curl", args, nil); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	idx := slices.Index(args, "-o")
	if idx < 0 || idx+1 >= len(args) || len(args) == 0 {
		return 2
	}
	if err := os.WriteFile(os.Getenv("BOOTSTRAP_LOG")+".requested", []byte(args[len(args)-1]), 0o600); err != nil {
		return 1
	}
	payload, err := os.ReadFile(os.Getenv("FAKE_INSTALLER_FILE"))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := os.WriteFile(args[idx+1], payload, 0o600); err != nil {
		return 1
	}
	return 0
}

type bootstrapFixture struct {
	home   string
	binDir string
	stock  string
	log    string
	source string
	env    []string
}

func newBootstrapFixture(tb testing.TB, miseInstalled, chezmoiInstalled bool) *bootstrapFixture {
	tb.Helper()
	tmp := tb.TempDir()
	home := filepath.Join(tmp, "home")
	binDir := filepath.Join(tmp, "bin")
	stock := filepath.Join(tmp, "stock")
	log := filepath.Join(tmp, "calls.jsonl")
	source := filepath.Join(home, ".local", "share", "chezmoi")
	for _, name := range []string{"chezmoi", "curl", "git", "mise"} {
		inBin := (miseInstalled || name != "mise") && (chezmoiInstalled || name != "chezmoi")
		dir := stock
		if inBin {
			dir = binDir
		}
		testkit.WriteStub(tb, filepath.Join(dir, name), "bootstrap-tool")
	}
	env := []string{
		"BOOTSTRAP_LOG=" + log,
		"HOME=" + home,
		"LANG=C.UTF-8",
		"PATH=" + binDir + string(os.PathListSeparator) + "/usr/bin" + string(os.PathListSeparator) + "/bin",
		"SKIP_GIT_PULL=true",
	}
	if !miseInstalled {
		env = append(env, "FAKE_MISE_STOCK="+filepath.Join(stock, "mise"))
	}
	if !chezmoiInstalled {
		env = append(env, "FAKE_CHEZMOI_BIN="+filepath.Join(stock, "chezmoi"))
	}
	return &bootstrapFixture{
		home:   home,
		binDir: binDir,
		stock:  stock,
		log:    log,
		source: source,
		env:    env,
	}
}

func (f *bootstrapFixture) run(tb testing.TB, script string) testkit.Result {
	tb.Helper()
	if script == "" {
		script = filepath.Join(testkit.RepoRoot(tb), "install.sh")
	}
	bash := testkit.RequireNativeBinary(tb, "bash")
	return testkit.Run(tb, testkit.RunOpts{Env: f.env, Timeout: bootstrapTimeout}, bash, script)
}

func (f *bootstrapFixture) calls(tb testing.TB) []bootstrapCall {
	tb.Helper()
	data, err := os.ReadFile(f.log)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		tb.Fatal(err)
	}
	var out []bootstrapCall
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var c bootstrapCall
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			tb.Fatalf("decode call log line %q: %v", line, err)
		}
		out = append(out, c)
	}
	return out
}

func pinnedMiseVersion(tb testing.TB) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(tb), "install.sh"))
	if err != nil {
		tb.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)^MINIMUM_MISE_VERSION="([0-9.]+)"$`)
	m := re.FindStringSubmatch(string(data))
	if m == nil {
		tb.Fatal("MINIMUM_MISE_VERSION not found in install.sh")
	}
	return m[1]
}

func TestFirstInstallAndRerunUseBoundedTaskSequence(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, true, true)
	first := f.run(t, "")
	second := f.run(t, "")
	if first.ExitCode != 0 {
		t.Fatalf("first install failed (%d): %s%s", first.ExitCode, first.Stdout, first.Stderr)
	}
	if second.ExitCode != 0 {
		t.Fatalf("second install failed (%d): %s%s", second.ExitCode, second.Stdout, second.Stderr)
	}
	ignored := filepath.Join(f.home, ".config", "mise")
	want := []bootstrapCall{
		{Tool: "git", Args: []string{"clone", "--", "https://github.com/fmind/dot.git", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "trust", "-y", f.source + "/mise.toml"}, IgnoredMise: &ignored},
		{Tool: "chezmoi", Args: []string{"init", "--force", "--source", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "run", "install"}, IgnoredMise: &ignored},
		{Tool: "mise", Args: []string{"-C", f.source, "trust", "-y", f.source + "/mise.toml"}, IgnoredMise: &ignored},
		{Tool: "chezmoi", Args: []string{"init", "--force", "--source", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "run", "install"}, IgnoredMise: &ignored},
	}
	got := f.calls(t)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("calls mismatch (-want +got):\n%s", diff)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".config", "chezmoi", "key.txt")); err == nil {
		t.Fatal("unexpected chezmoi key.txt created")
	}

	f.env = testkit.EnvWithout(f.env, "SKIP_GIT_PULL")
	if err := os.Remove(f.log); err != nil {
		t.Fatal(err)
	}
	third := f.run(t, "")
	if third.ExitCode != 0 {
		t.Fatalf("third install failed (%d): %s%s", third.ExitCode, third.Stdout, third.Stderr)
	}
	wantRerun := []bootstrapCall{
		{Tool: "git", Args: []string{"-C", f.source, "pull", "--ff-only"}},
		{Tool: "mise", Args: []string{"-C", f.source, "trust", "-y", f.source + "/mise.toml"}, IgnoredMise: &ignored},
		{Tool: "chezmoi", Args: []string{"init", "--force", "--source", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "run", "install"}, IgnoredMise: &ignored},
	}
	got = f.calls(t)
	if diff := cmp.Diff(wantRerun, got); diff != "" {
		t.Fatalf("rerun calls mismatch (-want +got):\n%s", diff)
	}
}

func TestMissingChezmoiUsesLockedRepositoryInstall(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, true, false)
	res := f.run(t, "")
	if res.ExitCode != 0 {
		t.Fatalf("install failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	ignored := filepath.Join(f.home, ".config", "mise")
	want := []bootstrapCall{
		{Tool: "git", Args: []string{"clone", "--", "https://github.com/fmind/dot.git", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "trust", "-y", f.source + "/mise.toml"}, IgnoredMise: &ignored},
		{Tool: "mise", Args: []string{"-C", f.source, "--locked", "install", "-y", "chezmoi"}, IgnoredMise: &ignored},
		{Tool: "mise", Args: []string{"-C", f.source, "which", "chezmoi"}, IgnoredMise: &ignored},
		{Tool: "chezmoi", Args: []string{"init", "--force", "--source", f.source}},
		{Tool: "mise", Args: []string{"-C", f.source, "run", "install"}, IgnoredMise: &ignored},
	}
	got := f.calls(t)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("calls mismatch (-want +got):\n%s", diff)
	}
}

func TestMissingMiseIsInstalledAtTestedVersion(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, false, true)
	f.env = testkit.EnvWith(f.env, "FAKE_MISE_TAMPERED=1")
	bad := f.run(t, "")
	if bad.ExitCode == 0 || !strings.Contains(bad.Stderr, "checksum mismatch") {
		t.Fatalf("expected checksum mismatch failure, got exit %d stderr=%q", bad.ExitCode, bad.Stderr)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".local/bin/mise")); err == nil {
		t.Fatal("tampered mise must not be installed")
	}

	f.env = testkit.EnvWithout(f.env, "FAKE_MISE_TAMPERED")
	_ = os.Remove(f.log)

	ver := pinnedMiseVersion(t)
	metaFile := filepath.Join(t.TempDir(), "installer.env")
	installerPayload := fmt.Appendf(nil,
		"#!/bin/sh\nset -eu\nprintf '%%s\\n%%s\\n' \"${MISE_VERSION:-}\" \"${MISE_INSTALL_PATH:-}\" > %q\nmkdir -p \"$(dirname \"$MISE_INSTALL_PATH\")\"\ncp %q \"$MISE_INSTALL_PATH\"\nchmod 0755 \"$MISE_INSTALL_PATH\"\n",
		metaFile,
		filepath.Join(f.stock, "mise"),
	)
	sum := sha256.Sum256(installerPayload)
	expectedSHA := hex.EncodeToString(sum[:])

	installerBytes, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	shaRe := regexp.MustCompile(`(?m)^(MISE_INSTALLER_SHA256=")[0-9a-f]{64}"$`)
	if !shaRe.Match(installerBytes) {
		t.Fatal("MISE_INSTALLER_SHA256 not found in install.sh")
	}
	patched := filepath.Join(t.TempDir(), "install.sh")
	patchedContent := shaRe.ReplaceAllString(string(installerBytes), `${1}`+expectedSHA+`"`)
	if err := os.WriteFile(patched, []byte(patchedContent), 0o755); err != nil {
		t.Fatal(err)
	}

	installerFile := filepath.Join(t.TempDir(), "mise-install.sh")
	if err := os.WriteFile(installerFile, installerPayload, 0o600); err != nil {
		t.Fatal(err)
	}
	testkit.WriteStub(t, filepath.Join(f.binDir, "curl"), "bootstrap-curl-file")
	f.env = testkit.EnvWith(f.env, "FAKE_INSTALLER_FILE="+installerFile)

	res := f.run(t, patched)
	if res.ExitCode != 0 {
		t.Fatalf("install with valid installer failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	reqBytes, err := os.ReadFile(f.log + ".requested")
	if err != nil {
		t.Fatal(err)
	}
	wantURL := fmt.Sprintf("https://github.com/jdx/mise/releases/download/v%s/install.sh", ver)
	if strings.TrimSpace(string(reqBytes)) != wantURL {
		t.Fatalf("requested URL = %q, want %q", strings.TrimSpace(string(reqBytes)), wantURL)
	}
	metaBytes, err := os.ReadFile(metaFile)
	if err != nil {
		t.Fatalf("installer did not record invocation: %v", err)
	}
	wantMeta := fmt.Sprintf("v%s\n%s\n", ver, filepath.Join(f.home, ".local/bin/mise"))
	if string(metaBytes) != wantMeta {
		t.Fatalf("installer env mismatch: got %q, want %q", string(metaBytes), wantMeta)
	}
	if info, err := os.Stat(filepath.Join(f.home, ".local/bin/mise")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected installed mise binary: %v", err)
	}
	calls := f.calls(t)
	if len(calls) == 0 || calls[0].Tool != "curl" {
		t.Fatalf("expected curl call first, got %+v", calls)
	}
	if idx := slices.Index(calls[0].Args, "-o"); idx >= 0 && idx+1 < len(calls[0].Args) {
		if _, err := os.Stat(calls[0].Args[idx+1]); err == nil {
			t.Fatalf("temporary installer was not cleaned up: %s", calls[0].Args[idx+1])
		}
	}
}

func TestInterruptedMiseDownloadIsNeverExecuted(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, false, true)
	f.env = testkit.EnvWith(f.env, "FAKE_MISE_TRUNCATED=1")
	res := f.run(t, "")
	if res.ExitCode != 18 {
		t.Fatalf("expected exit 18, got %d: %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if _, err := os.Stat(filepath.Join(f.home, ".local/bin/mise")); err == nil {
		t.Fatal("mise must not exist after truncated download")
	}
	if _, err := os.Stat(f.source); err == nil {
		t.Fatal("source must not exist after truncated download")
	}
	calls := f.calls(t)
	if len(calls) != 1 || calls[0].Tool != "curl" {
		t.Fatalf("expected single curl call, got %+v", calls)
	}
	idx := slices.Index(calls[0].Args, "-o")
	if idx < 0 || idx+1 >= len(calls[0].Args) {
		t.Fatalf("curl missing -o arg: %v", calls[0].Args)
	}
	if _, err := os.Stat(calls[0].Args[idx+1]); err == nil {
		t.Fatalf("truncated archive was not cleaned up: %s", calls[0].Args[idx+1])
	}
}

func TestBootstrapHonorsDotRepoURLOverride(t *testing.T) {
	t.Parallel()
	f := newBootstrapFixture(t, true, true)
	overrideURL := "https://example.invalid/fork/dot.git"
	f.env = append(f.env, "DOT_REPO_URL="+overrideURL)
	res := f.run(t, "")
	if res.ExitCode != 0 {
		t.Fatalf("install failed (%d): %s%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	got := f.calls(t)
	if len(got) == 0 {
		t.Fatalf("expected at least one call, got none")
	}
	if got[0].Tool != "git" {
		t.Fatalf("first call tool = %q, want %q", got[0].Tool, "git")
	}
	if diff := cmp.Diff([]string{"clone", "--", overrideURL, f.source}, got[0].Args); diff != "" {
		t.Fatalf("first call args mismatch (-want +got):\n%s", diff)
	}
}
