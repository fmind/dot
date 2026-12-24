// Package finops computes deterministic decimal cloud and LLM TCO models.
package finops

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"slices"
	"strings"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/decimal"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	maxMonths     = 1200
	maxTurns      = 1_000_000
	maxInputBytes = 2 * 1024 * 1024
)

var (
	oneMillion  = decimal.FromInt(1_000_000)
	oneThousand = decimal.FromInt(1_000)
	decZero     = decimal.Zero()
	decOne      = decimal.One()
	decTwo      = decimal.FromInt(2)
	defWrite    = decimal.MustParse("1.25")
	defRead     = decimal.MustParse("0.10")

	rootKeys    = map[string]struct{}{"p90_spike_mult": {}, "one_time_items": {}, "cloud_items": {}, "llm_workloads": {}}
	oneTimeKeys = map[string]struct{}{"name": {}, "amount": {}}
	cloudKeys   = map[string]struct{}{"name": {}, "unit_price": {}, "units": {}, "monthly_growth": {}}
	llmKeys     = map[string]struct{}{
		"name": {}, "turns": {}, "base_input_tokens": {}, "turn_growth_tokens": {}, "output_tokens": {},
		"compaction_cap_tokens": {}, "cache_hit_ratio": {}, "cache_write_mult": {}, "cache_read_mult": {},
		"input_per_1m": {}, "output_per_1m": {}, "requests_per_month": {}, "monthly_growth": {},
	}
)

// Options configures `dot tool finops tco`.
type Options struct {
	Scenario string
	Months   int
	AsJSON   bool
}

// OneTimeSummary represents a single one-time cost line in the TCO report.
type OneTimeSummary struct {
	Name      string `json:"name"`
	AmountUSD string `json:"amount_usd"`
}

// CloudSummary represents a single recurring cloud cost line in the TCO report.
type CloudSummary struct {
	Name          string `json:"name"`
	MonthlyUSD    string `json:"monthly_usd"`
	HorizonUSD    string `json:"horizon_usd"`
	MonthlyGrowth string `json:"monthly_growth"`
}

// LLMSummary represents evaluated compaction, cache, and horizon cost metrics for one LLM workload.
type LLMSummary struct {
	Name                           string  `json:"name"`
	Turns                          int64   `json:"turns"`
	CacheEnabled                   bool    `json:"cache_enabled"`
	UncompactedInputTokensPerSess  string  `json:"uncompacted_input_tokens_per_session"`
	CompactedInputTokensPerSession string  `json:"compacted_input_tokens_per_session"`
	OutputTokensPerSession         string  `json:"output_tokens_per_session"`
	EffectiveInputMultiplier       string  `json:"effective_input_multiplier"`
	CacheBreakevenReadsPerWrite    *string `json:"cache_breakeven_reads_per_write"`
	CacheBreakevenHitRatio         *string `json:"cache_breakeven_hit_ratio"`
	CostPer1KRequestsUSD           string  `json:"cost_per_1k_requests_usd"`
	MonthlyUncompactedUSD          string  `json:"monthly_uncompacted_usd"`
	MonthlyCompactedUSD            string  `json:"monthly_compacted_usd"`
	MonthlyCompactionSavingsUSD    string  `json:"monthly_compaction_savings_usd"`
	MonthlyUncachedUSD             string  `json:"monthly_uncached_usd"`
	MonthlyCacheNetSavingsUSD      string  `json:"monthly_cache_net_savings_usd"`
	HorizonUSD                     string  `json:"horizon_usd"`
}

// Totals summarizes aggregate cloud, LLM, one-time, and optional P90 costs.
type Totals struct {
	OneTimeTotalUSD             string `json:"one_time_total_usd"`
	CloudMonthlyUSD             string `json:"cloud_monthly_usd"`
	CloudHorizonUSD             string `json:"cloud_horizon_usd"`
	LLMMonthlyUSD               string `json:"llm_monthly_usd"`
	LLMHorizonUSD               string `json:"llm_horizon_usd"`
	MonthlyTotalUSD             string `json:"monthly_total_usd"`
	HorizonRunRateUSD           string `json:"horizon_run_rate_usd"`
	HorizonTotalUSD             string `json:"horizon_total_usd"`
	CompactionHorizonSavingsUSD string `json:"compaction_horizon_savings_usd"`
	CacheHorizonNetSavingsUSD   string `json:"cache_horizon_net_savings_usd"`
	P90SpikeMult                string `json:"p90_spike_mult,omitempty"`
	P90MonthlyTotalUSD          string `json:"p90_monthly_total_usd,omitempty"`
	P90HorizonRunRateUSD        string `json:"p90_horizon_run_rate_usd,omitempty"`
	P90HorizonTotalUSD          string `json:"p90_horizon_total_usd,omitempty"`
}

// Report is the structured JSON payload emitted by `dot tool finops tco`.
type Report struct {
	Months       int              `json:"months"`
	OneTimeItems []OneTimeSummary `json:"one_time_items"`
	CloudItems   []CloudSummary   `json:"cloud_items"`
	LLMWorkloads []LLMSummary     `json:"llm_workloads"`
	Totals       Totals           `json:"totals"`
}

type llmContrib struct {
	monthly   decimal.Decimal
	horizon   decimal.Decimal
	compSave  decimal.Decimal
	cacheSave decimal.Decimal
}

func checkKeys(obj map[string]jsontext.Value, allowed map[string]struct{}, field string) error {
	var unknown []string
	for k := range obj {
		if _, ok := allowed[k]; !ok {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return fmt.Errorf("%s has unknown key(s): %s", field, strings.Join(unknown, ", "))
	}
	return nil
}

func isNullJSON(raw jsontext.Value) bool {
	return len(raw) == 0 || strings.TrimSpace(string(raw)) == "null"
}

func decodeObject(raw jsontext.Value, field string) (map[string]jsontext.Value, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed[0] != '{' {
		return nil, errors.New(field + " must be a JSON object")
	}
	var obj map[string]jsontext.Value
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("%s must be a valid JSON object: %w", field, err)
	}
	return obj, nil
}

func decodeArray(raw jsontext.Value, field string) ([]jsontext.Value, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed[0] != '[' {
		return nil, errors.New(field + " must be a JSON array")
	}
	var items []jsontext.Value
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("%s must be a valid JSON array: %w", field, err)
	}
	return items, nil
}

func decodeName(obj map[string]jsontext.Value, field string) (string, error) {
	raw, ok := obj["name"]
	if !ok || isNullJSON(raw) {
		return "", errors.New(field + " must be a JSON object with non-empty string 'name'")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", errors.New(field + " must be a JSON object with non-empty string 'name'")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New(field + " must be a JSON object with non-empty string 'name'")
	}
	return s, nil
}

func decodeStrictInt(raw jsontext.Value, field string, minVal, maxVal int64) (int64, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "true" || trimmed == "false" || trimmed == "null" || strings.ContainsAny(trimmed, ".eE\"'") {
		return 0, fmt.Errorf("%s must be an integer >= %d", field, minVal)
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err != nil || n < minVal {
		return 0, fmt.Errorf("%s must be an integer >= %d", field, minVal)
	}
	if maxVal > 0 && n > maxVal {
		return 0, fmt.Errorf("%s must be an integer <= %d", field, maxVal)
	}
	return n, nil
}

func optionalDec(obj map[string]jsontext.Value, key string, def decimal.Decimal, field string, allowNeg bool) (decimal.Decimal, error) {
	raw, ok := obj[key]
	if !ok {
		return def, nil
	}
	return decimal.ParseJSON(raw, field, allowNeg)
}

func sessionInputTokens(turns int64, baseIn, turnGrowth decimal.Decimal, capPtr *decimal.Decimal) (uncomp, comp decimal.Decimal, err error) {
	tc := decimal.FromInt(turns)
	tri, err := turnGrowth.Mul(tc).Mul(tc.Sub(decOne)).Div(decTwo)
	if err != nil {
		return decimal.Zero(), decimal.Zero(), err
	}
	uncompIn := tc.Mul(baseIn).Add(tri)
	if capPtr == nil {
		return uncompIn, uncompIn, nil
	}
	capVal := *capPtr
	if baseIn.Cmp(capVal) >= 0 {
		return uncompIn, tc.Mul(capVal), nil
	}
	if turnGrowth.IsZero() {
		return uncompIn, tc.Mul(baseIn), nil
	}
	ratio, err := capVal.Sub(baseIn).Div(turnGrowth)
	if err != nil {
		return decimal.Zero(), decimal.Zero(), err
	}
	cross := ratio.FloorInt()
	cross.Add(cross, big.NewInt(1))
	rampTurns := int64(0)
	if cross.Sign() > 0 {
		if cross.IsInt64() {
			rampTurns = min(turns, cross.Int64())
		} else {
			rampTurns = turns
		}
	}
	rc := decimal.FromInt(rampTurns)
	rampTri, err := turnGrowth.Mul(rc).Mul(rc.Sub(decOne)).Div(decTwo)
	if err != nil {
		return decimal.Zero(), decimal.Zero(), err
	}
	rampSum := rc.Mul(baseIn).Add(rampTri)
	cappedSum := decimal.FromInt(turns - rampTurns).Mul(capVal)
	return uncompIn, rampSum.Add(cappedSum), nil
}

func evalLLMInputs(obj map[string]jsontext.Value, name string) (turns int64, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth decimal.Decimal, hitPtr, capPtr *decimal.Decimal, err error) {
	turns = 1
	if raw, ok := obj["turns"]; ok {
		turns, err = decodeStrictInt(raw, name+".turns", 1, maxTurns)
		if err != nil {
			return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
		}
	}
	baseIn, err = decimal.ParseJSON(obj["base_input_tokens"], name+".base_input_tokens", false)
	if err != nil {
		return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
	}
	turnGrowth, err = optionalDec(obj, "turn_growth_tokens", decZero, name+".turn_growth_tokens", false)
	if err != nil {
		return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
	}
	outPerTurn, err = optionalDec(obj, "output_tokens", decZero, name+".output_tokens", false)
	if err != nil {
		return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
	}
	if raw, ok := obj["cache_hit_ratio"]; ok && !isNullJSON(raw) {
		h, herr := decimal.ParseJSON(raw, name+".cache_hit_ratio", false)
		if herr != nil {
			err = herr
			return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
		}
		if h.Cmp(decOne) > 0 {
			err = fmt.Errorf("%s.cache_hit_ratio must be <= 1", name)
			return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
		}
		hitPtr = &h
	}
	writeMult, err = optionalDec(obj, "cache_write_mult", defWrite, name+".cache_write_mult", false)
	if err != nil {
		return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
	}
	readMult, err = optionalDec(obj, "cache_read_mult", defRead, name+".cache_read_mult", false)
	if err != nil {
		return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
	}
	inPrice, err = decimal.ParseJSON(obj["input_per_1m"], name+".input_per_1m", false)
	if err != nil {
		return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
	}
	outPrice, err = decimal.ParseJSON(obj["output_per_1m"], name+".output_per_1m", false)
	if err != nil {
		return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
	}
	requests, err = decimal.ParseJSON(obj["requests_per_month"], name+".requests_per_month", false)
	if err != nil {
		return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
	}
	if raw, ok := obj["compaction_cap_tokens"]; ok && !isNullJSON(raw) {
		cv, cerr := decimal.ParseJSON(raw, name+".compaction_cap_tokens", false)
		if cerr != nil {
			err = cerr
			return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
		}
		if cv.Sign() <= 0 {
			err = fmt.Errorf("%s.compaction_cap_tokens must be > 0", name)
			return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
		}
		capPtr = &cv
	}
	growth, err = optionalDec(obj, "monthly_growth", decZero, name+".monthly_growth", true)
	return turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err
}

func cacheBreakeven(writeMult, readMult decimal.Decimal) (reads, ratio *decimal.Decimal, err error) {
	if readMult.Cmp(decOne) >= 0 {
		return nil, nil, nil
	}
	if writeMult.Cmp(decOne) <= 0 {
		z1, z2 := decZero, decZero
		return &z1, &z2, nil
	}
	num := writeMult.Sub(decOne)
	br, err := num.Div(decOne.Sub(readMult))
	if err != nil {
		return nil, nil, err
	}
	bh, err := num.Div(writeMult.Sub(readMult))
	if err != nil {
		return nil, nil, err
	}
	return &br, &bh, nil
}

func formatOptRatio(val *decimal.Decimal) (*string, error) {
	s, err := val.FormatFixed(4)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func buildLLMSummary(name string, turns int64, hitEnabled bool, uncompIn, compIn, sessionOut, effMult decimal.Decimal, beReads, beRatio *decimal.Decimal, unitComp, monthlyUncomp, monthlyComp, monthlyCompSave, monthlyUncached, monthlyCacheSave, horizon decimal.Decimal) (LLMSummary, error) {
	var err error
	fmtN := func(d decimal.Decimal, scale int) string {
		if err != nil {
			return ""
		}
		s, ferr := d.FormatFixed(scale)
		if ferr != nil {
			err = ferr
		}
		return s
	}
	var beReadsS, beRatioS *string
	if beReads != nil {
		if beReadsS, err = formatOptRatio(beReads); err != nil {
			return LLMSummary{}, err
		}
	}
	if beRatio != nil {
		if beRatioS, err = formatOptRatio(beRatio); err != nil {
			return LLMSummary{}, err
		}
	}
	out := LLMSummary{
		Name:                           name,
		Turns:                          turns,
		CacheEnabled:                   hitEnabled,
		UncompactedInputTokensPerSess:  fmtN(uncompIn, 0),
		CompactedInputTokensPerSession: fmtN(compIn, 0),
		OutputTokensPerSession:         fmtN(sessionOut, 0),
		EffectiveInputMultiplier:       fmtN(effMult, 4),
		CacheBreakevenReadsPerWrite:    beReadsS,
		CacheBreakevenHitRatio:         beRatioS,
		CostPer1KRequestsUSD:           fmtN(unitComp.Mul(oneThousand), 2),
		MonthlyUncompactedUSD:          fmtN(monthlyUncomp, 2),
		MonthlyCompactedUSD:            fmtN(monthlyComp, 2),
		MonthlyCompactionSavingsUSD:    fmtN(monthlyCompSave, 2),
		MonthlyUncachedUSD:             fmtN(monthlyUncached, 2),
		MonthlyCacheNetSavingsUSD:      fmtN(monthlyCacheSave, 2),
		HorizonUSD:                     fmtN(horizon, 2),
	}
	return out, err
}

func evaluateLLMWorkload(raw jsontext.Value, months int) (LLMSummary, llmContrib, error) {
	obj, err := decodeObject(raw, "llm_workloads[]")
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	name, err := decodeName(obj, "llm_workloads[]")
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	if err := checkKeys(obj, llmKeys, "llm_workloads["+name+"]"); err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	turns, baseIn, turnGrowth, outPerTurn, inPrice, outPrice, requests, writeMult, readMult, growth, hitPtr, capPtr, err := evalLLMInputs(obj, name)
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	uncompIn, compIn, err := sessionInputTokens(turns, baseIn, turnGrowth, capPtr)
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	sessionOut := decimal.FromInt(turns).Mul(outPerTurn)
	effMult := decOne
	if hitPtr != nil {
		effMult = decOne.Sub(*hitPtr).Mul(writeMult).Add(hitPtr.Mul(readMult))
	}
	cost := func(inToks, mult decimal.Decimal) (decimal.Decimal, error) {
		return inToks.Mul(mult).Mul(inPrice).Add(sessionOut.Mul(outPrice)).Div(oneMillion)
	}
	unitUncomp, err := cost(uncompIn, effMult)
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	unitComp, err := cost(compIn, effMult)
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	unitUncached, err := cost(compIn, decOne)
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	monthlyUncomp := unitUncomp.Mul(requests)
	monthlyComp := unitComp.Mul(requests)
	monthlyUncached := unitUncached.Mul(requests)
	monthlyCompSave := monthlyUncomp.Sub(monthlyComp)
	monthlyCacheSave := monthlyUncached.Sub(monthlyComp)
	scale, err := decimal.GrowthSum(growth, months, name+".monthly_growth")
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	beReads, beRatio, err := cacheBreakeven(writeMult, readMult)
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	horizon := monthlyComp.Mul(scale)
	summary, err := buildLLMSummary(name, turns, hitPtr != nil, uncompIn, compIn, sessionOut, effMult, beReads, beRatio, unitComp, monthlyUncomp, monthlyComp, monthlyCompSave, monthlyUncached, monthlyCacheSave, horizon)
	if err != nil {
		return LLMSummary{}, llmContrib{}, err
	}
	return summary, llmContrib{
		monthly:   monthlyComp,
		horizon:   horizon,
		compSave:  monthlyCompSave.Mul(scale),
		cacheSave: monthlyCacheSave.Mul(scale),
	}, nil
}

func evaluateCloudItem(raw jsontext.Value, months int) (summary CloudSummary, monthly, horizon decimal.Decimal, err error) {
	obj, err := decodeObject(raw, "cloud_items[]")
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	name, err := decodeName(obj, "cloud_items[]")
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	if err := checkKeys(obj, cloudKeys, "cloud_items["+name+"]"); err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	unitPrice, err := decimal.ParseJSON(obj["unit_price"], name+".unit_price", false)
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	units, err := decimal.ParseJSON(obj["units"], name+".units", false)
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	growth, err := optionalDec(obj, "monthly_growth", decZero, name+".monthly_growth", true)
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	scale, err := decimal.GrowthSum(growth, months, name+".monthly_growth")
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	monthly = unitPrice.Mul(units)
	horizon = monthly.Mul(scale)
	mS, err := monthly.FormatFixed(2)
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	hS, err := horizon.FormatFixed(2)
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	gS, err := growth.FormatFixed(4)
	if err != nil {
		return CloudSummary{}, decZero, decZero, err
	}
	return CloudSummary{Name: name, MonthlyUSD: mS, HorizonUSD: hS, MonthlyGrowth: gS}, monthly, horizon, nil
}

func evalOneTimeItems(entries []jsontext.Value) ([]OneTimeSummary, decimal.Decimal, error) {
	items := make([]OneTimeSummary, 0, len(entries))
	total := decZero
	for _, entry := range entries {
		obj, oerr := decodeObject(entry, "one_time_items[]")
		if oerr != nil {
			return nil, decZero, errors.New("one_time_items[] must be a JSON object with non-empty string 'name'")
		}
		name, nerr := decodeName(obj, "one_time_items[]")
		if nerr != nil {
			return nil, decZero, nerr
		}
		if kerr := checkKeys(obj, oneTimeKeys, "one_time_items["+name+"]"); kerr != nil {
			return nil, decZero, kerr
		}
		amt, aerr := decimal.ParseJSON(obj["amount"], name+".amount", false)
		if aerr != nil {
			return nil, decZero, aerr
		}
		amtS, ferr := amt.FormatFixed(2)
		if ferr != nil {
			return nil, decZero, ferr
		}
		items = append(items, OneTimeSummary{Name: name, AmountUSD: amtS})
		total = total.Add(amt)
	}
	return items, total, nil
}

// EvaluateScenario parses and evaluates a complete cloud + LLM TCO scenario JSON payload.
func EvaluateScenario(raw []byte, months int) (Report, error) {
	if months < 1 || months > maxMonths {
		return Report{}, fmt.Errorf("months must be between 1 and %d", maxMonths)
	}
	root, err := decodeObject(raw, "scenario root")
	if err != nil {
		return Report{}, errors.New("scenario root must be a JSON object")
	}
	if err := checkKeys(root, rootKeys, "scenario"); err != nil {
		return Report{}, err
	}
	oneTimeRaw, err := decodeArray(root["one_time_items"], "one_time_items, cloud_items, and llm_workloads")
	if err != nil {
		return Report{}, err
	}
	cloudRaw, err := decodeArray(root["cloud_items"], "one_time_items, cloud_items, and llm_workloads")
	if err != nil {
		return Report{}, err
	}
	llmRaw, err := decodeArray(root["llm_workloads"], "one_time_items, cloud_items, and llm_workloads")
	if err != nil {
		return Report{}, err
	}
	var p90Ptr *decimal.Decimal
	if rawSpike, ok := root["p90_spike_mult"]; ok && !isNullJSON(rawSpike) {
		p90, perr := decimal.ParseJSON(rawSpike, "p90_spike_mult", false)
		if perr != nil {
			return Report{}, perr
		}
		if p90.Cmp(decOne) < 0 {
			return Report{}, errors.New("p90_spike_mult must be >= 1")
		}
		p90Ptr = &p90
	}

	oneTimeItems, oneTimeTotal, err := evalOneTimeItems(oneTimeRaw)
	if err != nil {
		return Report{}, err
	}

	cloudItems := make([]CloudSummary, 0, len(cloudRaw))
	cloudMonthly, cloudHorizon := decZero, decZero
	for _, entry := range cloudRaw {
		sum, m, h, cerr := evaluateCloudItem(entry, months)
		if cerr != nil {
			return Report{}, cerr
		}
		cloudItems = append(cloudItems, sum)
		cloudMonthly = cloudMonthly.Add(m)
		cloudHorizon = cloudHorizon.Add(h)
	}

	llmItems := make([]LLMSummary, 0, len(llmRaw))
	llmMonthly, llmHorizon, compSave, cacheSave := decZero, decZero, decZero, decZero
	for _, entry := range llmRaw {
		sum, c, lerr := evaluateLLMWorkload(entry, months)
		if lerr != nil {
			return Report{}, lerr
		}
		llmItems = append(llmItems, sum)
		llmMonthly = llmMonthly.Add(c.monthly)
		llmHorizon = llmHorizon.Add(c.horizon)
		compSave = compSave.Add(c.compSave)
		cacheSave = cacheSave.Add(c.cacheSave)
	}

	totals, err := buildTotals(oneTimeTotal, cloudMonthly, cloudHorizon, llmMonthly, llmHorizon, compSave, cacheSave, p90Ptr)
	if err != nil {
		return Report{}, err
	}
	return Report{
		Months:       months,
		OneTimeItems: oneTimeItems,
		CloudItems:   cloudItems,
		LLMWorkloads: llmItems,
		Totals:       totals,
	}, nil
}

func buildTotals(oneTime, cloudM, cloudH, llmM, llmH, compSave, cacheSave decimal.Decimal, p90Ptr *decimal.Decimal) (Totals, error) {
	monthlyRun := cloudM.Add(llmM)
	horizonRun := cloudH.Add(llmH)
	var err error
	fmt2 := func(d decimal.Decimal) string {
		if err != nil {
			return ""
		}
		s, ferr := d.FormatFixed(2)
		if ferr != nil {
			err = ferr
		}
		return s
	}
	t := Totals{
		OneTimeTotalUSD:             fmt2(oneTime),
		CloudMonthlyUSD:             fmt2(cloudM),
		CloudHorizonUSD:             fmt2(cloudH),
		LLMMonthlyUSD:               fmt2(llmM),
		LLMHorizonUSD:               fmt2(llmH),
		MonthlyTotalUSD:             fmt2(monthlyRun),
		HorizonRunRateUSD:           fmt2(horizonRun),
		HorizonTotalUSD:             fmt2(horizonRun.Add(oneTime)),
		CompactionHorizonSavingsUSD: fmt2(compSave),
		CacheHorizonNetSavingsUSD:   fmt2(cacheSave),
	}
	if p90Ptr != nil && err == nil {
		p90 := *p90Ptr
		multS, merr := p90.FormatFixed(4)
		if merr != nil {
			return Totals{}, merr
		}
		t.P90SpikeMult = multS
		t.P90MonthlyTotalUSD = fmt2(monthlyRun.Mul(p90))
		t.P90HorizonRunRateUSD = fmt2(horizonRun.Mul(p90))
		t.P90HorizonTotalUSD = fmt2(horizonRun.Mul(p90).Add(oneTime))
	}
	return t, err
}

func readBounded(stdin io.Reader, source string) ([]byte, error) {
	limit := int64(maxInputBytes + 1)
	var data []byte
	var err error
	if source == "-" {
		data, err = io.ReadAll(io.LimitReader(stdin, limit))
	} else {
		info, lerr := os.Lstat(source)
		if lerr != nil {
			return nil, lerr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("refusing symlinked scenario file: " + source)
		}
		//nolint:gosec // G304: source is a user-supplied scenario file checked against symlinks.
		f, oerr := os.Open(source)
		if oerr != nil {
			return nil, oerr
		}
		defer func() { _ = f.Close() }()
		data, err = io.ReadAll(io.LimitReader(f, limit))
	}
	if err != nil {
		return nil, err
	}
	if len(data) > maxInputBytes {
		return nil, fmt.Errorf("scenario input exceeds %d bytes limit", maxInputBytes)
	}
	return data, nil
}

// Run executes `dot tool finops tco`.
func Run(state *dotcli.State, opts Options) error {
	if opts.Months < 1 || opts.Months > maxMonths {
		return errs.NewUsage(fmt.Sprintf("--months must be between 1 and %d", maxMonths))
	}
	raw, err := readBounded(state.Stdin, opts.Scenario)
	if err != nil {
		return err
	}
	rep, err := EvaluateScenario(raw, opts.Months)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		return report.WriteJSON(state.Stdout, rep)
	}
	t := rep.Totals
	p90Note := ""
	if t.P90HorizonTotalUSD != "" {
		p90Note = " | P90 total $" + t.P90HorizonTotalUSD
	}
	_, err = fmt.Fprintf(state.Stdout,
		"FinOps TCO (%dmo): $%s/mo | run-rate $%s | one-time $%s | total $%s%s\n",
		rep.Months, t.MonthlyTotalUSD, t.HorizonRunRateUSD, t.OneTimeTotalUSD, t.HorizonTotalUSD, p90Note,
	)
	return err
}
