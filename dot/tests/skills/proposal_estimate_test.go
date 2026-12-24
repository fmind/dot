package skills_test

import (
	"encoding/json/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func validEstimateSpec() map[string]any {
	return map[string]any{
		"tasks": []any{
			map[string]any{"id": "T1", "phase": "Discovery", "p10": 2, "p50": 4, "p90": 8, "category": "delivery"},
			map[string]any{"id": "T2", "phase": "Build", "p10": 5, "p50": 8, "p90": 14, "category": "delivery"},
			map[string]any{"id": "T3", "phase": "Governance", "p10": 2, "p50": 4, "p90": 7, "category": "overhead"},
		},
		"pricing": map[string]any{
			"rate":                  "1200",
			"currency":              "EUR",
			"tax_rate":              "0.20",
			"discount_pct":          "5",
			"contingency_pct":       "10",
			"utilization":           "0.80",
			"working_days_per_year": 220,
		},
	}
}

func runEstimate(tb testing.TB, stdin string, args ...string) testkit.Result {
	tb.Helper()
	fullArgs := append([]string{"tool", "proposal", "check-estimate"}, args...)
	return testkit.Run(tb, testkit.RunOpts{
		Env:   testkit.BaseEnv(tb, tb.TempDir()),
		Stdin: stdin,
	}, testkit.DotBinary(tb), fullArgs...)
}

func mustFloat(tb testing.TB, s string) float64 {
	tb.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		tb.Fatalf("parse float %q: %v", s, err)
	}
	return v
}

func TestValidWBSFromStdinComputesExactDecimalTotals(t *testing.T) {
	t.Parallel()
	payload, err := json.Marshal(validEstimateSpec())
	if err != nil {
		t.Fatal(err)
	}
	res := runEstimate(t, string(payload), "-", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("expected exit 0, got %d: %s", res.ExitCode, res.Stderr)
	}
	var data struct {
		OK         bool     `json:"ok"`
		Violations []string `json:"violations"`
		EffortDays struct {
			Linear struct {
				P10 string `json:"p10"`
				P50 string `json:"p50"`
				P90 string `json:"p90"`
			} `json:"linear"`
			OverheadSharePct string `json:"overhead_share_pct"`
			EffectiveDaysP50 string `json:"effective_days_p50"`
			RSSCombined      struct {
				P90 string `json:"p90"`
			} `json:"rss_combined"`
		} `json:"effort_days"`
		Pricing struct {
			SubtotalExclTax  string `json:"subtotal_excl_tax"`
			Discount         string `json:"discount"`
			Contingency      string `json:"contingency"`
			TotalExclTax     string `json:"total_excl_tax"`
			Tax              string `json:"tax"`
			TotalInclTax     string `json:"total_incl_tax"`
			LinearP90ExclTax string `json:"linear_p90_excl_tax"`
			RSSP10ExclTax    string `json:"rss_p10_excl_tax"`
			RSSP90ExclTax    string `json:"rss_p90_excl_tax"`
		} `json:"pricing"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &data); err != nil {
		t.Fatal(err)
	}
	if !data.OK || len(data.Violations) != 0 {
		t.Fatalf("unexpected ok/violations: %+v", data)
	}
	if data.EffortDays.Linear.P10 != "9.00" || data.EffortDays.Linear.P50 != "16.00" || data.EffortDays.Linear.P90 != "29.00" {
		t.Fatalf("linear = %+v", data.EffortDays.Linear)
	}
	if data.EffortDays.OverheadSharePct != "25.00" || data.EffortDays.EffectiveDaysP50 != "20.00" {
		t.Fatalf("overhead/effective = %+v", data.EffortDays)
	}
	if data.Pricing.SubtotalExclTax != "19200.00" || data.Pricing.Discount != "960.00" || data.Pricing.Contingency != "1824.00" ||
		data.Pricing.TotalExclTax != "20064.00" || data.Pricing.Tax != "4012.80" || data.Pricing.TotalInclTax != "24076.80" ||
		data.Pricing.LinearP90ExclTax != "36366.00" {
		t.Fatalf("pricing = %+v", data.Pricing)
	}
	if mustFloat(t, data.Pricing.RSSP10ExclTax) >= mustFloat(t, data.Pricing.TotalExclTax) ||
		mustFloat(t, data.Pricing.TotalExclTax) >= mustFloat(t, data.Pricing.RSSP90ExclTax) {
		t.Fatalf("expected rss_p10 < total < rss_p90: %+v", data.Pricing)
	}
	if mustFloat(t, data.EffortDays.RSSCombined.P90) >= mustFloat(t, data.EffortDays.Linear.P90) {
		t.Fatalf("expected rss_combined.p90 < linear.p90: %+v", data.EffortDays)
	}
}

func mustJSON(tb testing.TB, v any) string {
	tb.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		tb.Fatal(err)
	}
	return string(b)
}

func TestFlagsAllCommercialRuleViolations(t *testing.T) {
	t.Parallel()
	bad := validEstimateSpec()
	pricing, ok := bad["pricing"].(map[string]any)
	if !ok {
		t.Fatal("pricing fixture is not a map")
	}
	pricing["utilization"] = "0.90"
	bad["tasks"] = []any{
		map[string]any{"id": "T1", "phase": "Build", "p10": 5, "p50": 12, "p90": 15, "category": "delivery"},
		map[string]any{"id": "T1", "phase": "Ops", "p10": 1, "p50": 2, "p90": 4, "category": "overhead"},
	}
	specFile := writeFile(t, t.TempDir(), "bad.json", mustJSON(t, bad))
	res := runEstimate(t, "", specFile, "--json")
	if res.ExitCode != 1 {
		t.Fatalf("expected exit 1, got %d", res.ExitCode)
	}
	var data struct {
		OK         bool     `json:"ok"`
		Violations []string `json:"violations"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &data); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(data.Violations, "\n")
	for _, want := range []string{
		"exceeds maximum allowed 0.80",
		"not right-skewed",
		"exceeds the 10-day cap",
		"Duplicate task id 'T1'",
		"must be >= 20.00%",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("violations missing %q:\n%s", want, joined)
		}
	}
}

func TestEstimateHelpAndMalformedJSONFailCleanly(t *testing.T) {
	t.Parallel()
	help := runEstimate(t, "", "--help")
	if help.ExitCode != 0 || !strings.Contains(help.Stdout, "discount_pct") || !strings.Contains(help.Stdout, "0..100") {
		t.Fatalf("unexpected help: %+v", help)
	}
	if bad := runEstimate(t, "{not-json", "-", "--json"); bad.ExitCode != 1 || !strings.Contains(bad.Stderr, `"error_code"`) {
		t.Fatalf("unexpected bad JSON result: %+v", bad)
	}
	typo := validEstimateSpec()
	typoPricing, ok := typo["pricing"].(map[string]any)
	if !ok {
		t.Fatal("pricing fixture is not a map")
	}
	typoPricing["vat_rate"] = "0.20"
	if res := runEstimate(t, mustJSON(t, typo), "-", "--json"); res.ExitCode != 1 || !strings.Contains(res.Stderr, "unknown key(s): vat_rate") {
		t.Fatalf("unexpected typo result: %+v", res)
	}
	badStr := validEstimateSpec()
	badStrPricing, ok := badStr["pricing"].(map[string]any)
	if !ok {
		t.Fatal("pricing fixture is not a map")
	}
	badStrPricing["currency"] = nil
	if res := runEstimate(t, mustJSON(t, badStr), "-", "--json"); res.ExitCode != 1 || !strings.Contains(res.Stderr, "non-empty string") {
		t.Fatalf("unexpected null currency result: %+v", res)
	}
	badHuge := validEstimateSpec()
	badHugePricing, ok := badHuge["pricing"].(map[string]any)
	if !ok {
		t.Fatal("pricing fixture is not a map")
	}
	badHugePricing["rate"] = "1e30"
	if res := runEstimate(t, mustJSON(t, badHuge), "-", "--json"); res.ExitCode != 1 || !strings.Contains(res.Stderr, `"error_code"`) {
		t.Fatalf("unexpected huge rate result: %+v", res)
	}
}

func TestTaxRateAndUtilizationPreserveInputPrecision(t *testing.T) {
	t.Parallel()
	spec := validEstimateSpec()
	pricing, ok := spec["pricing"].(map[string]any)
	if !ok {
		t.Fatal("pricing fixture is not a map")
	}
	pricing["tax_rate"] = "0.08875"
	pricing["utilization"] = "0.755"
	res := runEstimate(t, mustJSON(t, spec), "-", "--json")
	if res.ExitCode != 0 {
		t.Fatalf("expected exit 0, got %d: %s", res.ExitCode, res.Stderr)
	}
	var data struct {
		Pricing struct {
			TaxRate string `json:"tax_rate"`
		} `json:"pricing"`
		EffortDays struct {
			Utilization string `json:"utilization"`
		} `json:"effort_days"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &data); err != nil {
		t.Fatal(err)
	}
	if data.Pricing.TaxRate != "0.08875" || data.EffortDays.Utilization != "0.755" {
		t.Fatalf("precision lost: %+v", data)
	}
}
