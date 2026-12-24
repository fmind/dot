package skills_test

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func runTCO(tb testing.TB, stdin string, args ...string) testkit.Result {
	tb.Helper()
	fullArgs := append([]string{"tool", "finops", "tco"}, args...)
	return testkit.Run(tb, testkit.RunOpts{
		Env:   testkit.BaseEnv(tb, tb.TempDir()),
		Stdin: stdin,
	}, testkit.DotBinary(tb), fullArgs...)
}

func TestEvaluatesCloudLLMCompactionAndCacheBreakeven(t *testing.T) {
	t.Parallel()
	scenario := map[string]any{
		"cloud_items": []any{map[string]any{"name": "cloud-run", "unit_price": "100.00", "units": 2, "monthly_growth": "0.00"}},
		"llm_workloads": []any{map[string]any{
			"name":                  "agent-loop",
			"turns":                 5,
			"base_input_tokens":     10000,
			"turn_growth_tokens":    5000,
			"output_tokens":         1000,
			"cache_hit_ratio":       "0.80",
			"cache_write_mult":      "1.25",
			"cache_read_mult":       "0.10",
			"input_per_1m":          "2.00",
			"output_per_1m":         "10.00",
			"requests_per_month":    10000,
			"compaction_cap_tokens": 15000,
		}},
	}
	res := runTCO(t, mustJSON(t, scenario), "-", "--months", "12", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("tco failed (%d): %s", res.ExitCode, res.Stderr)
	}
	var data struct {
		Totals struct {
			CloudMonthlyUSD string `json:"cloud_monthly_usd"`
			CloudHorizonUSD string `json:"cloud_horizon_usd"`
		} `json:"totals"`
		LLMWorkloads []struct {
			UncompactedInputTokens string `json:"uncompacted_input_tokens_per_session"`
			CompactedInputTokens   string `json:"compacted_input_tokens_per_session"`
			OutputTokens           string `json:"output_tokens_per_session"`
			CacheBreakeven         string `json:"cache_breakeven_hit_ratio"`
			CompactionSavings      string `json:"monthly_compaction_savings_usd"`
			CacheNetSavings        string `json:"monthly_cache_net_savings_usd"`
		} `json:"llm_workloads"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &data); err != nil {
		t.Fatal(err)
	}
	if data.Totals.CloudMonthlyUSD != "200.00" || data.Totals.CloudHorizonUSD != "2400.00" {
		t.Fatalf("totals = %+v", data.Totals)
	}
	llm := data.LLMWorkloads[0]
	if llm.UncompactedInputTokens != "100000" || llm.CompactedInputTokens != "70000" || llm.OutputTokens != "5000" || llm.CacheBreakeven != "0.2174" {
		t.Fatalf("llm = %+v", llm)
	}
	if mustFloat(t, llm.CompactionSavings) <= 0 || mustFloat(t, llm.CacheNetSavings) <= 0 {
		t.Fatalf("expected positive savings: %+v", llm)
	}
}

func TestNegativeCacheSavingsWhenHitRatioBelowBreakeven(t *testing.T) {
	t.Parallel()
	scenario := map[string]any{
		"llm_workloads": []any{map[string]any{
			"name":               "cold-prefix",
			"turns":              1,
			"base_input_tokens":  100000,
			"output_tokens":      0,
			"cache_hit_ratio":    "0.10",
			"cache_write_mult":   "1.25",
			"cache_read_mult":    "0.10",
			"input_per_1m":       "10.00",
			"output_per_1m":      "0",
			"requests_per_month": 1000,
		}},
	}
	p := writeFile(t, t.TempDir(), "cold.json", mustJSON(t, scenario))
	res := runTCO(t, "", p, "--months", "1", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("tco failed (%d): %s", res.ExitCode, res.Stderr)
	}
	var data struct {
		LLMWorkloads []struct {
			CacheNetSavings string `json:"monthly_cache_net_savings_usd"`
		} `json:"llm_workloads"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &data); err != nil {
		t.Fatal(err)
	}
	if mustFloat(t, data.LLMWorkloads[0].CacheNetSavings) >= 0 {
		t.Fatalf("expected negative cache net savings: %+v", data.LLMWorkloads[0])
	}
}

func TestTCOHelpAndInvalidInputsFailClosed(t *testing.T) {
	t.Parallel()
	if res := runTCO(t, "", "--help"); res.ExitCode != 0 {
		t.Fatalf("--help failed: %+v", res)
	}
	if res := runTCO(t, "{}", "-", "--months", "0"); res.ExitCode != 2 {
		t.Fatalf("--months 0 expected exit 2, got %+v", res)
	}
	if res := runTCO(t, `{"llm_workloads": [{"name": "x", "base_input_tokens": 1000, "input_per_1m": "1", "output_per_1m": "2", "requests_per_month": 10, "cache_hit_ratio": "1.5"}]}`, "-"); res.ExitCode != 1 || !strings.Contains(res.Stderr, "cache_hit_ratio") {
		t.Fatalf("bad cache_hit_ratio unexpected: %+v", res)
	}
	if res := runTCO(t, `{"llm_workloads": [{"name": "missing"}]}`, "-", "--json"); res.ExitCode != 1 || !strings.Contains(res.Stderr, "base_input_tokens") {
		t.Fatalf("missing req unexpected: %+v", res)
	}
	if res := runTCO(t, `{"llm_workloads": [{"name": "typo", "input_price_per_1m": "3.00", "requests": 100}]}`, "-", "--json"); res.ExitCode != 1 || !strings.Contains(res.Stderr, "unknown key(s)") {
		t.Fatalf("typo key unexpected: %+v", res)
	}
	if res := runTCO(t, `{"extra": 1}`, "-"); res.ExitCode != 1 || !strings.Contains(res.Stderr, "unknown key(s)") {
		t.Fatalf("bad root unexpected: %+v", res)
	}
	if res := runTCO(t, `{"cloud_items": [{"name": null, "unit_price": 1, "units": 1}]}`, "-"); res.ExitCode != 1 || !strings.Contains(res.Stderr, "non-empty string") {
		t.Fatalf("null name unexpected: %+v", res)
	}
	if res := runTCO(t, `{"cloud_items": [{"name": "overflow", "unit_price": "1e30", "units": 1}]}`, "-"); res.ExitCode != 1 || !strings.Contains(res.Stderr, "overflow") {
		t.Fatalf("overflow unexpected: %+v", res)
	}
}

func TestTCOOneTimeItemsP90SpikeZeroCacheHitAndLargeTurns(t *testing.T) {
	t.Parallel()
	scenario := map[string]any{
		"p90_spike_mult": "1.5",
		"one_time_items": []any{map[string]any{"name": "backfill", "amount": "500.00"}},
		"cloud_items":    []any{map[string]any{"name": "db", "unit_price": "100.00", "units": 1}},
		"llm_workloads": []any{map[string]any{
			"name":               "zero-hit-cache",
			"turns":              1,
			"base_input_tokens":  1000000,
			"output_tokens":      0,
			"cache_hit_ratio":    "0",
			"cache_write_mult":   "1.25",
			"cache_read_mult":    "0.10",
			"input_per_1m":       "10.00",
			"output_per_1m":      "0",
			"requests_per_month": 1,
		}},
	}
	res := runTCO(t, mustJSON(t, scenario), "-", "--months", "2", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("tco failed (%d): %s", res.ExitCode, res.Stderr)
	}
	var data struct {
		LLMWorkloads []struct {
			CacheEnabled    bool   `json:"cache_enabled"`
			EffectiveMult   string `json:"effective_input_multiplier"`
			CacheNetSavings string `json:"monthly_cache_net_savings_usd"`
		} `json:"llm_workloads"`
		Totals struct {
			OneTimeTotal      string `json:"one_time_total_usd"`
			MonthlyTotal      string `json:"monthly_total_usd"`
			HorizonRunRate    string `json:"horizon_run_rate_usd"`
			HorizonTotal      string `json:"horizon_total_usd"`
			P90MonthlyTotal   string `json:"p90_monthly_total_usd"`
			P90HorizonRunRate string `json:"p90_horizon_run_rate_usd"`
			P90HorizonTotal   string `json:"p90_horizon_total_usd"`
		} `json:"totals"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &data); err != nil {
		t.Fatal(err)
	}
	llm := data.LLMWorkloads[0]
	if !llm.CacheEnabled || llm.EffectiveMult != "1.2500" || llm.CacheNetSavings != "-2.50" {
		t.Fatalf("llm = %+v", llm)
	}
	tot := data.Totals
	if tot.OneTimeTotal != "500.00" || tot.MonthlyTotal != "112.50" || tot.HorizonRunRate != "225.00" ||
		tot.HorizonTotal != "725.00" || tot.P90MonthlyTotal != "168.75" || tot.P90HorizonRunRate != "337.50" ||
		tot.P90HorizonTotal != "837.50" {
		t.Fatalf("totals = %+v", tot)
	}

	// Large-turn closed-form compaction via CLI.
	big := map[string]any{
		"llm_workloads": []any{map[string]any{
			"name":                  "big-loop",
			"turns":                 500000,
			"base_input_tokens":     100,
			"turn_growth_tokens":    10,
			"compaction_cap_tokens": 1000,
			"input_per_1m":          "1.00",
			"output_per_1m":         "0",
			"requests_per_month":    1,
			"monthly_growth":        "0",
		}},
	}
	bigRes := runTCO(t, mustJSON(t, big), "-", "--months", "120", "--json")
	if bigRes.ExitCode != 0 || !strings.Contains(bigRes.Stdout, `"499959050"`) {
		t.Fatalf("big loop failed: %+v", bigRes)
	}
	if r := runTCO(t, "{}", "-", "--months", "5000"); r.ExitCode == 0 || !strings.Contains(r.Stderr, "months") {
		t.Fatalf("months limit failed: %+v", r)
	}
	if r := runTCO(t, `{"llm_workloads": [{"name": "huge", "turns": 2000000, "base_input_tokens": 1, "input_per_1m": "1", "output_per_1m": "0", "requests_per_month": 1}]}`, "-"); r.ExitCode == 0 || !strings.Contains(r.Stderr, "turns") {
		t.Fatalf("turns limit failed: %+v", r)
	}
	if r := runTCO(t, `{"cloud_items": [{"name": "db", "unit_price": "NaN", "units": 1}]}`, "-"); r.ExitCode == 0 || !strings.Contains(r.Stderr, "finite") {
		t.Fatalf("NaN failed: %+v", r)
	}
	if r := runTCO(t, `{"cloud_items": [{"name": "db", "unit_price": 1, "units": 1, "monthly_growth": "-2"}]}`, "-"); r.ExitCode == 0 || !strings.Contains(r.Stderr, "db.monthly_growth") {
		t.Fatalf("growth error failed: %+v", r)
	}
}
