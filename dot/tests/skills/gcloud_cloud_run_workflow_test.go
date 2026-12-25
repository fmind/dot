package skills_test

import (
	"encoding/json/v2"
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

func cloudRunWorkflowSteps(tb testing.TB) []map[string]any {
	tb.Helper()
	wf := readYAMLMap(tb, filepath.Join(testkit.RepoRoot(tb), "skills/gcloud/references/cloud-run/templates/deploy.yml"))
	jobs, _ := wf["jobs"].(map[string]any)
	job, _ := jobs["deploy-cloud-run"].(map[string]any)
	rawSteps, _ := job["steps"].([]any)
	out := make([]map[string]any, 0, len(rawSteps))
	for _, s := range rawSteps {
		if m, ok := s.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestCloudRunInstallsExactImageToolsBeforePush(t *testing.T) {
	t.Parallel()
	steps := cloudRunWorkflowSteps(t)
	setupIdx, pushIdx, firstUseIdx := -1, -1, -1
	toolRe := regexp.MustCompile(`\b(?:cosign|trivy)\b`)
	var sbomStep, resolveStep map[string]any
	for i, s := range steps {
		uses, _ := s["uses"].(string)
		run, _ := s["run"].(string)
		if strings.HasPrefix(uses, "jdx/mise-action@") && setupIdx < 0 {
			setupIdx = i
		}
		if strings.HasPrefix(uses, "docker/build-push-action@") && pushIdx < 0 {
			pushIdx = i
		}
		if firstUseIdx < 0 && toolRe.MatchString(run) {
			firstUseIdx = i
		}
		if s["name"] == "Scan image and generate SBOM" {
			sbomStep = s
		}
		if s["id"] == "candidate" {
			resolveStep = s
		}
	}
	if setupIdx < 0 || pushIdx < 0 || firstUseIdx < 0 {
		t.Fatalf("missing steps: setup=%d push=%d firstUse=%d", setupIdx, pushIdx, firstUseIdx)
	}
	build := steps[pushIdx]
	bw, _ := build["with"].(map[string]any)
	if push, _ := bw["push"].(bool); !push {
		t.Fatalf("build push = %v, want true", bw["push"])
	}
	tags, _ := bw["tags"].(string)
	if !strings.HasSuffix(tags, ":candidate-${{ github.sha }}") {
		t.Fatalf("unexpected tags: %s", tags)
	}
	if _, hasCont := build["continue-on-error"]; hasCont {
		t.Fatal("build must not have continue-on-error")
	}
	if setupIdx >= min(firstUseIdx, pushIdx) {
		t.Fatalf("setup (%d) must precede firstUse (%d) and push (%d)", setupIdx, firstUseIdx, pushIdx)
	}
	sw, _ := steps[setupIdx]["with"].(map[string]any)
	if _, hasTV := sw["tool_versions"]; hasTV {
		t.Fatal("mise-action must not pin tool_versions")
	}
	if run, _ := sbomStep["run"].(string); !strings.Contains(run, "--scanners ''") {
		t.Fatalf("SBOM step missing --scanners '': %s", run)
	}
	if run, _ := resolveStep["run"].(string); !strings.Contains(run, "verify-private.jq") || !strings.Contains(run, "--arg mode resolve") {
		t.Fatalf("candidate step missing verify-private.jq resolve mode: %s", run)
	}
	diBytes, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/infra/references/containerize/templates/.dockerignore"))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(splitLines(string(diBytes)), ".python-version") {
		t.Fatal(".dockerignore must keep .python-version")
	}
}

func TestSecretSeedValidatesBeforeStartingWriter(t *testing.T) {
	t.Parallel()
	depBytes, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/gcloud/references/cloud-run/references/deployment.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(depBytes), "Seed a runtime secret when authorized")
	if !ok {
		t.Fatal("missing secret seed section in deployment.md")
	}
	m := regexp.MustCompile("(?s)```bash\n(.*?)\n\\s*```").FindStringSubmatch(section)
	if m == nil {
		t.Fatal("missing bash snippet in deployment.md")
	}
	snippet := m[1]
	py := testkit.RequireNativeBinary(t, "python3")

	cases := []struct {
		name   string
		hasKey bool
		apiKey string
		wantOK bool
	}{
		{"literal-shell-chars", true, "literal $(text) `value`", true},
		{"preserve-spaces", true, "preserve spaces ", true},
		{"unset", false, "", false},
		{"empty", true, "", false},
		{"embedded-newline", true, "invalid\nline", false},
		{"embedded-cr", true, "invalid\rline", false},
		{"trailing-newline", true, "trailing newline\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			tools := filepath.Join(tmp, "bin")
			work := filepath.Join(tmp, "work")
			if err := os.MkdirAll(work, 0o755); err != nil {
				t.Fatal(err)
			}
			writerInput := filepath.Join(tmp, "writer-input")
			writerArgv := filepath.Join(tmp, "writer-argv")
			gcloud := fmt.Sprintf("#!%s\nimport json, os, pathlib, sys\npathlib.Path(os.environ['WRITER_ARGV']).write_text(json.dumps(sys.argv[1:]))\npathlib.Path(os.environ['WRITER_INPUT']).write_bytes(sys.stdin.buffer.read())\n", py)
			testkit.WriteExecutable(t, filepath.Join(tools, "gcloud"), gcloud, 0o700)
			env := []string{
				"PATH=" + tools + string(os.PathListSeparator) + "/usr/bin:/bin",
				"WRITER_INPUT=" + writerInput,
				"WRITER_ARGV=" + writerArgv,
			}
			if tc.hasKey {
				env = append(env, "API_KEY="+tc.apiKey)
			}
			res := testkit.Run(t, testkit.RunOpts{Dir: work, Env: env, Timeout: 60 * time.Second}, "bash", "-c", snippet)
			if (res.ExitCode == 0) != tc.wantOK {
				t.Fatalf("exit=%d wantOK=%v stderr=%s", res.ExitCode, tc.wantOK, res.Stderr)
			}
			_, statErr := os.Stat(writerInput)
			if (statErr == nil) != tc.wantOK {
				t.Fatalf("writer started=%v, wantOK=%v", statErr == nil, tc.wantOK)
			}
			if tc.wantOK {
				gotIn, _ := os.ReadFile(writerInput)
				if string(gotIn) != tc.apiKey {
					t.Fatalf("writer stdin = %q, want %q", string(gotIn), tc.apiKey)
				}
				argvBytes, _ := os.ReadFile(writerArgv)
				var argv []string
				if err := json.Unmarshal(argvBytes, &argv); err != nil {
					t.Fatal(err)
				}
				wantArgv := []string{"secrets", "versions", "add", "api-key", "--project=<project>", "--data-file=-"}
				if diff := cmp.Diff(wantArgv, argv); diff != "" {
					t.Fatalf("writer argv mismatch (-want +got):\n%s", diff)
				}
			}
			entries, _ := os.ReadDir(work)
			if len(entries) != 0 || res.Stdout != "" {
				t.Fatalf("unexpected workdir files or stdout: entries=%v stdout=%q", entries, res.Stdout)
			}
			if tc.apiKey != "" && strings.Contains(res.Stderr, tc.apiKey) {
				t.Fatalf("secret leaked in stderr: %q", res.Stderr)
			}
		})
	}
}

func TestCloudRunBuildReceiptAndRuntimeIdentityFailClosed(t *testing.T) {
	t.Parallel()
	steps := cloudRunWorkflowSteps(t)
	inputsIdx, buildIdx, imageIdx := -1, -1, -1
	for i, s := range steps {
		if s["name"] == "Validate deployment inputs" {
			inputsIdx = i
		}
		if s["id"] == "build" {
			buildIdx = i
		}
		if s["id"] == "image" {
			imageIdx = i
		}
	}
	if inputsIdx < 0 || buildIdx <= inputsIdx || imageIdx <= buildIdx {
		t.Fatalf("bad step order: inputs=%d build=%d image=%d", inputsIdx, buildIdx, imageIdx)
	}
	if _, ok := steps[buildIdx]["continue-on-error"]; ok {
		t.Fatal("build must not have continue-on-error")
	}
	if _, ok := steps[imageIdx]["if"]; ok {
		t.Fatal("image must not have if condition")
	}
	inputsRun, _ := steps[inputsIdx]["run"].(string)
	imageRun, _ := steps[imageIdx]["run"].(string)
	digest := "sha256:" + strings.Repeat("a", 64)
	multiJSON, err := json.Marshal([]string{digest, digest})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, receipt, runtime string
		buildExit              int
		wantOK                 bool
	}{
		{"success", digest, "runtime@example.iam.gserviceaccount.com", 0, true},
		{"failed-build", digest, "runtime@example.iam.gserviceaccount.com", 7, false},
		{"missing-receipt", "", "runtime@example.iam.gserviceaccount.com", 0, false},
		{"tag-receipt", "image:latest", "runtime@example.iam.gserviceaccount.com", 0, false},
		{"malformed-digest", "sha256:short", "runtime@example.iam.gserviceaccount.com", 0, false},
		{"multiple-receipts", string(multiJSON), "runtime@example.iam.gserviceaccount.com", 0, false},
		{"newline-injection", digest + "\nINJECTED=value", "runtime@example.iam.gserviceaccount.com", 0, false},
		{"missing-runtime", digest, "", 0, false},
	}

	for _, errexit := range []bool{false, true} {
		mode := "no-errexit"
		if errexit {
			mode = "errexit"
		}
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			shellArgs := []string{"-o", "pipefail", "-c"}
			if errexit {
				shellArgs = []string{"-e", "-o", "pipefail", "-c"}
			}
			for _, tc := range cases {
				caseDir := filepath.Join(t.TempDir(), tc.name)
				if err := os.MkdirAll(caseDir, 0o755); err != nil {
					t.Fatal(err)
				}
				output := writeFile(t, caseDir, "output", "")
				envFile := writeFile(t, caseDir, "environment", "")
				env := []string{
					"PATH=/usr/bin:/bin",
					"DIGEST=" + tc.receipt,
					"GCP_RUNTIME_SA=" + tc.runtime,
					"GITHUB_OUTPUT=" + output,
					"GITHUB_ENV=" + envFile,
					"IMAGE_REPOSITORY=europe-docker.pkg.dev/project/app/image",
					"RUNNER_TEMP=" + caseDir,
				}
				res := testkit.Run(t, testkit.RunOpts{Env: env}, "bash", append(shellArgs, inputsRun)...)
				code := res.ExitCode
				if code == 0 {
					code = tc.buildExit
				}
				if code == 0 {
					res2 := testkit.Run(t, testkit.RunOpts{Env: env}, "bash", append(shellArgs, imageRun)...)
					code = res2.ExitCode
				}
				if (code == 0) != tc.wantOK {
					t.Fatalf("%s/%s: code=%d wantOK=%v", mode, tc.name, code, tc.wantOK)
				}
				gotOut, _ := os.ReadFile(output)
				wantOut := ""
				if tc.wantOK {
					wantOut = "ref=europe-docker.pkg.dev/project/app/image@" + digest + "\n"
				}
				if string(gotOut) != wantOut {
					t.Fatalf("%s/%s: output=%q want=%q", mode, tc.name, string(gotOut), wantOut)
				}
				gotEnv, _ := os.ReadFile(envFile)
				if tc.wantOK {
					if !strings.Contains(string(gotEnv), "IMAGE=europe-docker.pkg.dev/project/app/image@"+digest) ||
						!strings.Contains(string(gotEnv), "SBOM="+filepath.Join(caseDir, "sbom.cdx.json")) {
						t.Fatalf("%s/%s: unexpected env file: %q", mode, tc.name, string(gotEnv))
					}
				} else if len(gotEnv) != 0 {
					t.Fatalf("%s/%s: expected empty env file, got %q", mode, tc.name, string(gotEnv))
				}
			}
		})
	}
}

func TestPrivateDeploymentRequiresBothAccessPostconditions(t *testing.T) {
	t.Parallel()
	steps := cloudRunWorkflowSteps(t)
	deployIdx, attestSBOMIdx, attestProvIdx, verifyIdx := -1, -1, -1, -1
	for i, s := range steps {
		uses, _ := s["uses"].(string)
		if strings.HasPrefix(uses, "google-github-actions/deploy-cloudrun@") {
			deployIdx = i
		}
		if s["name"] == "Sign, attest, and verify image" {
			attestSBOMIdx = i
		}
		if s["name"] == "Attest build provenance" {
			attestProvIdx = i
		}
		if s["name"] == "Verify private invocation" {
			verifyIdx = i
		}
	}
	dw := fmt.Sprint(steps[deployIdx]["with"])
	if !strings.Contains(dw, "--invoker-iam-check") || !strings.Contains(dw, "--no-allow-unauthenticated") {
		t.Fatalf("deploy step missing private flags: %s", dw)
	}
	if attestSBOMIdx < 0 || attestProvIdx <= attestSBOMIdx || deployIdx <= attestProvIdx || verifyIdx <= deployIdx {
		t.Fatalf("bad step ordering: sbom=%d prov=%d deploy=%d verify=%d", attestSBOMIdx, attestProvIdx, deployIdx, verifyIdx)
	}
	verifyRun, _ := steps[verifyIdx]["run"].(string)
	py := testkit.RequireNativeBinary(t, "python3")
	jq := testkit.RequireNativeBinary(t, "jq")
	helperPath := filepath.Join(testkit.RepoRoot(t), "skills/gcloud/references/cloud-run/templates/verify-private.jq")

	problems := []string{
		"none", "implicit-default", "etag-only-empty-policy", "disabled", "v2-disabled",
		"unknown-setting", "wrong-service", "service-public", "project-public",
		"empty-policy-object", "malformed-policy", "policy-read-fails", "conditional-custom-role",
	}
	for _, problem := range problems {
		t.Run(problem, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			meta := map[string]any{
				"name":        "fixture",
				"annotations": map[string]any{"run.googleapis.com/invoker-iam-disabled": "false"},
			}
			service := map[string]any{"metadata": meta}
			policies := map[string]any{
				"service": map[string]any{"bindings": []any{}},
				"project": map[string]any{"bindings": []any{}},
			}
			switch problem {
			case "implicit-default":
				delete(meta, "annotations")
			case "etag-only-empty-policy":
				policies["service"] = map[string]any{"etag": "ACAB"}
			case "v2-disabled":
				service["invokerIamDisabled"] = true
			case "disabled":
				meta["annotations"] = map[string]any{"run.googleapis.com/invoker-iam-disabled": "true"}
			case "unknown-setting":
				meta["annotations"] = map[string]any{"run.googleapis.com/invoker-iam-disabled": "unknown"}
			case "wrong-service":
				meta["name"] = "other"
			case "service-public", "project-public", "conditional-custom-role":
				role := "roles/run.invoker"
				if problem == "conditional-custom-role" {
					role = "projects/fixture/roles/customInvoker"
				}
				member := "allUsers"
				key := "service"
				if problem == "project-public" {
					member = "allAuthenticatedUsers"
					key = "project"
				}
				policies[key] = map[string]any{
					"bindings": []any{
						map[string]any{
							"role":      role,
							"members":   []string{member},
							"condition": map[string]any{"expression": "false"},
						},
					},
				}
			case "empty-policy-object":
				policies["service"] = map[string]any{}
			case "malformed-policy":
				policies["service"] = map[string]any{"bindings": "unknown"}
			}
			fixtureBytes, err := json.Marshal(map[string]any{
				"service":  service,
				"policies": policies,
				"problem":  problem,
			})
			if err != nil {
				t.Fatal(err)
			}
			fixturePath := writeFile(t, tmp, "fixture.json", string(fixtureBytes))
			gcloud := fmt.Sprintf(`#!%s
import json, os, sys
from pathlib import Path
fixture = json.loads(Path(os.environ["FIXTURE"]).read_text())
if "describe" in sys.argv:
    print(json.dumps(fixture["service"]))
elif fixture["problem"] == "policy-read-fails":
    sys.exit(1)
else:
    print(json.dumps(fixture["policies"]["project" if "projects" in sys.argv else "service"]))
`, py)
			testkit.WriteExecutable(t, filepath.Join(tmp, "gcloud"), gcloud, 0o755)
			copyFile(t, helperPath, filepath.Join(tmp, ".github/scripts/verify-private.jq"))
			env := []string{
				"PATH=" + tmp + string(os.PathListSeparator) + filepath.Dir(jq) + string(os.PathListSeparator) + filepath.Dir(py) + string(os.PathListSeparator) + "/usr/bin:/bin",
				"RUNNER_TEMP=" + tmp,
				"FIXTURE=" + fixturePath,
				"GCP_PROJECT=fixture-project",
				"GCP_REGION=europe-west1",
				"CLOUDRUN_SERVICE=fixture",
			}
			res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env, Timeout: 60 * time.Second}, "bash", "-e", "-o", "pipefail", "-c", verifyRun)
			wantOK := problem == "none" || problem == "implicit-default" || problem == "etag-only-empty-policy"
			if (res.ExitCode == 0) != wantOK {
				t.Fatalf("problem=%s exit=%d wantOK=%v stderr=%s", problem, res.ExitCode, wantOK, res.Stderr)
			}
		})
	}
}
