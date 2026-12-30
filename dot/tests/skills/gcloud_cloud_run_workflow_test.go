package skills_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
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
	wf := testkit.ReadYAMLMap(tb, filepath.Join(testkit.RepoRoot(tb), "skills/gcloud/templates/cloud-run/deploy.yml"))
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
	toolRe := regexp.MustCompile(`\btrivy\b`)
	var sbomStep map[string]any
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

	diPyBytes, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/infra/templates/.dockerignore.python"))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(testkit.SplitLines(string(diPyBytes)), ".python-version") {
		t.Fatal(".dockerignore.python must keep .python-version")
	}
	diGoBytes, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/infra/templates/.dockerignore.go"))
	if err != nil {
		t.Fatal(err)
	}
	diGoLines := testkit.SplitLines(string(diGoBytes))
	for _, allow := range []string{"!pkg/", "!templates/", "!static/", "!web/", "!migrations/", "!sql/"} {
		if !slices.Contains(diGoLines, allow) {
			t.Fatalf(".dockerignore.go missing allowlist entry %q", allow)
		}
	}
}

func TestSecretSeedValidatesBeforeStartingWriter(t *testing.T) {
	t.Parallel()
	depBytes, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "skills/gcloud/references/cloud-run/GUIDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(depBytes), "Seed a runtime secret when authorized")
	if !ok {
		t.Fatal("missing secret seed section in GUIDE.md")
	}
	m := regexp.MustCompile("(?s)```bash\n(.*?)\n\\s*```").FindStringSubmatch(section)
	if m == nil {
		t.Fatal("missing bash snippet in GUIDE.md")
	}
	snippet := m[1]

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
			testkit.WriteArgvStdinRecorder(t, filepath.Join(tools, "gcloud"), writerArgv, writerInput, "")
			env := []string{
				"PATH=" + tools + string(os.PathListSeparator) + "/usr/bin:/bin",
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

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			caseDir := t.TempDir()
			output := writeFile(t, caseDir, "output", "")
			envFile := writeFile(t, caseDir, "environment", "")
			env := []string{
				"PATH=/usr/bin:/bin",
				"GCP_PROJECT_ID=fixture-project",
				"GCP_REGION=europe-west1",
				"GCP_WIF_PROVIDER=projects/123/locations/global/workloadIdentityPools/gh/providers/gh",
				"GCP_DEPLOY_SA=deploy@example.iam.gserviceaccount.com",
				"GCP_RUNTIME_SA=" + tc.runtime,
				"CLOUD_RUN_SERVICE=fixture",
				"DIGEST=" + tc.receipt,
				"GITHUB_OUTPUT=" + output,
				"GITHUB_ENV=" + envFile,
				"IMAGE_REPOSITORY=europe-docker.pkg.dev/project/app/image",
				"RUNNER_TEMP=" + caseDir,
			}
			res := testkit.Run(t, testkit.RunOpts{Env: env}, "bash", "-c", inputsRun)
			code := res.ExitCode
			if code == 0 {
				code = tc.buildExit
			}
			if code == 0 {
				res2 := testkit.Run(t, testkit.RunOpts{Env: env}, "bash", "-c", imageRun)
				code = res2.ExitCode
			}
			if (code == 0) != tc.wantOK {
				t.Fatalf("%s: code=%d wantOK=%v", tc.name, code, tc.wantOK)
			}
			gotOut, _ := os.ReadFile(output)
			wantOut := ""
			if tc.wantOK {
				wantOut = "ref=europe-docker.pkg.dev/project/app/image@" + digest + "\n"
			}
			if string(gotOut) != wantOut {
				t.Fatalf("%s: output=%q want=%q", tc.name, string(gotOut), wantOut)
			}
			gotEnv, _ := os.ReadFile(envFile)
			if tc.wantOK {
				if !strings.Contains(string(gotEnv), "IMAGE=europe-docker.pkg.dev/project/app/image@"+digest) ||
					!strings.Contains(string(gotEnv), "SBOM="+filepath.Join(caseDir, "sbom.cdx.json")) {
					t.Fatalf("%s: unexpected env file: %q", tc.name, string(gotEnv))
				}
			} else if len(gotEnv) != 0 {
				t.Fatalf("%s: expected empty env file, got %q", tc.name, string(gotEnv))
			}
		})
	}
}

func stubCloudRunVerify(invokedPath string, args []string) int {
	raw, err := os.ReadFile(os.Getenv("FIXTURE"))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var fixture struct {
		Service    jsontext.Value `json:"service"`
		IAM        jsontext.Value `json:"iam"`
		UnauthCode string         `json:"unauth_code"`
		AuthCode   string         `json:"auth_code"`
		IAMFail    bool           `json:"iam_fail"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	switch filepath.Base(invokedPath) {
	case "gcloud":
		switch {
		case slices.Contains(args, "describe"):
			fmt.Println(string(fixture.Service))
		case slices.Contains(args, "get-iam-policy"):
			if fixture.IAMFail {
				return 1
			}
			fmt.Println(string(fixture.IAM))
		case slices.Contains(args, "print-identity-token"):
			fmt.Println("fixture-id-token")
		default:
			return 1
		}
	case "curl":
		if slices.Contains(args, "-K") {
			stdinBytes, _ := io.ReadAll(os.Stdin)
			if !strings.Contains(string(stdinBytes), "Authorization: Bearer fixture-id-token") {
				return 1
			}
			fmt.Print(fixture.AuthCode)
			return 0
		}
		fmt.Print(fixture.UnauthCode)
	}
	return 0
}

func TestPrivateDeploymentRequiresBothAccessPostconditions(t *testing.T) {
	t.Parallel()
	steps := cloudRunWorkflowSteps(t)
	attestIdx, deployIdx, verifyIdx, promoteIdx := -1, -1, -1, -1
	for i, s := range steps {
		switch s["name"] {
		case "Attest image provenance":
			attestIdx = i
		case "Deploy private candidate revision":
			deployIdx = i
		case "Verify private IAM and probe candidate":
			verifyIdx = i
		case "Promote verified revision":
			promoteIdx = i
		}
	}
	if attestIdx < 0 || deployIdx <= attestIdx || verifyIdx <= deployIdx || promoteIdx <= verifyIdx {
		t.Fatalf("bad step ordering: attest=%d deploy=%d verify=%d promote=%d", attestIdx, deployIdx, verifyIdx, promoteIdx)
	}
	deployRun, _ := steps[deployIdx]["run"].(string)
	if !strings.Contains(deployRun, "--invoker-iam-check") || !strings.Contains(deployRun, "--no-allow-unauthenticated") {
		t.Fatalf("deploy step missing private flags: %s", deployRun)
	}
	verifyRun, _ := steps[verifyIdx]["run"].(string)
	jq := testkit.RequireNativeBinary(t, "jq")

	baseSvc := func(invokerDisabledAnn string, v2Disabled bool) map[string]any {
		svc := map[string]any{
			"metadata": map[string]any{
				"annotations": map[string]any{"run.googleapis.com/invoker-iam-disabled": invokerDisabledAnn},
			},
			"status": map[string]any{
				"url": "https://fixture.run.app",
				"traffic": []map[string]any{
					{"tag": "candidate", "revisionName": "fixture-00002", "url": "https://candidate---fixture.run.app"},
				},
			},
		}
		if v2Disabled {
			svc["invokerIamDisabled"] = true
		}
		return svc
	}

	cases := []struct {
		name               string
		invokerDisabledAnn string
		v2Disabled         bool
		iam                map[string]any
		iamFail            bool
		unauthCode         string
		authCode           string
		wantOK             bool
	}{
		{
			name:               "private-ok",
			invokerDisabledAnn: "false",
			iam:                map[string]any{"bindings": []map[string]any{{"role": "roles/run.invoker", "members": []string{"serviceAccount:caller@example.iam.gserviceaccount.com"}}}},
			unauthCode:         "403",
			authCode:           "200",
			wantOK:             true,
		},
		{
			name:               "empty-bindings-ok",
			invokerDisabledAnn: "false",
			iam:                map[string]any{"etag": "Bw=="},
			unauthCode:         "401",
			authCode:           "200",
			wantOK:             true,
		},
		{
			name:               "invoker-iam-disabled-annotation",
			invokerDisabledAnn: "true",
			iam:                map[string]any{"etag": "Bw=="},
			unauthCode:         "403",
			authCode:           "200",
			wantOK:             false,
		},
		{
			name:               "v2-invoker-iam-disabled",
			invokerDisabledAnn: "false",
			v2Disabled:         true,
			iam:                map[string]any{"etag": "Bw=="},
			unauthCode:         "403",
			authCode:           "200",
			wantOK:             false,
		},
		{
			name:               "public-allUsers",
			invokerDisabledAnn: "false",
			iam:                map[string]any{"bindings": []map[string]any{{"role": "roles/run.invoker", "members": []string{"allUsers"}}}},
			unauthCode:         "403",
			authCode:           "200",
			wantOK:             false,
		},
		{
			name:               "public-allAuthenticatedUsers",
			invokerDisabledAnn: "false",
			iam:                map[string]any{"bindings": []map[string]any{{"role": "roles/run.invoker", "members": []string{"allAuthenticatedUsers"}}}},
			unauthCode:         "403",
			authCode:           "200",
			wantOK:             false,
		},
		{
			name:               "iam-read-fails",
			invokerDisabledAnn: "false",
			iam:                map[string]any{},
			iamFail:            true,
			unauthCode:         "403",
			authCode:           "200",
			wantOK:             false,
		},
		{
			name:               "unauth-returns-200",
			invokerDisabledAnn: "false",
			iam:                map[string]any{"etag": "Bw=="},
			unauthCode:         "200",
			authCode:           "200",
			wantOK:             false,
		},
		{
			name:               "auth-health-fails-500",
			invokerDisabledAnn: "false",
			iam:                map[string]any{"etag": "Bw=="},
			unauthCode:         "403",
			authCode:           "500",
			wantOK:             false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			svc := baseSvc(tc.invokerDisabledAnn, tc.v2Disabled)
			fixturePath := writeFile(t, tmp, "fixture.json", mustJSON(t, map[string]any{
				"service":     svc,
				"iam":         tc.iam,
				"iam_fail":    tc.iamFail,
				"unauth_code": tc.unauthCode,
				"auth_code":   tc.authCode,
			}))
			ghOut := writeFile(t, tmp, "github_output", "")
			testkit.WriteStub(t, filepath.Join(tmp, "gcloud"), "cloudrun-verify")
			testkit.WriteStub(t, filepath.Join(tmp, "curl"), "cloudrun-verify")
			env := []string{
				"PATH=" + tmp + string(os.PathListSeparator) + filepath.Dir(jq) + string(os.PathListSeparator) + "/usr/bin:/bin",
				"GITHUB_OUTPUT=" + ghOut,
				"FIXTURE=" + fixturePath,
				"GCP_PROJECT_ID=fixture-project",
				"GCP_REGION=europe-west1",
				"CLOUD_RUN_SERVICE=fixture",
			}
			res := testkit.Run(t, testkit.RunOpts{Dir: tmp, Env: env, Timeout: 60 * time.Second}, "bash", "-c", verifyRun)
			if (res.ExitCode == 0) != tc.wantOK {
				t.Fatalf("%s: exit=%d wantOK=%v stderr=%s", tc.name, res.ExitCode, tc.wantOK, res.Stderr)
			}
			if tc.wantOK {
				gotOut, _ := os.ReadFile(ghOut)
				if string(gotOut) != "revision=fixture-00002\n" {
					t.Fatalf("%s: GITHUB_OUTPUT = %q, want revision=fixture-00002", tc.name, string(gotOut))
				}
			}
		})
	}
}
