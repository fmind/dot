package proposal_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/proposal"
)

func TestEvaluateSpecAndRun(t *testing.T) {
	t.Parallel()
	valid := []byte(`{
		"tasks": [
			{"id": "T1", "phase": "Discovery", "p10": 2, "p50": 4, "p90": 8},
			{"id": "T2", "phase": "Build", "p10": 5, "p50": 8, "p90": 14, "category": "delivery"},
			{"id": "T3", "phase": "Gov", "p10": 2, "p50": 4, "p90": 7, "category": "overhead"}
		],
		"pricing": {"rate": "1200", "currency": "EUR", "tax_rate": "0.08875", "discount_pct": "5", "contingency_pct": "10", "utilization": "0.755"}
	}`)
	rep, err := proposal.EvaluateSpec(valid)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.EffortDays.Linear.P50 != "16.00" || rep.Pricing.TaxRate != "0.08875" || rep.EffortDays.Utilization != "0.755" {
		t.Fatalf("unexpected report: %+v", rep)
	}

	var out, errBuf bytes.Buffer
	st := dotcli.New("", true, bytes.NewReader(valid), &out, &errBuf)
	if err := proposal.Run(st, proposal.Options{Spec: "-"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Status: OK (3 tasks)") {
		t.Fatalf("unexpected text output: %q", out.String())
	}

	bad := []byte(`{
		"tasks": [{"id": "T1", "phase": "Build", "p10": 5, "p50": 12, "p90": 15}],
		"pricing": {"rate": 1000, "currency": "EUR", "utilization": "0.90"}
	}`)
	out.Reset()
	stBad := dotcli.New("", true, bytes.NewReader(bad), &out, &errBuf)
	err = proposal.Run(stBad, proposal.Options{Spec: "-", AsJSON: true})
	se, ok := errors.AsType[*errs.SilentExitError](err)
	if !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), `"ok":false`) {
		t.Fatalf("expected SilentExitError(1) with ok:false, got err=%v out=%s", err, out.String())
	}

	for _, invalid := range []string{
		`[]`,
		`{"tasks":[],"pricing":{"rate":1,"currency":"EUR"}}`,
		`{"tasks":[{"id":"T1","phase":"A","p10":1,"p50":2,"p90":4}],"pricing":{"rate":1,"currency":"EUR","bad":1}}`,
		`{"tasks":[{"id":"T1","phase":"A","p10":1,"p50":2,"p90":4}],"pricing":{"rate":"1e30","currency":"EUR"}}`,
		`{"tasks":[{"id":"T1","phase":"A","p10":1,"p50":2,"p90":4}],"pricing":{"rate":1,"currency":null}}`,
		`{"tasks":[{"id":"T1","phase":"A","p10":1,"p50":2,"p90":4,"category":"other"}],"pricing":{"rate":1,"currency":"EUR"}}`,
		`{"tasks":[{"id":"T1","phase":"A","p10":1,"p50":2,"p90":4}],"pricing":{"rate":1,"currency":"EUR","tax_rate":2}}`,
	} {
		if _, err := proposal.EvaluateSpec([]byte(invalid)); err == nil {
			t.Fatalf("expected error for %s", invalid)
		}
	}
}
