package finops_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/finops"
)

func TestEvaluateScenarioAndRun(t *testing.T) {
	t.Parallel()
	raw := []byte(`{
		"p90_spike_mult": "1.5",
		"one_time_items": [{"name": "setup", "amount": "500"}],
		"cloud_items": [{"name": "db", "unit_price": "100", "units": 2, "monthly_growth": "0.05"}],
		"llm_workloads": [{
			"name": "agent",
			"turns": 5,
			"base_input_tokens": 10000,
			"turn_growth_tokens": 5000,
			"output_tokens": 1000,
			"cache_hit_ratio": "0.80",
			"input_per_1m": "2.00",
			"output_per_1m": "10.00",
			"requests_per_month": 10000,
			"compaction_cap_tokens": 15000
		}]
	}`)
	rep, err := finops.EvaluateScenario(raw, 12)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Totals.CloudMonthlyUSD != "200.00" || rep.Totals.OneTimeTotalUSD != "500.00" || rep.Totals.P90SpikeMult != "1.5000" {
		t.Fatalf("unexpected totals: %+v", rep.Totals)
	}
	if rep.LLMWorkloads[0].CompactedInputTokensPerSession != "70000" || *rep.LLMWorkloads[0].CacheBreakevenHitRatio != "0.2174" {
		t.Fatalf("unexpected llm: %+v", rep.LLMWorkloads[0])
	}

	var out, errBuf bytes.Buffer
	st := dotcli.New("", true, bytes.NewReader(raw), &out, &errBuf)
	if err := finops.Run(st, finops.Options{Scenario: "-", Months: 12}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "FinOps TCO (12mo):") || !strings.Contains(out.String(), "P90 total $") {
		t.Fatalf("unexpected text output: %q", out.String())
	}

	var jOut bytes.Buffer
	stJ := dotcli.New("", true, bytes.NewReader(raw), &jOut, &errBuf)
	if err := finops.Run(stJ, finops.Options{Scenario: "-", Months: 12, AsJSON: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(jOut.String(), `"p90_horizon_total_usd"`) {
		t.Fatalf("unexpected json output: %q", jOut.String())
	}

	// Usage error on invalid --months.
	if err := finops.Run(st, finops.Options{Scenario: "-", Months: 0}); err == nil {
		t.Fatal("expected usage error")
	} else if _, ok := errors.AsType[*errs.UsageError](err); !ok {
		t.Fatalf("expected *errs.UsageError, got %T", err)
	}

	// Symlink file refused.
	dir := t.TempDir()
	realFile := filepath.Join(dir, "s.json")
	if err := os.WriteFile(realFile, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(realFile, link); err != nil {
		t.Fatal(err)
	}
	if err := finops.Run(st, finops.Options{Scenario: link, Months: 1}); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink rejection, got %v", err)
	}

	// Error cases.
	for _, bad := range []string{
		`[]`,
		`{"extra":1}`,
		`{"one_time_items":{}}`,
		`{"one_time_items":[1]}`,
		`{"one_time_items":[{"name":" ","amount":1}]}`,
		`{"one_time_items":[{"name":"x","amount":1,"bad":2}]}`,
		`{"cloud_items":[{"name":"db","unit_price":"1e30","units":1}]}`,
		`{"llm_workloads":[{"name":"x","base_input_tokens":1,"input_per_1m":1,"output_per_1m":1,"requests_per_month":1,"compaction_cap_tokens":0}]}`,
		`{"llm_workloads":[{"name":"x","base_input_tokens":1,"input_per_1m":1,"output_per_1m":1,"requests_per_month":1,"cache_hit_ratio":1.2}]}`,
		`{"llm_workloads":[{"name":"x","base_input_tokens":1,"input_per_1m":1,"output_per_1m":1,"requests_per_month":1,"turns":0}]}`,
		`{"p90_spike_mult":"0.9"}`,
	} {
		if _, err := finops.EvaluateScenario([]byte(bad), 12); err == nil {
			t.Fatalf("expected error for %s", bad)
		}
	}
}
