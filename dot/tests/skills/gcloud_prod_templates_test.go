package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestGCPProductionOpenTofuTemplatesPassTrivyConfig(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	trivy := testkit.RequireNativeBinary(t, "trivy")
	cfg := filepath.Join(root, "skills/code-security/references/trivy/templates/trivy.yaml")
	dirs := []string{
		"skills/gcloud/references/observability-sre/templates",
		"skills/gcloud/references/data-resilience/templates",
		"skills/gcloud/references/networking-edge/templates",
	}
	for _, rel := range dirs {
		t.Run(rel, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			env := testkit.BaseEnv(t, tmp, "TRIVY_CACHE_DIR="+filepath.Join(tmp, "trivy-cache"))
			res := testkit.Run(t, testkit.RunOpts{Dir: root, Env: env}, trivy,
				"--quiet",
				"--config", cfg,
				"config",
				"--skip-check-update",
				"--severity", "MEDIUM,HIGH,CRITICAL",
				filepath.Join(root, rel),
			)
			if res.ExitCode != 0 {
				t.Fatalf("trivy config failed for %s (exit %d):\nstdout:\n%s\nstderr:\n%s", rel, res.ExitCode, res.Stdout, res.Stderr)
			}
		})
	}
}

func TestCloudRunServiceTemplateHasFinOpsLabelsAndProbes(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	svc := readYAMLMap(t, filepath.Join(root, "skills/gcloud/references/cloud-run/templates/service.yaml"))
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

func TestGoTelemetryTemplateConfiguresParentBasedRatioSampler(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "skills/go/references/foundation/templates/telemetry.go.template"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"sdktrace.WithSampler",
		"sdktrace.ParentBased",
		"sdktrace.TraceIDRatioBased",
		"OTEL_TRACES_SAMPLER_ARG",
		"!(parsed >= 0 && parsed <= 1)",
		"groups",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("telemetry.go.template missing %q", want)
		}
	}
}

func TestGCPProductionOpenTofuInvariants(t *testing.T) {
	t.Parallel()
	root := testkit.RepoRoot(t)
	monBytes, err := os.ReadFile(filepath.Join(root, "skills/gcloud/references/observability-sre/templates/monitoring.tf"))
	if err != nil {
		t.Fatal(err)
	}
	mon := string(monBytes)
	for _, want := range []string{
		"space = var.google_chat_space_id",
		`data "google_project" "current"`,
		`projects/${data.google_project.current.number}`,
		`resource "google_monitoring_alert_policy" "uptime"`,
		`resource "google_pubsub_subscription" "alerts_pull"`,
		`httpRequest.requestMethod=~\"^(?:GET|HEAD)$\"`,
	} {
		if !strings.Contains(mon, want) {
			t.Errorf("monitoring.tf missing %q", want)
		}
	}
	if strings.Contains(mon, "room_id =") {
		t.Error("monitoring.tf must use labels.space instead of room_id for google_chat")
	}

	drBytes, err := os.ReadFile(filepath.Join(root, "skills/gcloud/references/data-resilience/templates/data-resilience.tf"))
	if err != nil {
		t.Fatal(err)
	}
	dr := string(drBytes)
	for _, want := range []string{
		"disk_autoresize_limit = 100",
		"ignore_changes  = [settings[0].disk_size]",
		`resource "google_pubsub_subscription" "events_dlq_pull"`,
		"gcp-sa-pubsub.iam.gserviceaccount.com",
	} {
		if !strings.Contains(dr, want) {
			t.Errorf("data-resilience.tf missing %q", want)
		}
	}

	edgeBytes, err := os.ReadFile(filepath.Join(root, "skills/gcloud/references/networking-edge/templates/edge-lb.tf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(edgeBytes), `variable "enable_iap"`) {
		t.Error("edge-lb.tf missing optional enable_iap variable")
	}
}
