// Package decimal provides exact base-10 arithmetic backed by math/big.Rat.
package decimal

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

const (
	maxExponent = 26
	minExponent = -100
	maxDigits   = 28
)

var (
	bigOne  = big.NewInt(1)
	bigTwo  = big.NewInt(2)
	bigFive = big.NewInt(5)
	bigTen  = big.NewInt(10)
	ratZero = new(big.Rat)
	ratOne  = new(big.Rat).SetInt64(1)
)

// Decimal is an immutable exact decimal number backed by *big.Rat.
type Decimal struct {
	r *big.Rat
}

// Zero returns 0.
func Zero() Decimal { return Decimal{r: new(big.Rat)} }

// One returns 1.
func One() Decimal { return Decimal{r: big.NewRat(1, 1)} }

// FromInt returns an exact Decimal for n.
func FromInt(n int64) Decimal {
	return Decimal{r: big.NewRat(n, 1)}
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
	if s == "" {
		return Decimal{}, fmt.Errorf("invalid decimal %q", raw)
	}
	low := strings.ToLower(s)
	if low == "nan" || low == "snan" || strings.Contains(low, "inf") {
		return Decimal{}, fmt.Errorf("decimal must be finite: %q", raw)
	}
	if strings.ContainsAny(s, "_ \t\r\n") {
		return Decimal{}, fmt.Errorf("invalid decimal %q", raw)
	}
	mant, exp, err := splitDecimalParts(s, raw)
	if err != nil {
		return Decimal{}, err
	}
	if exp < minExponent || exp > maxExponent {
		return Decimal{}, fmt.Errorf("decimal exponent out of range: %q", raw)
	}
	r, ok := new(big.Rat).SetString(mant)
	if !ok {
		return Decimal{}, fmt.Errorf("invalid decimal %q", raw)
	}
	if exp != 0 && r.Sign() != 0 {
		scale := new(big.Int).Exp(bigTen, big.NewInt(absInt64(exp)), nil)
		factor := new(big.Rat).SetInt(scale)
		if exp > 0 {
			r.Mul(r, factor)
		} else {
			r.Quo(r, factor)
		}
	}
	if !withinMagnitudeLimit(r, maxDigits) {
		return Decimal{}, fmt.Errorf("decimal overflow: %q", raw)
	}
	return Decimal{r: r}, nil
}

func absInt64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func parseExponent(expStr, orig string) (int64, error) {
	if expStr == "" || strings.ContainsAny(expStr, "eE") {
		return 0, fmt.Errorf("invalid decimal %q", orig)
	}
	sign := int64(1)
	if expStr[0] == '+' || expStr[0] == '-' {
		if expStr[0] == '-' {
			sign = -1
		}
		expStr = expStr[1:]
	}
	if expStr == "" || !allASCII(expStr, isDigit) {
		return 0, fmt.Errorf("invalid decimal %q", orig)
	}
	var mag int64
	for i := range len(expStr) {
		mag = mag*10 + int64(expStr[i]-'0')
		if mag > 1000 {
			return 0, fmt.Errorf("decimal exponent out of range: %q", orig)
		}
	}
	return sign * mag, nil
}

func splitDecimalParts(s, orig string) (mantissa string, exp int64, err error) {
	mant, expStr, hasExp := strings.Cut(s, "e")
	if !hasExp {
		mant, expStr, hasExp = strings.Cut(s, "E")
	}
	if hasExp {
		exp, err = parseExponent(expStr, orig)
		if err != nil {
			return "", 0, err
		}
	}
	if mant == "" {
		return "", 0, fmt.Errorf("invalid decimal %q", orig)
	}
	body := strings.TrimPrefix(strings.TrimPrefix(mant, "+"), "-")
	if body == "" || body == "." || strings.Count(body, ".") > 1 {
		return "", 0, fmt.Errorf("invalid decimal %q", orig)
	}
	intPart, fracPart, _ := strings.Cut(body, ".")
	if (intPart != "" && !allASCII(intPart, isDigit)) || (fracPart != "" && !allASCII(fracPart, isDigit)) {
		return "", 0, fmt.Errorf("invalid decimal %q", orig)
	}
	return mant, exp, nil
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func allASCII(s string, pred func(byte) bool) bool {
	for i := range len(s) {
		if !pred(s[i]) {
			return false
		}
	}
	return true
}

func withinMagnitudeLimit(r *big.Rat, maxWholeDigits int) bool {
	if r == nil || r.Sign() == 0 {
		return true
	}
	absNum := new(big.Int).Abs(r.Num())
	den := r.Denom()
	// Check floor(|num|/den) < 10^maxWholeDigits.
	q := new(big.Int).Quo(absNum, den)
	limit := pow10(maxWholeDigits)
	return q.Cmp(limit) < 0
}

func pow10(n int) *big.Int {
	if n <= 0 {
		return new(big.Int).Set(bigOne)
	}
	return new(big.Int).Exp(bigTen, big.NewInt(int64(n)), nil)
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

// Add returns d + other.
func (d Decimal) Add(other Decimal) Decimal {
	return Decimal{r: new(big.Rat).Add(d.rat(), other.rat())}
}

// Sub returns d - other.
func (d Decimal) Sub(other Decimal) Decimal {
	return Decimal{r: new(big.Rat).Sub(d.rat(), other.rat())}
}

// Mul returns d * other.
func (d Decimal) Mul(other Decimal) Decimal {
	return Decimal{r: new(big.Rat).Mul(d.rat(), other.rat())}
}

// Div returns d / other, failing on division by zero.
func (d Decimal) Div(other Decimal) (Decimal, error) {
	if other.IsZero() {
		return Decimal{}, errors.New("division by zero")
	}
	return Decimal{r: new(big.Rat).Quo(d.rat(), other.rat())}, nil
}

// Cmp compares d and other (-1, 0, +1).
func (d Decimal) Cmp(other Decimal) int { return d.rat().Cmp(other.rat()) }

// Sign returns -1, 0, or +1.
func (d Decimal) Sign() int { return d.rat().Sign() }

// IsZero reports whether d equals 0.
func (d Decimal) IsZero() bool { return d.rat().Sign() == 0 }

// FloorInt returns floor(d) as a *big.Int.
func (d Decimal) FloorInt() *big.Int {
	r := d.rat()
	q, rem := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if rem.Sign() < 0 {
		q.Sub(q, bigOne)
	}
	return q
}

func roundHalfUpInt(r *big.Rat) *big.Int {
	if r.Sign() == 0 {
		return new(big.Int)
	}
	neg := r.Sign() < 0
	absNum := new(big.Int).Abs(r.Num())
	den := r.Denom()
	q, rem := new(big.Int).QuoRem(absNum, den, new(big.Int))
	// Round half away from zero (Python ROUND_HALF_UP): round up iff 2*|rem| >= den.
	twiceRem := new(big.Int).Mul(rem, bigTwo)
	if twiceRem.Cmp(den) >= 0 {
		q.Add(q, bigOne)
	}
	if neg && q.Sign() != 0 {
		q.Neg(q)
	}
	return q
}

// QuantizeHalfUp rounds d to scale fractional digits using ROUND_HALF_UP (half away from zero).
func (d Decimal) QuantizeHalfUp(scale int) (Decimal, error) {
	if scale < 0 || scale > maxDigits {
		return Decimal{}, fmt.Errorf("invalid scale %d", scale)
	}
	factor := pow10(scale)
	scaled := new(big.Rat).Mul(d.rat(), new(big.Rat).SetInt(factor))
	rounded := roundHalfUpInt(scaled)
	if len(new(big.Int).Abs(rounded).String()) > maxDigits {
		return Decimal{}, errors.New("decimal arithmetic overflow")
	}
	if rounded.Sign() == 0 {
		return Zero(), nil
	}
	return Decimal{r: new(big.Rat).SetFrac(rounded, factor)}, nil
}

// FormatFixed rounds d to scale digits with ROUND_HALF_UP and formats as a fixed decimal string.
func (d Decimal) FormatFixed(scale int) (string, error) {
	if scale < 0 || scale > maxDigits {
		return "", fmt.Errorf("invalid scale %d", scale)
	}
	factor := pow10(scale)
	scaled := new(big.Rat).Mul(d.rat(), new(big.Rat).SetInt(factor))
	rounded := roundHalfUpInt(scaled)
	neg := rounded.Sign() < 0
	abs := new(big.Int).Abs(rounded)
	digits := abs.String()
	if len(digits) > maxDigits {
		return "", errors.New("decimal arithmetic overflow")
	}
	if scale == 0 {
		if neg && abs.Sign() != 0 {
			return "-" + digits, nil
		}
		return digits, nil
	}
	if len(digits) <= scale {
		digits = strings.Repeat("0", scale-len(digits)+1) + digits
	}
	split := len(digits) - scale
	out := digits[:split] + "." + digits[split:]
	if neg && abs.Sign() != 0 {
		return "-" + out, nil
	}
	return out, nil
}

// FormatExact formats terminating decimals without trailing zeroes (returning "0" for zero).
func (d Decimal) FormatExact() string {
	r := d.rat()
	if r.Sign() == 0 {
		return "0"
	}
	den := new(big.Int).Set(r.Denom())
	twos, fives := 0, 0
	rem := new(big.Int)
	for {
		q, rr := new(big.Int).QuoRem(den, bigTwo, rem)
		if rr.Sign() != 0 {
			break
		}
		den.Set(q)
		twos++
	}
	for {
		q, rr := new(big.Int).QuoRem(den, bigFive, rem)
		if rr.Sign() != 0 {
			break
		}
		den.Set(q)
		fives++
	}
	if den.Cmp(bigOne) != 0 {
		return r.FloatString(maxDigits)
	}
	scale := max(twos, fives)
	if scale == 0 {
		return r.Num().String()
	}
	neg := r.Sign() < 0
	absNum := new(big.Int).Abs(r.Num())
	mult := new(big.Int).Mul(
		new(big.Int).Exp(bigTwo, big.NewInt(int64(scale-twos)), nil),
		new(big.Int).Exp(bigFive, big.NewInt(int64(scale-fives)), nil),
	)
	digits := new(big.Int).Mul(absNum, mult).String()
	if len(digits) <= scale {
		digits = strings.Repeat("0", scale-len(digits)+1) + digits
	}
	split := len(digits) - scale
	frac := strings.TrimRight(digits[split:], "0")
	out := digits[:split]
	if frac != "" {
		out += "." + frac
	}
	if neg {
		return "-" + out
	}
	return out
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
	scale := pow10(precision)
	scaleSq := new(big.Int).Mul(scale, scale)
	r := d.rat()
	scaledNum := new(big.Int).Mul(r.Num(), scaleSq)
	scaledInt := new(big.Int).Quo(scaledNum, r.Denom())
	root := new(big.Int).Sqrt(scaledInt)
	if root.Sign() == 0 {
		return Zero(), nil
	}
	return Decimal{r: new(big.Rat).SetFrac(root, scale)}, nil
}

// GrowthSum computes sum_{i=0}^{months-1} (1 + growth)^i with bounded rounding per step.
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
	step := One().Add(growth)
	total := new(big.Rat)
	factor := new(big.Rat).Set(ratOne)
	scale := pow10(maxDigits)
	scaleRat := new(big.Rat).SetInt(scale)
	for range months {
		total.Add(total, factor)
		factor.Mul(factor, step.rat())
		// Bound denominator growth across long horizons (e.g. 1200 months).
		if factor.Denom().BitLen() > 128 {
			scaled := new(big.Rat).Mul(factor, scaleRat)
			rounded := roundHalfUpInt(scaled)
			factor.SetFrac(rounded, scale)
		}
	}
	if !withinMagnitudeLimit(total, maxDigits) {
		return Decimal{}, fmt.Errorf("decimal overflow in %s", field)
	}
	return Decimal{r: total}, nil
}

func (d Decimal) rat() *big.Rat {
	if d.r == nil {
		return ratZero
	}
	return d.r
}
