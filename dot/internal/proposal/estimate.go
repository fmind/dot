// Package proposal validates WBS P10/P50/P90 effort estimates with exact decimal totals.
package proposal

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/decimal"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	maxInputBytes = 2 * 1024 * 1024
	sqrtPrecision = 24
)

var (
	decZero          = decimal.Zero()
	decOne           = decimal.One()
	decHundred       = decimal.FromInt(100)
	maxLeafP50       = decimal.FromInt(10)
	minOverheadShare = decimal.MustParse("0.20")
	maxUtilization   = decimal.MustParse("0.80")
	defaultWorkDays  = decimal.FromInt(220)

	rootKeys    = map[string]struct{}{"tasks": {}, "pricing": {}}
	pricingKeys = map[string]struct{}{
		"rate": {}, "currency": {}, "tax_rate": {}, "discount_pct": {},
		"contingency_pct": {}, "utilization": {}, "working_days_per_year": {},
	}
	taskKeys = map[string]struct{}{"id": {}, "phase": {}, "p10": {}, "p50": {}, "p90": {}, "category": {}}
)

// Options configures `dot tool proposal check-estimate`.
type Options struct {
	Spec   string
	AsJSON bool
}

// Range holds formatted P10/P50/P90 effort days.
type Range struct {
	P10 string `json:"p10"`
	P50 string `json:"p50"`
	P90 string `json:"p90"`
}

// EffortDays summarizes linear and RSS-combined effort totals.
type EffortDays struct {
	Linear             Range  `json:"linear"`
	RSSCombined        Range  `json:"rss_combined"`
	DeliveryP50        string `json:"delivery_p50"`
	OverheadP50        string `json:"overhead_p50"`
	OverheadSharePct   string `json:"overhead_share_pct"`
	Utilization        string `json:"utilization"`
	EffectiveDaysP50   string `json:"effective_days_p50"`
	WorkingDaysPerYear string `json:"working_days_per_year"`
	FTEYearsP50        string `json:"fte_years_p50"`
}

// PhaseSummary summarizes effort and P50 subtotal for one phase.
type PhaseSummary struct {
	Phase              string `json:"phase"`
	TaskCount          int    `json:"task_count"`
	P10Days            string `json:"p10_days"`
	P50Days            string `json:"p50_days"`
	P90Days            string `json:"p90_days"`
	P50SubtotalExclTax string `json:"p50_subtotal_excl_tax"`
}

// PricingSummary reports exact commercial pricing totals.
type PricingSummary struct {
	Rate             string `json:"rate"`
	Currency         string `json:"currency"`
	TaxRate          string `json:"tax_rate"`
	DiscountPct      string `json:"discount_pct"`
	ContingencyPct   string `json:"contingency_pct"`
	SubtotalExclTax  string `json:"subtotal_excl_tax"`
	Discount         string `json:"discount"`
	Contingency      string `json:"contingency"`
	TotalExclTax     string `json:"total_excl_tax"`
	Tax              string `json:"tax"`
	TotalInclTax     string `json:"total_incl_tax"`
	RSSP10ExclTax    string `json:"rss_p10_excl_tax"`
	RSSP90ExclTax    string `json:"rss_p90_excl_tax"`
	LinearP90ExclTax string `json:"linear_p90_excl_tax"`
}

// Report is the structured JSON payload emitted by `dot tool proposal check-estimate`.
type Report struct {
	OK         bool           `json:"ok"`
	TaskCount  int            `json:"task_count"`
	Currency   string         `json:"currency"`
	EffortDays EffortDays     `json:"effort_days"`
	Phases     []PhaseSummary `json:"phases"`
	Pricing    PricingSummary `json:"pricing"`
	Violations []string       `json:"violations"`
}

type parsedPricing struct {
	rate     decimal.Decimal
	currency string
	tax      decimal.Decimal
	cont     decimal.Decimal
	disc     decimal.Decimal
	util     decimal.Decimal
	wdays    decimal.Decimal
}

type phaseAgg struct {
	name  string
	p10   decimal.Decimal
	p50   decimal.Decimal
	p90   decimal.Decimal
	tasks int
}

type taskAgg struct {
	s10    decimal.Decimal
	s50    decimal.Decimal
	s90    decimal.Decimal
	delP50 decimal.Decimal
	ovhP50 decimal.Decimal
	rssLo  decimal.Decimal
	rssHi  decimal.Decimal
	phases []*phaseAgg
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

func decodeObject(raw jsontext.Value) (map[string]jsontext.Value, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed[0] != '{' {
		return nil, false
	}
	var obj map[string]jsontext.Value
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, false
	}
	return obj, true
}

func decodeString(raw jsontext.Value) (string, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return strings.TrimSpace(s), true
}

func parseOptDec(obj map[string]jsontext.Value, key string, def decimal.Decimal, field string) (decimal.Decimal, error) {
	raw, ok := obj[key]
	if !ok {
		return def, nil
	}
	return decimal.ParseJSON(raw, field, true)
}

func parsePricing(raw jsontext.Value) (parsedPricing, []string, error) {
	obj, ok := decodeObject(raw)
	if !ok {
		return parsedPricing{}, nil, errors.New("estimate spec requires non-empty 'tasks' list and 'pricing' object")
	}
	if err := checkKeys(obj, pricingKeys, "pricing"); err != nil {
		return parsedPricing{}, nil, err
	}
	rate, err := decimal.ParseJSON(obj["rate"], "pricing.rate", true)
	if err != nil {
		return parsedPricing{}, nil, err
	}
	currency, ok := decodeString(obj["currency"])
	if !ok || rate.Sign() <= 0 || currency == "" {
		return parsedPricing{}, nil, errors.New("pricing requires rate > 0 and non-empty string 'currency'")
	}
	tax, err := parseOptDec(obj, "tax_rate", decZero, "pricing.tax_rate")
	if err != nil {
		return parsedPricing{}, nil, err
	}
	cont, err := parseOptDec(obj, "contingency_pct", decZero, "pricing.contingency_pct")
	if err != nil {
		return parsedPricing{}, nil, err
	}
	disc, err := parseOptDec(obj, "discount_pct", decZero, "pricing.discount_pct")
	if err != nil {
		return parsedPricing{}, nil, err
	}
	util, err := parseOptDec(obj, "utilization", maxUtilization, "pricing.utilization")
	if err != nil {
		return parsedPricing{}, nil, err
	}
	wdays, err := parseOptDec(obj, "working_days_per_year", defaultWorkDays, "pricing.working_days_per_year")
	if err != nil {
		return parsedPricing{}, nil, err
	}
	if tax.Sign() < 0 || tax.Cmp(decOne) > 0 ||
		cont.Sign() < 0 || cont.Cmp(decHundred) > 0 ||
		disc.Sign() < 0 || disc.Cmp(decHundred) > 0 ||
		util.Sign() <= 0 || util.Cmp(decOne) > 0 ||
		wdays.Sign() <= 0 {
		return parsedPricing{}, nil, errors.New("pricing percentages/utilization/working_days_per_year out of bounds")
	}
	var violations []string
	if util.Cmp(maxUtilization) > 0 {
		violations = append(violations, fmt.Sprintf("pricing.utilization (%s) exceeds maximum allowed 0.80 (80%%).", util.FormatExact()))
	}
	return parsedPricing{rate: rate, currency: currency, tax: tax, cont: cont, disc: disc, util: util, wdays: wdays}, violations, nil
}

func parseOneTask(idx int, raw jsontext.Value) (tid, phase, cat string, p10, p50, p90 decimal.Decimal, err error) {
	obj, ok := decodeObject(raw)
	if !ok {
		return "", "", "", decZero, decZero, decZero, fmt.Errorf("tasks[%d] must be a JSON object", idx)
	}
	if err := checkKeys(obj, taskKeys, fmt.Sprintf("tasks[%d]", idx)); err != nil {
		return "", "", "", decZero, decZero, decZero, err
	}
	tid, tidOK := decodeString(obj["id"])
	phase, phOK := decodeString(obj["phase"])
	cat = "delivery"
	if rawCat, hasCat := obj["category"]; hasCat && strings.TrimSpace(string(rawCat)) != "null" {
		c, okC := decodeString(rawCat)
		if !okC {
			return "", "", "", decZero, decZero, decZero, fmt.Errorf("tasks[%d] requires non-empty id, phase, and category in {delivery, overhead}", idx)
		}
		cat = strings.ToLower(c)
	}
	if !tidOK || !phOK || tid == "" || phase == "" || (cat != "delivery" && cat != "overhead") {
		return "", "", "", decZero, decZero, decZero, fmt.Errorf("tasks[%d] requires non-empty id, phase, and category in {delivery, overhead}", idx)
	}
	p10, err = decimal.ParseJSON(obj["p10"], tid+".p10", true)
	if err != nil {
		return "", "", "", decZero, decZero, decZero, err
	}
	p50, err = decimal.ParseJSON(obj["p50"], tid+".p50", true)
	if err != nil {
		return "", "", "", decZero, decZero, decZero, err
	}
	p90, err = decimal.ParseJSON(obj["p90"], tid+".p90", true)
	if err != nil {
		return "", "", "", decZero, decZero, decZero, err
	}
	return tid, phase, cat, p10, p50, p90, nil
}

func aggregateTasks(rawTasks []jsontext.Value, violations *[]string) (taskAgg, error) {
	seen := make(map[string]struct{}, len(rawTasks))
	phaseIdx := make(map[string]*phaseAgg)
	agg := taskAgg{}
	for i, raw := range rawTasks {
		tid, phase, cat, p10, p50, p90, err := parseOneTask(i+1, raw)
		if err != nil {
			return taskAgg{}, err
		}
		if _, dup := seen[tid]; dup {
			*violations = append(*violations, fmt.Sprintf("Duplicate task id '%s'.", tid))
		}
		seen[tid] = struct{}{}
		if p10.Sign() <= 0 || p10.Cmp(p50) >= 0 || p50.Cmp(p90) >= 0 {
			*violations = append(*violations, fmt.Sprintf("Task '%s' must satisfy 0 < p10 < p50 < p90.", tid))
		} else if p90.Sub(p50).Cmp(p50.Sub(p10)) < 0 {
			*violations = append(*violations, fmt.Sprintf("Task '%s' is not right-skewed: (p90 - p50) < (p50 - p10).", tid))
		}
		if p50.Cmp(maxLeafP50) > 0 {
			*violations = append(*violations, fmt.Sprintf("Task '%s' leaf p50 (%s days) exceeds the 10-day cap.", tid, p50.FormatExact()))
		}
		agg.s10 = agg.s10.Add(p10)
		agg.s50 = agg.s50.Add(p50)
		agg.s90 = agg.s90.Add(p90)
		if cat == "overhead" {
			agg.ovhP50 = agg.ovhP50.Add(p50)
		} else {
			agg.delP50 = agg.delP50.Add(p50)
		}
		dLo := p50.Sub(p10)
		dHi := p90.Sub(p50)
		agg.rssLo = agg.rssLo.Add(dLo.Mul(dLo))
		agg.rssHi = agg.rssHi.Add(dHi.Mul(dHi))
		pb, exists := phaseIdx[phase]
		if !exists {
			pb = &phaseAgg{name: phase}
			phaseIdx[phase] = pb
			agg.phases = append(agg.phases, pb)
		}
		pb.p10 = pb.p10.Add(p10)
		pb.p50 = pb.p50.Add(p50)
		pb.p90 = pb.p90.Add(p90)
		pb.tasks++
	}
	return agg, nil
}

func netExclTax(days, rate, discPct, contPct decimal.Decimal) (decimal.Decimal, error) {
	sub, err := days.Mul(rate).QuantizeHalfUp(2)
	if err != nil {
		return decimal.Zero(), err
	}
	discRaw, err := sub.Mul(discPct).Div(decHundred)
	if err != nil {
		return decimal.Zero(), err
	}
	disc, err := discRaw.QuantizeHalfUp(2)
	if err != nil {
		return decimal.Zero(), err
	}
	contRaw, err := sub.Sub(disc).Mul(contPct).Div(decHundred)
	if err != nil {
		return decimal.Zero(), err
	}
	cont, err := contRaw.QuantizeHalfUp(2)
	if err != nil {
		return decimal.Zero(), err
	}
	return sub.Sub(disc).Add(cont), nil
}

// EvaluateSpec validates a WBS estimate spec JSON document and computes exact decimal totals.
func EvaluateSpec(raw []byte) (Report, error) {
	root, ok := decodeObject(raw)
	if !ok {
		return Report{}, errors.New("estimate spec requires non-empty 'tasks' list and 'pricing' object")
	}
	var rawTasks []jsontext.Value
	if tRaw, hasT := root["tasks"]; !hasT || json.Unmarshal(tRaw, &rawTasks) != nil || len(rawTasks) == 0 {
		return Report{}, errors.New("estimate spec requires non-empty 'tasks' list and 'pricing' object")
	}
	pRaw, hasP := root["pricing"]
	if !hasP {
		return Report{}, errors.New("estimate spec requires non-empty 'tasks' list and 'pricing' object")
	}
	if err := checkKeys(root, rootKeys, "spec"); err != nil {
		return Report{}, err
	}
	p, violations, err := parsePricing(pRaw)
	if err != nil {
		return Report{}, err
	}
	agg, err := aggregateTasks(rawTasks, &violations)
	if err != nil {
		return Report{}, err
	}
	ovhShare := decZero
	if agg.s50.Sign() > 0 {
		ovhShare, err = agg.ovhP50.Div(agg.s50)
		if err != nil {
			return Report{}, err
		}
	}
	if ovhShare.Cmp(minOverheadShare) < 0 {
		pctS, ferr := ovhShare.Mul(decHundred).FormatFixed(2)
		if ferr != nil {
			return Report{}, ferr
		}
		violations = append(violations, fmt.Sprintf("Overhead share is %s%%; must be >= 20.00%%.", pctS))
	}
	sqrtLo, err := agg.rssLo.Sqrt(sqrtPrecision)
	if err != nil {
		return Report{}, err
	}
	sqrtHi, err := agg.rssHi.Sqrt(sqrtPrecision)
	if err != nil {
		return Report{}, err
	}
	rssP10 := agg.s50.Sub(sqrtLo)
	rssP90 := agg.s50.Add(sqrtHi)

	return buildReport(len(rawTasks), p, agg, ovhShare, rssP10, rssP90, violations)
}

func buildReport(taskCount int, p parsedPricing, agg taskAgg, ovhShare, rssP10, rssP90 decimal.Decimal, violations []string) (Report, error) {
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
	sub, err := agg.s50.Mul(p.rate).QuantizeHalfUp(2)
	if err != nil {
		return Report{}, err
	}
	discRaw, err := sub.Mul(p.disc).Div(decHundred)
	if err != nil {
		return Report{}, err
	}
	disc, err := discRaw.QuantizeHalfUp(2)
	if err != nil {
		return Report{}, err
	}
	contRaw, err := sub.Sub(disc).Mul(p.cont).Div(decHundred)
	if err != nil {
		return Report{}, err
	}
	cont, err := contRaw.QuantizeHalfUp(2)
	if err != nil {
		return Report{}, err
	}
	excl := sub.Sub(disc).Add(cont)
	taxAmt, err := excl.Mul(p.tax).QuantizeHalfUp(2)
	if err != nil {
		return Report{}, err
	}
	effRaw, err := agg.s50.Div(p.util)
	if err != nil {
		return Report{}, err
	}
	effDays, err := effRaw.QuantizeHalfUp(2)
	if err != nil {
		return Report{}, err
	}
	fteRaw, err := effDays.Div(p.wdays)
	if err != nil {
		return Report{}, err
	}
	fteYr, err := fteRaw.FormatFixed(3)
	if err != nil {
		return Report{}, err
	}
	utilQ2, err := p.util.QuantizeHalfUp(2)
	if err != nil {
		return Report{}, err
	}
	utilStr := p.util.FormatExact()
	if p.util.Cmp(utilQ2) == 0 {
		utilStr = fmt2(p.util)
	}
	rssP10Excl, err := netExclTax(rssP10, p.rate, p.disc, p.cont)
	if err != nil {
		return Report{}, err
	}
	rssP90Excl, err := netExclTax(rssP90, p.rate, p.disc, p.cont)
	if err != nil {
		return Report{}, err
	}
	linP90Excl, err := netExclTax(agg.s90, p.rate, p.disc, p.cont)
	if err != nil {
		return Report{}, err
	}
	phases := make([]PhaseSummary, 0, len(agg.phases))
	for _, ph := range agg.phases {
		phases = append(phases, PhaseSummary{
			Phase:              ph.name,
			TaskCount:          ph.tasks,
			P10Days:            fmt2(ph.p10),
			P50Days:            fmt2(ph.p50),
			P90Days:            fmt2(ph.p90),
			P50SubtotalExclTax: fmt2(ph.p50.Mul(p.rate)),
		})
	}
	if violations == nil {
		violations = []string{}
	}
	rep := Report{
		OK:        len(violations) == 0,
		TaskCount: taskCount,
		Currency:  p.currency,
		EffortDays: EffortDays{
			Linear:             Range{P10: fmt2(agg.s10), P50: fmt2(agg.s50), P90: fmt2(agg.s90)},
			RSSCombined:        Range{P10: fmt2(rssP10), P50: fmt2(agg.s50), P90: fmt2(rssP90)},
			DeliveryP50:        fmt2(agg.delP50),
			OverheadP50:        fmt2(agg.ovhP50),
			OverheadSharePct:   fmt2(ovhShare.Mul(decHundred)),
			Utilization:        utilStr,
			EffectiveDaysP50:   fmt2(effDays),
			WorkingDaysPerYear: p.wdays.FormatExact(),
			FTEYearsP50:        fteYr,
		},
		Phases: phases,
		Pricing: PricingSummary{
			Rate:             fmt2(p.rate),
			Currency:         p.currency,
			TaxRate:          p.tax.FormatExact(),
			DiscountPct:      fmt2(p.disc),
			ContingencyPct:   fmt2(p.cont),
			SubtotalExclTax:  fmt2(sub),
			Discount:         fmt2(disc),
			Contingency:      fmt2(cont),
			TotalExclTax:     fmt2(excl),
			Tax:              fmt2(taxAmt),
			TotalInclTax:     fmt2(excl.Add(taxAmt)),
			RSSP10ExclTax:    fmt2(rssP10Excl),
			RSSP90ExclTax:    fmt2(rssP90Excl),
			LinearP90ExclTax: fmt2(linP90Excl),
		},
		Violations: violations,
	}
	return rep, err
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
			return nil, errors.New("refusing symlinked spec file: " + source)
		}
		//nolint:gosec // G304: source is a user-supplied spec file checked against symlinks.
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
		return nil, fmt.Errorf("spec input exceeds %d bytes limit", maxInputBytes)
	}
	return data, nil
}

func writeEstimateText(w io.Writer, rep Report) error {
	status := "OK"
	if !rep.OK {
		status = "FAILED"
	}
	if _, err := fmt.Fprintf(w,
		"Status: %s (%d tasks) | P50=%sd (RSS P90=%sd) | %s excl. tax -> %s %s incl. tax\n",
		status, rep.TaskCount, rep.EffortDays.Linear.P50, rep.EffortDays.RSSCombined.P90,
		rep.Pricing.TotalExclTax, rep.Pricing.TotalInclTax, rep.Currency,
	); err != nil {
		return err
	}
	for _, v := range rep.Violations {
		if _, err := fmt.Fprintf(w, "  - %s\n", v); err != nil {
			return err
		}
	}
	return nil
}

// Run executes `dot tool proposal check-estimate`.
func Run(state *dotcli.State, opts Options) error {
	raw, err := readBounded(state.Stdin, opts.Spec)
	if err != nil {
		return err
	}
	rep, err := EvaluateSpec(raw)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		err = report.WriteJSON(state.Stdout, rep)
	} else {
		err = writeEstimateText(state.Stdout, rep)
	}
	if err != nil {
		return err
	}
	if !rep.OK {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
