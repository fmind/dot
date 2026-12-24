// Package decimal provides exact base-10 arithmetic backed by github.com/cockroachdb/apd/v3.
package decimal

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/cockroachdb/apd/v3"
)

const (
	maxExponent = 26
	minExponent = -100
	maxDigits   = 28
	divPrec     = 34
)

var (
	zeroVal = apd.New(0, 0)
	oneVal  = apd.New(1, 0)

	// Immutable contexts: never mutate after package initialization.
	exactCtx = apd.Context{
		Precision:   0,
		MaxExponent: apd.MaxExponent,
		MinExponent: apd.MinExponent,
		Rounding:    apd.RoundHalfUp,
		Traps:       apd.DefaultTraps,
	}
	divCtx = apd.Context{
		Precision:   divPrec,
		MaxExponent: apd.MaxExponent,
		MinExponent: apd.MinExponent,
		Rounding:    apd.RoundHalfUp,
		Traps:       apd.DefaultTraps,
	}
	quantizeCtx = apd.Context{
		Precision:   maxDigits,
		MaxExponent: apd.MaxExponent,
		MinExponent: apd.MinExponent,
		Rounding:    apd.RoundHalfUp,
		Traps:       apd.InvalidOperation | apd.Overflow,
	}
	growthCtx = apd.Context{
		Precision:   maxDigits,
		MaxExponent: maxDigits - 1,
		MinExponent: minExponent,
		Rounding:    apd.RoundHalfUp,
		Traps:       apd.InvalidOperation | apd.Overflow,
	}
)

// Decimal is an immutable exact decimal number backed by *apd.Decimal.
type Decimal struct {
	d *apd.Decimal
}

// Zero returns 0.
func Zero() Decimal { return Decimal{d: apd.New(0, 0)} }

// One returns 1.
func One() Decimal { return Decimal{d: apd.New(1, 0)} }

// FromInt returns an exact Decimal for n.
func FromInt(n int64) Decimal {
	return Decimal{d: apd.New(n, 0)}
}

// MustParse parses raw as a Decimal or panics; intended for compile-time constants.
func MustParse(raw string) Decimal {
	d, err := Parse(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// Parse parses a finite base-10 integer, decimal, or scientific-notation string into an exact Decimal.
func Parse(raw string) (Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, "_ \t\r\n") {
		return Decimal{}, fmt.Errorf("invalid decimal %q", raw)
	}
	d, _, err := apd.NewFromString(s)
	if err != nil {
		return Decimal{}, fmt.Errorf("invalid decimal %q", raw)
	}
	if d.Form != apd.Finite {
		return Decimal{}, fmt.Errorf("decimal must be finite: %q", raw)
	}
	if d.Exponent < minExponent || d.Exponent > maxExponent {
		return Decimal{}, fmt.Errorf("decimal exponent out of range: %q", raw)
	}
	if d.IsZero() {
		return Zero(), nil
	}
	adjExp := int64(d.Exponent) + d.NumDigits() - 1
	if adjExp >= maxDigits {
		return Decimal{}, fmt.Errorf("decimal overflow: %q", raw)
	}
	return Decimal{d: d}, nil
}

// ParseJSON decodes a JSON number or numeric string into a Decimal, rejecting booleans, null, and non-finite values.
func ParseJSON(raw jsontext.Value, field string, allowNeg bool) (Decimal, error) {
	if len(raw) == 0 {
		return Decimal{}, fmt.Errorf("%s must be a number", field)
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "true" || trimmed == "false" {
		return Decimal{}, fmt.Errorf("%s must be a number", field)
	}
	var text string
	switch trimmed[0] {
	case '"':
		if err := json.Unmarshal(raw, &text); err != nil {
			return Decimal{}, fmt.Errorf("%s is not a valid decimal: %s", field, trimmed)
		}
	case '-', '+', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '.':
		text = trimmed
	default:
		return Decimal{}, fmt.Errorf("%s must be a number", field)
	}
	parsed, err := Parse(text)
	if err != nil {
		if strings.Contains(err.Error(), "finite") {
			return Decimal{}, fmt.Errorf("%s must be finite", field)
		}
		if strings.Contains(err.Error(), "overflow") || strings.Contains(err.Error(), "range") {
			return Decimal{}, fmt.Errorf("decimal overflow or out of range in %s", field)
		}
		return Decimal{}, fmt.Errorf("%s is not a valid decimal: %q", field, text)
	}
	if !allowNeg && parsed.Sign() < 0 {
		return Decimal{}, fmt.Errorf("%s must be >= 0", field)
	}
	return parsed, nil
}

func wrapClean(out *apd.Decimal) Decimal {
	if out.IsZero() {
		return Zero()
	}
	return Decimal{d: out}
}

// Add returns d + other.
func (d Decimal) Add(other Decimal) Decimal {
	out := new(apd.Decimal)
	_, _ = exactCtx.Add(out, d.dec(), other.dec())
	return wrapClean(out)
}

// Sub returns d - other.
func (d Decimal) Sub(other Decimal) Decimal {
	out := new(apd.Decimal)
	_, _ = exactCtx.Sub(out, d.dec(), other.dec())
	return wrapClean(out)
}

// Mul returns d * other.
func (d Decimal) Mul(other Decimal) Decimal {
	out := new(apd.Decimal)
	_, _ = exactCtx.Mul(out, d.dec(), other.dec())
	return wrapClean(out)
}

// Div returns d / other, failing on division by zero.
func (d Decimal) Div(other Decimal) (Decimal, error) {
	if other.IsZero() {
		return Decimal{}, errors.New("division by zero")
	}
	out := new(apd.Decimal)
	if _, err := divCtx.Quo(out, d.dec(), other.dec()); err != nil {
		return Decimal{}, err
	}
	return wrapClean(out), nil
}

// Cmp compares d and other (-1, 0, +1).
func (d Decimal) Cmp(other Decimal) int { return d.dec().Cmp(other.dec()) }

// Sign returns -1, 0, or +1.
func (d Decimal) Sign() int { return d.dec().Sign() }

// IsZero reports whether d equals 0.
func (d Decimal) IsZero() bool { return d.dec().IsZero() }

// FloorInt returns floor(d) as a *big.Int.
func (d Decimal) FloorInt() *big.Int {
	var floored apd.Decimal
	_, _ = exactCtx.Floor(&floored, d.dec())
	res := new(big.Int).Set(floored.Coeff.MathBigInt())
	if floored.Exponent > 0 {
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(floored.Exponent)), nil)
		res.Mul(res, scale)
	} else if floored.Exponent < 0 {
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(-int64(floored.Exponent)), nil)
		res.Quo(res, scale)
	}
	if floored.Negative && !floored.IsZero() {
		res.Neg(res)
	}
	return res
}

// QuantizeHalfUp rounds d to scale fractional digits using ROUND_HALF_UP (half away from zero).
func (d Decimal) QuantizeHalfUp(scale int) (Decimal, error) {
	out, err := d.quantize(scale)
	if err != nil {
		return Decimal{}, err
	}
	return wrapClean(&out), nil
}

// FormatFixed rounds d to scale digits with ROUND_HALF_UP and formats as a fixed decimal string.
func (d Decimal) FormatFixed(scale int) (string, error) {
	out, err := d.quantize(scale)
	if err != nil {
		return "", err
	}
	return out.Text('f'), nil
}

// FormatExact formats terminating decimals without trailing zeroes (returning "0" for zero).
func (d Decimal) FormatExact() string {
	if d.IsZero() {
		return "0"
	}
	var red apd.Decimal
	red.Reduce(d.dec())
	if red.IsZero() {
		return "0"
	}
	return red.Text('f')
}

// Sqrt computes floor(sqrt(d) * 10^precision) / 10^precision for non-negative d.
func (d Decimal) Sqrt(precision int) (Decimal, error) {
	if d.Sign() < 0 {
		return Decimal{}, errors.New("square root of negative decimal")
	}
	if d.IsZero() {
		return Zero(), nil
	}
	if precision < 0 || precision > maxDigits {
		return Decimal{}, fmt.Errorf("invalid sqrt precision %d", precision)
	}
	// RoundDown keeps root*root <= d.
	sCtx := apd.Context{
		Precision:   uint32(maxDigits + precision + 4),
		MaxExponent: apd.MaxExponent,
		MinExponent: apd.MinExponent,
		Rounding:    apd.RoundDown,
		Traps:       apd.DefaultTraps,
	}
	var res, out apd.Decimal
	if _, err := sCtx.Sqrt(&res, d.dec()); err != nil {
		return Decimal{}, err
	}
	if _, err := sCtx.Quantize(&out, &res, int32(-precision)); err != nil {
		return Decimal{}, err
	}
	return wrapClean(&out), nil
}

func (d Decimal) quantize(scale int) (apd.Decimal, error) {
	if scale < 0 || scale > maxDigits {
		return apd.Decimal{}, fmt.Errorf("invalid scale %d", scale)
	}
	var out apd.Decimal
	if _, err := quantizeCtx.Quantize(&out, d.dec(), int32(-scale)); err != nil {
		return apd.Decimal{}, errors.New("decimal arithmetic overflow")
	}
	if out.IsZero() {
		out.Negative = false
	}
	return out, nil
}

// GrowthSum computes sum_{i=0}^{months-1} (1 + growth)^i with bounded precision.
func GrowthSum(growth Decimal, months int, field string) (Decimal, error) {
	if months < 1 {
		return Decimal{}, errors.New("months must be >= 1")
	}
	negOne := FromInt(-1)
	if growth.Cmp(negOne) <= 0 {
		return Decimal{}, fmt.Errorf("%s must be > -1", field)
	}
	if growth.IsZero() {
		return FromInt(int64(months)), nil
	}
	var step, total, factor apd.Decimal
	if _, err := growthCtx.Add(&step, oneVal, growth.dec()); err != nil {
		return Decimal{}, fmt.Errorf("decimal overflow in %s", field)
	}
	factor.Set(oneVal)
	for i := range months {
		if _, err := growthCtx.Add(&total, &total, &factor); err != nil {
			return Decimal{}, fmt.Errorf("decimal overflow in %s", field)
		}
		if i < months-1 {
			if _, err := growthCtx.Mul(&factor, &factor, &step); err != nil {
				return Decimal{}, fmt.Errorf("decimal overflow in %s", field)
			}
		}
	}
	return wrapClean(&total), nil
}

func (d Decimal) dec() *apd.Decimal {
	if d.d == nil {
		return zeroVal
	}
	return d.d
}
