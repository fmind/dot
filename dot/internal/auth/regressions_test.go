package auth

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
)

func TestLoginExplicitConfigCheckUsageAndGrantRemoveScopes(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	s := app.New(missing, true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	s.ConfigExplicit = true
	if err := Run(t.Context(), s, Options{Provider: "gcp", DryRun: true, AsJSON: true}); err == nil {
		t.Fatal("expected explicit missing -c to fail closed on login gcp --dry-run")
	}

	s2 := app.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	err := Run(t.Context(), s2, Options{Provider: "bogus", Check: true})
	if _, ok := errors.AsType[*errs.UsageError](err); !ok {
		t.Fatalf("login --check bogus = %v, want UsageError", err)
	}

	var out bytes.Buffer
	s3 := app.New("", true, strings.NewReader(""), &out, &bytes.Buffer{})
	if err := Run(t.Context(), s3, Options{Provider: "github", DryRun: true, AsJSON: true, Grants: []string{"user:follow"}}); err != nil {
		t.Fatalf("login github --grant --dry-run failed: %v", err)
	}
	var doc struct {
		Providers []struct {
			RemoveScopes []string `json:"remove_scopes"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Providers) != 1 || len(doc.Providers[0].RemoveScopes) == 0 {
		t.Fatalf("expected non-empty remove_scopes on github --grant dry-run: %s", out.String())
	}
}
