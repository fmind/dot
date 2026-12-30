package workstation_test

import (
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/testkit"
)

func initTempChezmoi(tb testing.TB, root string) (dest, cfg, state string) {
	tb.Helper()
	chezmoiBin := testkit.RequireNativeBinary(tb, "chezmoi")
	tmp := tb.TempDir()
	dest = filepath.Join(tmp, "dest")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		tb.Fatal(err)
	}
	cfg = filepath.Join(tmp, "chezmoi.toml")
	state = filepath.Join(tmp, "state.boltdb")
	res := testkit.Run(tb, testkit.RunOpts{Dir: root, Timeout: 60 * time.Second},
		chezmoiBin, "init", "--source", ".", "--config-path", cfg, "--persistent-state", state, "--promptDefaults")
	if res.ExitCode != 0 {
		tb.Fatalf("chezmoi init failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
	return dest, cfg, state
}

func TestChezmoiRender(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	chezmoiBin := testkit.RequireNativeBinary(t, "chezmoi")
	dest, cfg, state := initTempChezmoi(t, root)
	res := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 60 * time.Second},
		chezmoiBin, "apply", "--dry-run", "--force", "--source", ".", "--destination", dest, "--config", cfg, "--persistent-state", state)
	if res.ExitCode != 0 {
		t.Fatalf("chezmoi apply --dry-run failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestFishScriptsSyntax(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	fishBin := testkit.RequireNativeBinary(t, "fish")
	fishRoot := filepath.Join(root, "dot_config", "fish")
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
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("expected at least one .fish script under dot_config/fish")
	}
	slices.Sort(files)
	for _, f := range files {
		rel, rerr := filepath.Rel(root, f)
		if rerr != nil {
			rel = f
		}
		rel = filepath.ToSlash(rel)
		t.Run(rel, func(t *testing.T) {
			t.Parallel()
			res := testkit.Run(t, testkit.RunOpts{Timeout: 30 * time.Second}, fishBin, "--no-config", "--no-execute", "--", f)
			if res.ExitCode != 0 {
				detail := strings.TrimSpace(res.Stderr + "\n" + res.Stdout)
				t.Fatalf("fish syntax failure in %s (exit %d): %s", rel, res.ExitCode, detail)
			}
		})
	}
}

func parseTrapLine(line string) (action string, signals []string, ok bool) {
	trimmed := strings.TrimSpace(line)
	rest, found := strings.CutPrefix(trimmed, "trap")
	if !found || rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
		return "", nil, false
	}
	rest = strings.TrimSpace(rest)
	if after, hasSep := strings.CutPrefix(rest, "--"); hasSep && (after == "" || after[0] == ' ' || after[0] == '\t') {
		rest = strings.TrimSpace(after)
	}
	if rest == "" {
		return "", nil, false
	}
	switch rest[0] {
	case '\'':
		end := strings.IndexByte(rest[1:], '\'')
		if end < 0 {
			return "", nil, false
		}
		action = rest[1 : 1+end]
		rest = rest[2+end:]
	case '"':
		end := -1
		for i := 1; i < len(rest); i++ {
			if rest[i] == '\\' && i+1 < len(rest) {
				i++
				continue
			}
			if rest[i] == '"' {
				end = i
				break
			}
		}
		if end < 0 {
			return "", nil, false
		}
		action = rest[1:end]
		rest = rest[end+1:]
	default:
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			return "", nil, false
		}
		action = fields[0]
		rest = strings.TrimPrefix(rest, action)
	}
	if idx := strings.IndexByte(rest, '#'); idx >= 0 {
		rest = rest[:idx]
	}
	signals = strings.Fields(rest)
	return strings.TrimSpace(action), signals, len(signals) > 0
}

func findShellSignalTrapError(label, src string) string {
	for line := range strings.SplitSeq(src, "\n") {
		action, signals, ok := parseTrapLine(line)
		if !ok || action == "" || action == "-" {
			continue
		}
		hasExit := slices.ContainsFunc(signals, func(s string) bool { return s == "EXIT" || s == "0" })
		hasSig := slices.ContainsFunc(signals, func(s string) bool {
			return s == "INT" || s == "SIGINT" || s == "2" || s == "TERM" || s == "SIGTERM" || s == "15"
		})
		if hasExit && hasSig {
			return fmt.Sprintf("%s: trap combines EXIT with INT/TERM without separate signal re-raise: %s", label, strings.TrimSpace(line))
		}
		if hasSig && !strings.Contains(action, "kill ") {
			return fmt.Sprintf("%s: INT/TERM trap must clean up and re-raise signal via kill: %s", label, strings.TrimSpace(line))
		}
	}
	return ""
}

func checkShellSignalTraps(tb testing.TB, label, src string) {
	tb.Helper()
	if errMsg := findShellSignalTrapError(label, src); errMsg != "" {
		tb.Fatal(errMsg)
	}
}

func TestCheckShellSignalTrapsRejectsBrokenTraps(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{
		`trap 'rm -rf "${tmp}"' EXIT INT TERM`,
		`trap "rm -f ${tmp}" EXIT TERM`,
		`trap cleanup EXIT INT TERM`,
		`trap 'cleanup' INT`,
	} {
		if msg := findShellSignalTrapError("bad.sh", bad); msg == "" {
			t.Fatalf("expected trap error for %q, got none", bad)
		}
	}
	for _, good := range []string{
		"trap cleanup EXIT\ntrap 'trap - EXIT; cleanup || true; trap - INT; kill -s INT $$' INT\ntrap 'trap - EXIT; cleanup || true; trap - TERM; kill -s TERM $$' TERM\n",
		"trap - EXIT INT TERM\n",
		"trap '' INT\n",
	} {
		if msg := findShellSignalTrapError("good.sh", good); msg != "" {
			t.Fatalf("unexpected trap error for %q: %s", good, msg)
		}
	}
}

func TestShellScriptsAndTemplates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	shfmtBin := testkit.RequireNativeBinary(t, "shfmt")
	scBin := testkit.RequireNativeBinary(t, "shellcheck")
	chezmoiBin := testkit.RequireNativeBinary(t, "chezmoi")
	dashBin, hasDash := testkit.NativeBinary("dash")
	if !hasDash && runtime.GOOS == "linux" && os.Getenv("CI") != "" {
		t.Fatal("dash must be available on Linux CI for POSIX syntax verification")
	}
	rcfile := filepath.Join(root, "dot_config", "shellcheckrc")

	listRes := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 30 * time.Second}, shfmtBin, "-f", ".")
	if listRes.ExitCode != 0 {
		t.Fatalf("shfmt -f failed (%d):\n%s\n%s", listRes.ExitCode, listRes.Stdout, listRes.Stderr)
	}
	var scripts []string
	for line := range strings.SplitSeq(listRes.Stdout, "\n") {
		if p := strings.TrimSpace(line); p != "" {
			scripts = append(scripts, p)
		}
	}
	slices.Sort(scripts)
	if len(scripts) > 0 {
		scArgs := append([]string{"--format=gcc", "--rcfile", rcfile, "--"}, scripts...)
		if res := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 60 * time.Second}, scBin, scArgs...); res.ExitCode != 0 {
			t.Fatalf("shellcheck failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		fmtArgs := append([]string{"-d", "-i", "2", "-s", "--"}, scripts...)
		if res := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 30 * time.Second}, shfmtBin, fmtArgs...); res.ExitCode != 0 {
			t.Fatalf("shfmt -d failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
		}
		for _, rel := range scripts {
			raw, rerr := fsx.ReadRootFile(root, rel)
			if rerr != nil {
				t.Fatal(rerr)
			}
			src := string(raw)
			checkShellSignalTraps(t, rel, src)
			if hasDash && strings.HasPrefix(src, "#!/bin/sh\n") {
				if res := testkit.Run(t, testkit.RunOpts{Dir: root, Timeout: 15 * time.Second}, dashBin, "-n", "--", rel); res.ExitCode != 0 {
					t.Fatalf("dash -n %s failed (%d):\n%s\n%s", rel, res.ExitCode, res.Stdout, res.Stderr)
				}
			}
		}
	}

	tmpls, err := filepath.Glob(filepath.Join(root, "run_*.sh.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(tmpls)
	if len(tmpls) == 0 {
		return
	}
	_, cfg, state := initTempChezmoi(t, root)
	for _, tmpl := range tmpls {
		rel, err := filepath.Rel(root, tmpl)
		if err != nil {
			t.Fatal(err)
		}
		data, err := fsx.ReadRootFile(root, rel)
		if err != nil {
			t.Fatal(err)
		}
		rendered := testkit.Run(t, testkit.RunOpts{Dir: root, Stdin: string(data), Timeout: 30 * time.Second},
			chezmoiBin, "--source", ".", "--config", cfg, "--persistent-state", state, "execute-template")
		if rendered.ExitCode != 0 {
			t.Fatalf("chezmoi execute-template %s failed (%d):\n%s\n%s", rel, rendered.ExitCode, rendered.Stdout, rendered.Stderr)
		}
		if strings.TrimSpace(rendered.Stdout) == "" {
			continue
		}
		checkShellSignalTraps(t, rel, rendered.Stdout)
		scRes := testkit.Run(t, testkit.RunOpts{Dir: root, Stdin: rendered.Stdout, Timeout: 30 * time.Second},
			scBin, "--format=gcc", "--rcfile", rcfile, "--shell=sh", "-")
		if scRes.ExitCode != 0 {
			t.Fatalf("shellcheck %s failed (%d):\n%s\n%s", rel, scRes.ExitCode, scRes.Stdout, scRes.Stderr)
		}
		fmtRes := testkit.Run(t, testkit.RunOpts{Dir: root, Stdin: rendered.Stdout, Timeout: 30 * time.Second},
			shfmtBin, "-d", "-i", "2", "-s", "-")
		if fmtRes.ExitCode != 0 {
			t.Fatalf("shfmt -d %s failed (%d):\n%s\n%s", rel, fmtRes.ExitCode, fmtRes.Stdout, fmtRes.Stderr)
		}
		if hasDash && strings.HasPrefix(rendered.Stdout, "#!/bin/sh\n") {
			dashRes := testkit.Run(t, testkit.RunOpts{Dir: root, Stdin: rendered.Stdout, Timeout: 15 * time.Second}, dashBin, "-n")
			if dashRes.ExitCode != 0 {
				t.Fatalf("dash -n %s failed (%d):\n%s\n%s", rel, dashRes.ExitCode, dashRes.Stdout, dashRes.Stderr)
			}
		}
	}
}

func TestShellModifyTemplates(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	scBin := testkit.RequireNativeBinary(t, "shellcheck")
	chezmoiBin := testkit.RequireNativeBinary(t, "chezmoi")
	rcfile := filepath.Join(root, "dot_config", "shellcheckrc")
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	dest := filepath.Join(tmp, "dest")
	if err := os.MkdirAll(filepath.Join(src, ".chezmoitemplates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	testkit.CopyFile(t, filepath.Join(root, ".chezmoitemplates/shell-blocks.tmpl"), filepath.Join(src, ".chezmoitemplates/shell-blocks.tmpl"))
	targets := []struct {
		srcName  string
		destName string
		shell    string
	}{
		{"modify_dot_bashrc", ".bashrc", "bash"},
		{"modify_dot_profile", ".profile", "sh"},
		{"modify_dot_zprofile", ".zprofile", "sh"},
		{"modify_dot_zshrc", ".zshrc", "sh"},
	}
	for _, tc := range targets {
		testkit.CopyFile(t, filepath.Join(root, tc.srcName), filepath.Join(src, tc.srcName))
	}
	cfg := filepath.Join(tmp, "chezmoi.toml")
	if err := os.WriteFile(cfg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(tmp, "state.boltdb")
	env := []string{"HOME=" + dest, "PATH=" + os.Getenv("PATH")}
	applyRes := testkit.Run(t, testkit.RunOpts{Env: env, Timeout: 30 * time.Second},
		chezmoiBin, "apply", "--force", "--source", src, "--destination", dest, "--config", cfg, "--persistent-state", state)
	if applyRes.ExitCode != 0 {
		t.Fatalf("chezmoi apply shell templates failed (%d):\n%s\n%s", applyRes.ExitCode, applyRes.Stdout, applyRes.Stderr)
	}
	for _, tc := range targets {
		out := filepath.Join(dest, tc.destName)
		res := testkit.Run(t, testkit.RunOpts{Timeout: 30 * time.Second},
			scBin, "--format=gcc", "--rcfile", rcfile, "--shell="+tc.shell, out)
		if res.ExitCode != 0 {
			t.Fatalf("shellcheck %s (%s) failed (%d):\n%s\n%s", tc.srcName, tc.destName, res.ExitCode, res.Stdout, res.Stderr)
		}
	}
}

func isLowerHexSHA40(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func TestLazyLockPins(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	const rel = "dot_config/nvim/lazy-lock.json"
	data, err := fsx.ReadRootFile(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	var lock map[string]struct {
		Branch string `json:"branch"`
		Commit string `json:"commit"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	if _, ok := lock["lazy.nvim"]; !ok {
		t.Fatalf("%s: missing lazy.nvim entry", rel)
	}
	var bad []string
	for name, entry := range lock {
		if !isLowerHexSHA40(entry.Commit) {
			bad = append(bad, name+" ("+entry.Commit+")")
		}
	}
	slices.Sort(bad)
	if len(bad) > 0 {
		t.Fatalf("%s: invalid commit pin(s): %s", rel, strings.Join(bad, ", "))
	}
}

func TestGlobalMiseLockOffline(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	miseBin := testkit.RequireNativeBinary(t, "mise")
	source := filepath.Join(root, "dot_config", "mise")

	cfgMap := testkit.ReadTOMLMap(t, filepath.Join(source, "config.toml"))
	declared, _ := cfgMap["tools"].(map[string]any)

	lockBytes, err := fsx.ReadRootFile(source, "mise.lock")
	if err != nil {
		t.Fatal(err)
	}
	var lockDoc struct {
		Tools map[string][]struct {
			Options struct {
				Python string `toml:"python"`
			} `toml:"options"`
			UV struct {
				Path string `toml:"path"`
			} `toml:"uv"`
			Aube struct {
				Path string `toml:"path"`
			} `toml:"aube"`
		} `toml:"tools"`
	}
	if err := toml.Unmarshal(lockBytes, &lockDoc); err != nil {
		t.Fatalf("parse dot_config/mise/mise.lock: %v", err)
	}

	// Verify no orphan tools in mise.lock and pypi tools pin python.
	pyVer, _ := declared["python"].(string)
	var findings []string
	for name := range lockDoc.Tools {
		if _, ok := declared[name]; !ok {
			findings = append(findings, name+": orphan tool in dot_config/mise/mise.lock")
		}
	}
	if pyVer != "" {
		for name, raw := range declared {
			if !strings.HasPrefix(name, "pypi:") {
				continue
			}
			tbl, ok := raw.(map[string]any)
			if !ok || tbl["python"] != pyVer {
				findings = append(findings, name+": missing python = "+pyVer)
				continue
			}
			entries := lockDoc.Tools[name]
			if len(entries) == 0 {
				findings = append(findings, name+": missing from dot_config/mise/mise.lock")
			}
			for _, e := range entries {
				if e.Options.Python != pyVer {
					findings = append(findings, name+": lock options missing python = "+pyVer)
				}
			}
		}
	}

	// Verify no orphan sidecar directories under dot_config/mise/exact_locks/.
	referenced := make(map[string]bool)
	for _, entries := range lockDoc.Tools {
		for _, e := range entries {
			for _, p := range []string{e.UV.Path, e.Aube.Path} {
				if rest, ok := strings.CutPrefix(filepath.ToSlash(p), "locks/"); ok && rest != "" {
					referenced[rest] = true
				}
			}
		}
	}
	locksDir := filepath.Join(source, "exact_locks")
	if info, statErr := os.Stat(locksDir); statErr == nil && info.IsDir() {
		err := filepath.WalkDir(locksDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || !d.IsDir() || p == locksDir {
				return walkErr
			}
			entries, rerr := os.ReadDir(p)
			if rerr != nil {
				return rerr
			}
			hasFile := slices.ContainsFunc(entries, func(e os.DirEntry) bool { return !e.IsDir() })
			if !hasFile {
				return nil
			}
			rel, rerr := filepath.Rel(locksDir, p)
			if rerr != nil {
				return rerr
			}
			if !referenced[filepath.ToSlash(rel)] {
				findings = append(findings, "orphan sidecar dir: exact_locks/"+filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(findings)
	if len(findings) > 0 {
		t.Fatalf("dot_config/mise lock validation failed:\n%s", strings.Join(findings, "\n"))
	}

	// Stage dot_config/mise with exact_locks -> locks and verify offline via `mise lock --global --check`.
	ws, cfg := stageGlobalMise(t, root)
	env := []string{
		"HOME=" + ws,
		"PATH=" + os.Getenv("PATH"),
		"MISE_CONFIG_DIR=" + cfg,
		"MISE_GLOBAL_CONFIG_FILE=" + filepath.Join(cfg, "config.toml"),
		"MISE_STATE_DIR=" + filepath.Join(ws, "state-mise"),
		"MISE_SYSTEM_CONFIG_DIR=" + filepath.Join(ws, "system-mise"),
		"MISE_SYSTEM_CONFIG_FILE=" + filepath.Join(ws, "system-mise", "config.toml"),
		"MISE_TRUSTED_CONFIG_PATHS=" + ws,
		"MISE_LOCKED=0",
	}
	res := testkit.Run(t, testkit.RunOpts{Dir: cfg, Env: env, Timeout: 120 * time.Second}, miseBin, "lock", "--global", "--check")
	if res.ExitCode != 0 {
		t.Fatalf("mise lock --global --check failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func stageGlobalMise(tb testing.TB, root string) (ws, cfg string) {
	tb.Helper()
	source := filepath.Join(root, "dot_config", "mise")
	ws = testkit.RealTempDir(tb)
	cfg = filepath.Join(ws, ".config", "mise")
	testkit.CopyFile(tb, filepath.Join(source, "config.toml"), filepath.Join(cfg, "config.toml"))
	testkit.CopyFile(tb, filepath.Join(source, "mise.lock"), filepath.Join(cfg, "mise.lock"))
	locksDir := filepath.Join(source, "exact_locks")
	if info, statErr := os.Stat(locksDir); statErr == nil && info.IsDir() {
		err := filepath.WalkDir(locksDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			rel, rerr := filepath.Rel(locksDir, p)
			if rerr != nil {
				return rerr
			}
			testkit.CopyFile(tb, p, filepath.Join(cfg, "locks", rel))
			return nil
		})
		if err != nil {
			tb.Fatal(err)
		}
	}
	return ws, cfg
}
