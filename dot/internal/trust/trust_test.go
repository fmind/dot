package trust_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/state"
	"github.com/fmind/dot/dot/internal/trust"
)

func TestGitHubOwnerValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		origin string
		want   string
		ok     bool
	}{
		{"https://github.com/fmind/dot.git", "fmind", true},
		{"ssh://git@github.com:22/fmind/dot.git", "fmind", true},
		{"git@github.com:fmind/dot.git", "fmind", true},
		{"https://github.com:8443/fmind/dot.git", "", false},
		{"https://evil.com/fmind/dot.git", "", false},
		{"https://" + "user:pass" + "@github.com/fmind/dot.git", "", false},
		{"https://a@b@github.com/fmind/dot.git", "", false},
		{"https://github.com/%66mind/dot.git", "", false},
		{"https://github.com/fmind/dot.git%00", "", false},
		{"https://github.com.evil.com/fmind/dot.git", "", false},
		{"https://sub.github.com/fmind/dot.git", "", false},
		{"ssh://git@github.com:2222/fmind/dot.git", "", false},
		{"git@github.com:fmind/dot.git?x=1", "", false},
		{"git@github.com:fmind/dot.git#frag", "", false},
		{"git@" + "evil.com:fmind/dot.git", "", false},
	}
	for _, tc := range cases {
		got, ok := trust.GitHubOwner(tc.origin)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("GitHubOwner(%q) = (%q, %v), want (%q, %v)", tc.origin, got, ok, tc.want, tc.ok)
		}
	}
}

func TestTrustDryRunCheckAndApplyJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := filepath.Join(home, "proj")
	for _, d := range []string{
		folder,
		filepath.Join(home, ".gemini/antigravity-cli"),
		filepath.Join(home, ".copilot"),
		filepath.Join(home, ".pi/agent"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".copilot/config.json"), []byte("// header\n{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	s := state.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	s.Home = home

	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{"all"}, Check: true}); errs.CodeOf(err) != errs.CodeUsage {
		t.Fatalf("expected usage error for --check all, got %v", err)
	}

	err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, Check: true, AsJSON: true})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 {
		t.Fatalf("expected SilentExitError(1), got %v", err)
	}

	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, DryRun: true, AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	var dryDoc struct {
		Schema string `json:"schema"`
		Mode   string `json:"mode"`
	}
	if err := json.Unmarshal(out.Bytes(), &dryDoc); err != nil {
		t.Fatal(err)
	}
	if dryDoc.Schema != "dot.trust/v1" || dryDoc.Mode != "dry_run" {
		t.Fatalf("unexpected dry doc: %+v", dryDoc)
	}

	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}}); err != nil {
		t.Fatal(err)
	}
	copilotData, _ := os.ReadFile(filepath.Join(home, ".copilot/config.json"))
	if !strings.HasPrefix(string(copilotData), "// header\n") {
		t.Fatalf("copilot header comment lost:\n%s", copilotData)
	}
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{folder}, Check: true}); err != nil {
		t.Fatalf("expected check pass after trust apply, got %v", err)
	}

	// Empty `all` mode serializes folders as [] (never null), and trusting $HOME itself is refused.
	out.Reset()
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{"all"}, DryRun: true, AsJSON: true}); err != nil {
		t.Fatalf("dry-run all failed: %v", err)
	}
	if !strings.Contains(out.String(), `"folders":[]`) && !strings.Contains(out.String(), `"folders": []`) {
		t.Fatalf("expected empty folders JSON array, got: %s", out.String())
	}
	if err := trust.Run(t.Context(), s, trust.Options{Targets: []string{home}}); errs.CodeOf(err) != errs.CodeRuntime || !strings.Contains(err.Error(), "home directory") {
		t.Fatalf("expected runtime refusal trusting $HOME, got %v", err)
	}
}
