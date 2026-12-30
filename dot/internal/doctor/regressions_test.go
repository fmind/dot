package doctor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

func TestGitDiffDotSourceDetectsDrift(t *testing.T) {
	t.Parallel()
	s := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"git": "/usr/bin/git"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{ReturnCode: 1}, nil
		},
	}
	changed, detail, err := gitDiffDotSource(t.Context(), s, t.TempDir(), "diff", "--quiet", "v1.0.0", "HEAD")
	if err != nil {
		t.Fatalf("gitDiffDotSource failed: %v", err)
	}
	if !changed || detail != "" {
		t.Fatalf("unexpected drift result: changed=%v detail=%q, want changed=true detail=\"\"", changed, detail)
	}
}
