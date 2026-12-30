package skills_test

import (
	"path/filepath"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestOpenTofuStarterPassesTrivyConfig(t *testing.T) {
	t.Parallel()
	testkit.AcquireHeavy(t)
	root := testkit.RepoRoot(t)
	trivy := testkit.RequireNativeBinary(t, "trivy")
	cfg := filepath.Join(root, "skills/code-security/templates/trivy.yaml")
	dir := filepath.Join(root, "skills/infra/templates/opentofu")
	tmp := t.TempDir()
	cacheDir := sharedTrivyCache
	if cacheDir == "" {
		cacheDir = filepath.Join(tmp, "trivy-cache")
	}
	env := testkit.BaseEnv(t, tmp, "TRIVY_CACHE_DIR="+cacheDir)
	res := testkit.Run(t, testkit.RunOpts{Dir: root, Env: env}, trivy,
		"--quiet",
		"--config", cfg,
		"config",
		"--skip-check-update",
		"--severity", "MEDIUM,HIGH,CRITICAL",
		"--tf-vars", filepath.Join(dir, "terraform.example.tfvars"),
		dir,
	)
	if res.ExitCode != 0 {
		t.Fatalf("trivy config failed for opentofu starter (exit %d):\nstdout:\n%s\nstderr:\n%s", res.ExitCode, res.Stdout, res.Stderr)
	}
}

func TestCloudRunServiceTemplateHasFinOpsLabelsAndProbes(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	svc := testkit.ReadYAMLMap(t, filepath.Join(root, "skills/gcloud/templates/cloud-run/service.yaml"))
	meta, _ := svc["metadata"].(map[string]any)
	labels, _ := meta["labels"].(map[string]any)
	for _, key := range []string{"cloud.googleapis.com/location", "env", "service", "owner", "cost-center"} {
		if _, ok := labels[key]; !ok {
			t.Errorf("service.yaml metadata.labels missing %q", key)
		}
	}
	ann, _ := meta["annotations"].(map[string]any)
	if ann["run.googleapis.com/invoker-iam-disabled"] != "false" {
		t.Errorf("service.yaml invoker-iam-disabled = %v, want \"false\"", ann["run.googleapis.com/invoker-iam-disabled"])
	}
	spec, _ := svc["spec"].(map[string]any)
	tmpl, _ := spec["template"].(map[string]any)
	tmplSpec, _ := tmpl["spec"].(map[string]any)
	containers, _ := tmplSpec["containers"].([]any)
	if len(containers) == 0 {
		t.Fatal("service.yaml missing containers")
	}
	c0, _ := containers[0].(map[string]any)
	for _, probe := range []string{"startupProbe", "readinessProbe"} {
		if _, ok := c0[probe]; !ok {
			t.Errorf("service.yaml containers[0] missing %s", probe)
		}
	}
}
