package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func resolveMermaidV13Cmd(tb testing.TB) string {
	tb.Helper()
	node, ok := testkit.NativeBinary("node")
	if !ok {
		return ""
	}
	mise, ok := testkit.NativeBinary("mise")
	if !ok {
		return ""
	}
	res := testkit.Run(tb, testkit.RunOpts{Env: testkit.RealHomeEnv(tb)}, mise, "where", "npm:mermaid@13.0.0")
	if res.ExitCode != 0 {
		return ""
	}
	cli := filepath.Join(strings.TrimSpace(res.Stdout), "node_modules", "mermaid", "dist", "cli.js")
	if _, err := os.Stat(cli); err != nil {
		return ""
	}
	return shellSingleQuote(node) + " " + shellSingleQuote(cli)
}

func runMermaidCheck(tb testing.TB, args ...string) testkit.Result {
	tb.Helper()
	return testkit.RunPythonScript(tb, "skills/diagrams-as-code/references/mermaid/scripts/check_mermaid.py", testkit.RunOpts{
		Env: testkit.BaseEnv(tb, tb.TempDir()),
	}, args...)
}

func TestMermaidCLIBlocksFencesAndIgnoredDirs(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	doc := writeFile(t, tmp, "doc.md", "# Title\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n```python\nprint('skip')\n```\n\n~~~mermaid\ninfo\n~~~\n")
	res := runMermaidCheck(t, "--mermaid-cmd", "true", doc)
	if res.ExitCode != 0 {
		t.Fatalf("valid doc failed: %+v", res)
	}

	broken := writeFile(t, tmp, "broken.md", "# Title\n```mermaid\nflowchart LR\n  A --> B\n")
	bRes := runMermaidCheck(t, "--mermaid-cmd", "true", broken)
	if bRes.ExitCode != 1 || !strings.Contains(bRes.Stderr, broken+":2: error: unclosed mermaid fence") {
		t.Fatalf("unclosed fence unexpected: %+v", bRes)
	}

	docsDir := filepath.Join(tmp, "scan")
	writeFile(t, docsDir, "docs/a.md", "# A\n")
	writeFile(t, docsDir, "docs/b.mmd", "info\n")
	for _, ignored := range []string{"node_modules", ".venv", "vendor", "target"} {
		writeFile(t, docsDir, ignored+"/skip.md", "```mermaid\nunclosed\n")
		writeFile(t, docsDir, ignored+"/skip.mmd", "broken\n")
	}
	if r := runMermaidCheck(t, "--mermaid-cmd", "true", docsDir); r.ExitCode != 0 {
		t.Fatalf("ignored dirs should be skipped: %+v", r)
	}

	plain := writeFile(t, tmp, "plain.md", "# No diagrams here\n")
	if r := runMermaidCheck(t, "--require-blocks", plain); r.ExitCode != 1 {
		t.Fatalf("--require-blocks should fail on plain md: %+v", r)
	}
	if r := runMermaidCheck(t, plain); r.ExitCode != 0 {
		t.Fatalf("plain md without --require-blocks should pass: %+v", r)
	}

	empty := writeFile(t, tmp, "empty.md", "```mermaid\n   \n```\n")
	if r := runMermaidCheck(t, "--mermaid-cmd", "true", empty); r.ExitCode != 1 {
		t.Fatalf("empty mermaid block should fail: %+v", r)
	}
	okMMD := writeFile(t, tmp, "ok.mmd", "info\n")
	if r := runMermaidCheck(t, "--mermaid-cmd", "   ", okMMD); r.ExitCode != 1 {
		t.Fatalf("blank --mermaid-cmd should fail: %+v", r)
	}
}

func TestMermaidGuideAndStrictV13Validation(t *testing.T) {
	t.Parallel()
	cmd := resolveMermaidV13Cmd(t)
	if cmd == "" {
		t.Skip("npm:mermaid@13.0.0 not installed via mise")
	}
	testkit.AcquireHeavy(t)
	guide := filepath.Join(testkit.RepoRoot(t), "skills/diagrams-as-code/references/mermaid")
	guideMD := filepath.Join(guide, "GUIDE.md")
	if r := runMermaidCheck(t, "--mermaid-cmd", cmd, "--strict-warnings", "--require-blocks", guideMD); r.ExitCode != 0 {
		t.Fatalf("mermaid GUIDE.md failed portable strict v13 validation: %+v", r)
	}
	if r := runMermaidCheck(t, "--mermaid-cmd", cmd, "--strict-warnings", "--require-blocks", guide); r.ExitCode != 1 || !strings.Contains(r.Stderr, "--allow-v13-only") {
		t.Fatalf("mermaid catalog should fail portability without --allow-v13-only: %+v", r)
	}
	if r := runMermaidCheck(t, "--mermaid-cmd", cmd, "--strict-warnings", "--allow-v13-only", "--require-blocks", guide); r.ExitCode != 0 {
		t.Fatalf("mermaid guide failed strict v13 validation with --allow-v13-only: %+v", r)
	}
	tmp := t.TempDir()
	bad := writeFile(t, tmp, "bad.mmd", "flowchart LR\n  A -->\n")
	if r := runMermaidCheck(t, "--mermaid-cmd", cmd, bad); r.ExitCode != 1 || !strings.Contains(r.Stderr, bad) {
		t.Fatalf("invalid syntax should fail: %+v", r)
	}
	warn := writeFile(t, tmp, "warn.mmd", "---\nconfig:\n  look: classic\n---\nflowchart LR\n  A --> B\n")
	if r := runMermaidCheck(t, "--mermaid-cmd", cmd, warn); r.ExitCode != 0 {
		t.Fatalf("warning without --strict-warnings should pass: %+v", r)
	}
	if r := runMermaidCheck(t, "--mermaid-cmd", cmd, "--strict-warnings", warn); r.ExitCode != 1 || !strings.Contains(r.Stderr, "LOOK_REMOVED") {
		t.Fatalf("LOOK_REMOVED should fail --strict-warnings: %+v", r)
	}
}

func TestMermaidPortabilityAndExcludes(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()

	v13Cases := []struct {
		name   string
		header string
		body   string
	}{
		{"swimlane", "swimlane", "swimlane LR\n  subgraph A\n    X[\"x\"]\n  end\n"},
		{"agentflow", "agentflow", "agentflow TB\n  input[\"Read\"]\n"},
		{"wardley", "wardley", "wardley\n  title Map\n  anchor User [0.9, 0.5]\n"},
		{"treeView", "treeView", "treeView\n  docs/\n    index.md\n"},
		{"c4-beta", "c4-beta", "c4-beta\n  person dev \"Developer\"\n"},
	}
	for _, tc := range v13Cases {
		md := writeFile(t, tmp, tc.name+".md", "```mermaid\n"+tc.body+"```\n")
		r := runMermaidCheck(t, "--mermaid-cmd", "true", md)
		if r.ExitCode != 1 || !strings.Contains(r.Stderr, tc.header) || !strings.Contains(r.Stderr, "--allow-v13-only") {
			t.Fatalf("%s md should fail portability check: %+v", tc.name, r)
		}
		if r := runMermaidCheck(t, "--mermaid-cmd", "true", "--allow-v13-only", md); r.ExitCode != 0 {
			t.Fatalf("%s md should pass with --allow-v13-only: %+v", tc.name, r)
		}
	}

	frontmatterMD := writeFile(t, tmp, "frontmatter.md", "```mermaid\n---\nconfig:\n  layout: dagre\n---\n%% comment\nwardley\n  title Map\n```\n")
	if r := runMermaidCheck(t, "--mermaid-cmd", "true", frontmatterMD); r.ExitCode != 1 || !strings.Contains(r.Stderr, "wardley") || !strings.Contains(r.Stderr, "--allow-v13-only") {
		t.Fatalf("frontmatter + comment v13-only md should fail portability check: %+v", r)
	}

	betaCases := []struct {
		name  string
		alias string
		want  string
		body  string
	}{
		{"architecture", "architecture", "architecture-beta", "architecture\n  service a(server)[A]\n"},
		{"block", "block", "block-beta", "block\n  A\n"},
		{"sankey", "sankey", "sankey-beta", "sankey\n  A,B,1\n"},
	}
	for _, tc := range betaCases {
		md := writeFile(t, tmp, tc.name+".md", "```mermaid\n"+tc.body+"```\n")
		r := runMermaidCheck(t, "--mermaid-cmd", "true", md)
		if r.ExitCode != 1 || !strings.Contains(r.Stderr, tc.alias) || !strings.Contains(r.Stderr, tc.want) {
			t.Fatalf("%s beta alias should fail and suggest %s: %+v", tc.name, tc.want, r)
		}
	}

	standalone := writeFile(t, tmp, "swimlane.mmd", "swimlane LR\n  subgraph A\n    X[\"x\"]\n  end\n")
	if r := runMermaidCheck(t, "--mermaid-cmd", "true", standalone); r.ExitCode != 0 {
		t.Fatalf("standalone .mmd v13-only file should pass by default: %+v", r)
	}

	scanDir := filepath.Join(tmp, "docs")
	writeFile(t, scanDir, "portable.md", "```mermaid\nflowchart LR\n  A --> B\n```\n")
	writeFile(t, scanDir, "v13/only.md", "```mermaid\nwardley\n  title Map\n```\n")
	if r := runMermaidCheck(t, "--mermaid-cmd", "true", scanDir); r.ExitCode != 1 {
		t.Fatalf("scanDir with v13-only md should fail without --exclude: %+v", r)
	}
	if r := runMermaidCheck(t, "--mermaid-cmd", "true", "--exclude", "*/v13/*.md", scanDir); r.ExitCode != 0 {
		t.Fatalf("scanDir with --exclude should pass: %+v", r)
	}
}
