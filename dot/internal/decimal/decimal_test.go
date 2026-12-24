package decimal_test

import (
	"encoding/json/jsontext"
	"math/big"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/fmind/dot/dot/internal/decimal"
)

func TestParseFormatAndArithmetic(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw   string
		exact string
		fixed string
	}{
		{"0", "0", "0.00"},
		{"-0.00", "0", "0.00"},
		{"1200", "1200", "1200.00"},
		{"0.08875", "0.08875", "0.09"},
		{"0.755", "0.755", "0.76"},
		{"1.005", "1.005", "1.01"},
		{"-1.005", "-1.005", "-1.01"},
		{"2.5e-3", "0.0025", "0.00"},
		{"1.5E+2", "150", "150.00"},
	}
	for _, tc := range cases {
		d, err := decimal.Parse(tc.raw)
		if err != nil {
			t.Fatalf("Parse(%q) err = %v", tc.raw, err)
		}
		if got := d.FormatExact(); got != tc.exact {
			t.Fatalf("Parse(%q).FormatExact() = %q, want %q", tc.raw, got, tc.exact)
		}
		if got, err := d.FormatFixed(2); err != nil || got != tc.fixed {
			t.Fatalf("Parse(%q).FormatFixed(2) = (%q, %v), want %q", tc.raw, got, err, tc.fixed)
		}
	}

	for _, bad := range []string{"", "   ", "NaN", "Inf", "-Infinity", "1e30", "1e-200", "1_000", "abc", "1.2.3", "."} {
		if _, err := decimal.Parse(bad); err == nil {
			t.Fatalf("Parse(%q) expected error", bad)
		}
	}

	if _, err := decimal.ParseJSON(jsontext.Value("true"), "f", false); err == nil {
		t.Fatal("expected bool rejected")
	}
	if _, err := decimal.ParseJSON(jsontext.Value("null"), "f", false); err == nil {
		t.Fatal("expected null rejected")
	}
	if _, err := decimal.ParseJSON(jsontext.Value(`"-1"`), "f", false); err == nil {
		t.Fatal("expected negative rejected")
	}
	if d, err := decimal.ParseJSON(jsontext.Value(`"-1.5"`), "f", true); err != nil || d.FormatExact() != "-1.5" {
		t.Fatalf("ParseJSON allowNeg = (%v, %v)", d, err)
	}
	if _, err := decimal.ParseJSON(jsontext.Value(`"1e30"`), "f", false); err == nil {
		t.Fatal("expected 1e30 overflow")
	}
}

func TestFloorSqrtAndGrowthSum(t *testing.T) {
	t.Parallel()
	negFrac := decimal.MustParse("-1.2")
	if got := negFrac.FloorInt(); got.Cmp(big.NewInt(-2)) != 0 {
		t.Fatalf("floor(-1.2) = %s, want -2", got)
	}
	posFrac := decimal.MustParse("1.9")
	if got := posFrac.FloorInt(); got.Cmp(big.NewInt(1)) != 0 {
		t.Fatalf("floor(1.9) = %s, want 1", got)
	}
	if _, err := decimal.One().Div(decimal.Zero()); err == nil {
		t.Fatal("expected div by zero error")
	}
	if _, err := decimal.FromInt(-1).Sqrt(8); err == nil {
		t.Fatal("expected negative sqrt error")
	}
	s, err := decimal.FromInt(2).Sqrt(24)
	if err != nil {
		t.Fatal(err)
	}
	fixed, err := s.FormatFixed(6)
	if err != nil || fixed != "1.414214" {
		t.Fatalf("sqrt(2) fixed = (%q, %v), want 1.414214", fixed, err)
	}
	if g, err := decimal.GrowthSum(decimal.Zero(), 1200, "g"); err != nil || g.FormatExact() != "1200" {
		t.Fatalf("GrowthSum zero = (%v, %v)", g, err)
	}
	if g, err := decimal.GrowthSum(decimal.MustParse("0.01"), 120, "g"); err != nil || strings.HasPrefix(g.FormatExact(), "-") {
		t.Fatalf("GrowthSum 0.01x120 = (%v, %v)", g, err)
	}
	if _, err := decimal.GrowthSum(decimal.MustParse("-1"), 12, "g"); err == nil {
		t.Fatal("expected growth <= -1 error")
	}
	if _, err := decimal.GrowthSum(decimal.Zero(), 0, "g"); err == nil {
		t.Fatal("expected months < 1 error")
	}
	// 1e26 + 1e26 fits in 28 digits on the final iteration when the unused trailing multiply is skipped.
	if g, err := decimal.GrowthSum(decimal.MustParse("1e26"), 2, "g"); err != nil {
		t.Fatalf("GrowthSum final-iteration boundary overflowed unexpectedly: %v", err)
	} else if want := "100000000000000000000000002"; g.FormatExact() != want {
		t.Fatalf("GrowthSum(1e26, 2) = %s, want %s", g.FormatExact(), want)
	}
}

func TestDecimalProperties(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.Int64Range(-1_000_000, 1_000_000).Draw(t, "n")
		scale := rapid.IntRange(0, 6).Draw(t, "scale")
		d := decimal.FromInt(n)
		divisor := decimal.FromInt(1)
		for range scale {
			divisor = divisor.Mul(decimal.FromInt(10))
		}
		val, err := d.Div(divisor)
		if err != nil {
			t.Fatal(err)
		}
		roundTrip, err := decimal.Parse(val.FormatExact())
		if err != nil {
			t.Fatalf("Parse(FormatExact(%q)) failed: %v", val.FormatExact(), err)
		}
		if roundTrip.Cmp(val) != 0 {
			t.Fatalf("round-trip mismatch: %s vs %s", roundTrip.FormatExact(), val.FormatExact())
		}
		if val.Sign() >= 0 {
			root, err := val.Sqrt(12)
			if err != nil {
				t.Fatal(err)
			}
			sq := root.Mul(root)
			if sq.Cmp(val) > 0 {
				t.Fatalf("sqrt(%s)^2 = %s > %s", val.FormatExact(), sq.FormatExact(), val.FormatExact())
			}
		}
		q, err := val.QuantizeHalfUp(2)
		if err != nil {
			t.Fatal(err)
		}
		diff := val.Sub(q)
		halfCent := decimal.MustParse("0.005")
		if diff.Sign() < 0 {
			diff = decimal.Zero().Sub(diff)
		}
		if diff.Cmp(halfCent) > 0 {
			t.Fatalf("quantize error %s > 0.005 for %s -> %s", diff.FormatExact(), val.FormatExact(), q.FormatExact())
		}
	})
}
