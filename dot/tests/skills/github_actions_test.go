package skills_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestSkillWorkflowTemplatesPassArbitre(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	arbitreBin := testkit.RequireNativeBinary(t, "arbitre")
	var templates []string
	for _, abs := range testkit.WorkflowPaths(t) {
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			t.Fatal(err)
		}
		slash := filepath.ToSlash(rel)
		if strings.HasPrefix(slash, "skills/") {
			templates = append(templates, slash)
		}
	}
	if len(templates) == 0 {
		t.Fatal("expected at least one skill workflow template")
	}
	cfgPath := writeStructureOnlyArbitreConfig(t, root, filepath.Join(t.TempDir(), "arbitre.yaml"))
	args := append([]string{"--config-file", cfgPath}, templates...)
	res := testkit.Run(t, testkit.RunOpts{Dir: root}, arbitreBin, args...)
	if res.ExitCode != 0 {
		t.Fatalf("arbitre on skill workflow templates failed (%d):\n%s\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}
