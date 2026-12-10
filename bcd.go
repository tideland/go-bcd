// Tideland Go BCD
//
// Copyright (C) 2025 Frank Mueller / Tideland / Germany
//
// All rights reserved. Use of this source code is governed
// by the new BSD license.

package bcd

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Common errors returned by the package.
var (
	ErrDivisionByZero = errors.New("division by zero")
	ErrInvalidFormat  = errors.New("invalid decimal format")
	ErrOverflow       = errors.New("numeric overflow")

	// ErrPrecisionLoss is kept for compatibility.
	//
	// Deprecated: no function of the package returns this error.
	ErrPrecisionLoss = errors.New("precision loss")
)

// RoundingMode defines how to round decimal numbers.
type RoundingMode int

const (
	// RoundDown rounds towards zero (truncate).
	RoundDown RoundingMode = iota
	// RoundUp rounds away from zero.
	RoundUp
	// RoundHalfUp rounds to nearest, ties away from zero.
	RoundHalfUp
	// RoundHalfDown rounds to nearest, ties towards zero.
	RoundHalfDown
	// RoundHalfEven rounds to nearest, ties to even (banker's rounding).
	RoundHalfEven
	// RoundCeiling rounds towards positive infinity.
	RoundCeiling
	// RoundFloor rounds towards negative infinity.
	RoundFloor
)

const (
	// defaultFloatScale is the number of decimal places floats are
	// rounded to if no WithScale option is given.
	defaultFloatScale = 6

	// maxExponent limits the exponent of scientific notation to keep
	// inputs like "1e999999999" from allocating huge digit slices.
	maxExponent = 4096

	// maxUint64Digits is the number of decimal digits that always fit
	// into an uint64 and allow the fast division path.
	maxUint64Digits = 19
)

// BCD represents a decimal number using binary coded decimal encoding.
// The zero value is a valid representation of 0. BCD values are
// immutable, all operations return new instances.
type BCD struct {
	// digits stores the decimal digits in little-endian order.
	// For example, 123.45 is stored as [5, 4, 3, 2, 1]. Values
	// created by the package never have leading (most significant)
	// zeros, except for the single digit of zero.
	digits []uint8
	// scale is the number of digits after the decimal point.
	// For 123.45, scale is 2. It may exceed len(digits), e.g.
	// 0.001 is stored as [1] with scale 3.
	scale int
	// negative indicates if the number is negative. It is never
	// set for zero.
	negative bool
}

// Numeric represents types that can be converted to BCD.
type Numeric interface {
	~string | ~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64
}

// Option represents optional parameters for BCD creation.
type Option func(*options)

type options struct {
	scale        int
	roundingMode RoundingMode
}

// WithScale sets the number of decimal places floats are rounded to.
// The default is 6, negative values are treated as 0.
func WithScale(scale int) Option {
	return func(o *options) {
		o.scale = scale
	}
}

// WithRounding sets the rounding mode used when floats are rounded to
// their scale. The default is RoundHalfEven.
func WithRounding(mode RoundingMode) Option {
	return func(o *options) {
		o.roundingMode = mode
	}
}

// newOptions applies the given options on top of the defaults.
func newOptions(scale int, opts []Option) options {
	o := options{
		scale:        scale,
		roundingMode: RoundHalfEven,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	o.scale = max(o.scale, 0)
	return o
}

// New creates a BCD from any numeric type or decimal string. Named
// types like "type Cents int" are supported too. Strings are parsed
// exactly, also in scientific notation. Floats are converted from their
// shortest exact representation and rounded to the scale set by
// WithScale using the mode set by WithRounding.
func New[T Numeric](value T, opts ...Option) (*BCD, error) {
	return fromValue(value, newOptions(defaultFloatScale, opts))
}

// Must creates a BCD and panics on error.
// Useful for package-level variables and constants.
func Must[T Numeric](value T, opts ...Option) *BCD {
	bcd, err := New(value, opts...)
	if err != nil {
		panic(fmt.Sprintf("bcd.Must: %v", err))
	}
	return bcd
}

// Zero returns a BCD representing zero.
func Zero() *BCD {
	return &BCD{digits: []uint8{0}}
}

// fromValue converts any value whose underlying kind is a string,
// an integer, or a float.
func fromValue(value any, o options) (*BCD, error) {
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		return parseString(rv.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return fromInt64(rv.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return fromUint64(rv.Uint()), nil
	case reflect.Float32:
		return fromFloat(rv.Float(), 32, o.scale, o.roundingMode)
	case reflect.Float64:
		return fromFloat(rv.Float(), 64, o.scale, o.roundingMode)
	default:
		return nil, fmt.Errorf("%w: unsupported type %T", ErrInvalidFormat, value)
	}
}

// parseString parses a decimal string like "-123.45" or "1.5e-3"
// into a BCD. Trailing fractional zeros are removed.
func parseString(s string) (*BCD, error) {
	invalid := func() error {
		return fmt.Errorf("%w: %q", ErrInvalidFormat, s)
	}
	str := strings.TrimSpace(s)

	// Sign.
	negative := false
	if str != "" && (str[0] == '-' || str[0] == '+') {
		negative = str[0] == '-'
		str = str[1:]
	}

	// Exponent.
	exponent := 0
	if idx := strings.IndexAny(str, "eE"); idx >= 0 {
		e, err := strconv.Atoi(str[idx+1:])
		if err != nil {
			return nil, invalid()
		}
		if e > maxExponent || e < -maxExponent {
			return nil, fmt.Errorf("%w: exponent of %q out of range", ErrOverflow, s)
		}
		exponent = e
		str = str[:idx]
	}

	// Mantissa.
	intPart, fracPart, _ := strings.Cut(str, ".")
	all := intPart + fracPart
	if all == "" {
		return nil, invalid()
	}
	digits := make([]uint8, len(all))
	for i := range len(all) {
		c := all[len(all)-1-i]
		if c < '0' || c > '9' {
			return nil, invalid()
		}
		digits[i] = c - '0'
	}

	scale := len(fracPart) - exponent
	if scale < 0 {
		digits = shiftDigits(digits, -scale)
		scale = 0
	}
	digits, scale = stripFractionZeros(digits, scale)
	return newBCD(digits, scale, negative), nil
}

// fromInt64 creates a BCD from an int64.
func fromInt64(n int64) *BCD {
	u := uint64(n)
	if n < 0 {
		// Two's complement negation also works for math.MinInt64.
		u = -u
	}
	b := fromUint64(u)
	b.negative = n < 0
	return b
}

// fromUint64 creates a BCD from an uint64.
func fromUint64(u uint64) *BCD {
	return &BCD{digits: uint64ToDigits(u)}
}

// fromFloat creates a BCD from a float with the given bit size. It
// starts with the shortest decimal representation that converts back
// to the same float. A non-negative scale rounds the result.
func fromFloat(f float64, bitSize, scale int, mode RoundingMode) (*BCD, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("%w: %v", ErrInvalidFormat, f)
	}
	b, err := parseString(strconv.FormatFloat(f, 'f', -1, bitSize))
	if err != nil {
		return nil, err
	}
	if scale >= 0 {
		b = b.Round(scale, mode).Normalize()
	}
	return b, nil
}

// newBCD creates a BCD in canonical form: no leading zeros, at least
// one digit, and zero is never negative. It takes ownership of digits.
func newBCD(digits []uint8, scale int, negative bool) *BCD {
	digits = trimDigits(digits)
	if len(digits) == 0 {
		digits = []uint8{0}
		negative = false
	}
	return &BCD{
		digits:   digits,
		scale:    scale,
		negative: negative,
	}
}

// Copy creates a deep copy of the BCD.
func (b *BCD) Copy() *BCD {
	return &BCD{
		digits:   slices.Clone(b.digits),
		scale:    b.scale,
		negative: b.negative,
	}
}

// String returns the string representation of the BCD.
func (b *BCD) String() string {
	if b.IsZero() {
		return "0"
	}

	var sb strings.Builder
	sb.Grow(len(b.digits) + b.scale + 3)

	if b.negative {
		sb.WriteByte('-')
	}

	n := len(b.digits)
	if n <= b.scale {
		// Number is less than 1.
		sb.WriteString("0.")
		for range b.scale - n {
			sb.WriteByte('0')
		}
		for i := n - 1; i >= 0; i-- {
			sb.WriteByte(b.digits[i] + '0')
		}
		return sb.String()
	}

	for i := n - 1; i >= b.scale; i-- {
		sb.WriteByte(b.digits[i] + '0')
	}
	if b.scale > 0 {
		sb.WriteByte('.')
		for i := b.scale - 1; i >= 0; i-- {
			sb.WriteByte(b.digits[i] + '0')
		}
	}
	return sb.String()
}

// IsZero returns true if the BCD is zero.
func (b *BCD) IsZero() bool {
	return isZero(b.digits)
}

// IsNegative returns true if the BCD is negative.
func (b *BCD) IsNegative() bool {
	return b.negative && !b.IsZero()
}

// IsPositive returns true if the BCD is positive.
func (b *BCD) IsPositive() bool {
	return !b.negative && !b.IsZero()
}

// Scale returns the scale (number of decimal places) of the BCD.
func (b *BCD) Scale() int {
	return b.scale
}

// Precision returns the total number of significant digits.
func (b *BCD) Precision() int {
	digits, _ := stripFractionZeros(trimDigits(b.digits), b.scale)
	return max(len(digits), 1)
}

// Abs returns the absolute value of the BCD.
func (b *BCD) Abs() *BCD {
	return newBCD(slices.Clone(b.digits), b.scale, false)
}

// Neg returns the negation of the BCD.
func (b *BCD) Neg() *BCD {
	return newBCD(slices.Clone(b.digits), b.scale, !b.negative)
}

// Normalize removes trailing zeros after the decimal point.
func (b *BCD) Normalize() *BCD {
	digits, scale := stripFractionZeros(slices.Clone(b.digits), b.scale)
	return newBCD(digits, scale, b.negative)
}

// Cmp compares two BCDs and returns:
//
//	-1 if b < other
//	 0 if b == other
//	 1 if b > other
func (b *BCD) Cmp(other *BCD) int {
	bNeg, oNeg := b.IsNegative(), other.IsNegative()
	switch {
	case bNeg && !oNeg:
		return -1
	case !bNeg && oNeg:
		return 1
	}
	result := compareMagnitudes(b, other)
	if bNeg {
		return -result
	}
	return result
}

// Equal returns true if b equals other.
func (b *BCD) Equal(other *BCD) bool {
	return b.Cmp(other) == 0
}

// LessThan returns true if b < other.
func (b *BCD) LessThan(other *BCD) bool {
	return b.Cmp(other) < 0
}

// LessOrEqual returns true if b <= other.
func (b *BCD) LessOrEqual(other *BCD) bool {
	return b.Cmp(other) <= 0
}

// GreaterThan returns true if b > other.
func (b *BCD) GreaterThan(other *BCD) bool {
	return b.Cmp(other) > 0
}

// GreaterOrEqual returns true if b >= other.
func (b *BCD) GreaterOrEqual(other *BCD) bool {
	return b.Cmp(other) >= 0
}

// Add returns b + other.
func (b *BCD) Add(other *BCD) *BCD {
	scale := max(b.scale, other.scale)
	x := shiftDigits(b.digits, scale-b.scale)
	y := shiftDigits(other.digits, scale-other.scale)
	bNeg, oNeg := b.IsNegative(), other.IsNegative()

	if bNeg == oNeg {
		return newBCD(addDigits(x, y), scale, bNeg)
	}
	// Different signs: subtract the smaller magnitude from the larger.
	if compareDigits(x, y) >= 0 {
		return newBCD(subDigits(x, y), scale, bNeg)
	}
	return newBCD(subDigits(y, x), scale, oNeg)
}

// Sub returns b - other.
func (b *BCD) Sub(other *BCD) *BCD {
	return b.Add(other.Neg())
}

// Mul returns b * other.
func (b *BCD) Mul(other *BCD) *BCD {
	if b.IsZero() || other.IsZero() {
		return Zero()
	}
	return newBCD(
		mulDigits(b.digits, other.digits),
		b.scale+other.scale,
		b.IsNegative() != other.IsNegative(),
	)
}

// Div returns b / other with the specified number of decimal places,
// rounded with the given mode. The result has exactly that scale.
// Negative scales are treated as 0.
func (b *BCD) Div(other *BCD, scale int, mode RoundingMode) (*BCD, error) {
	if other.IsZero() {
		return nil, ErrDivisionByZero
	}
	scale = max(scale, 0)
	negative := b.IsNegative() != other.IsNegative()

	// b / other = (B / 10^bs) / (O / 10^os), so the result scaled by
	// 10^scale is B * 10^(os + scale - bs) / O.
	num, den := b.digits, other.digits
	if k := other.scale + scale - b.scale; k >= 0 {
		num = shiftDigits(num, k)
	} else {
		den = shiftDigits(den, -k)
	}
	quotient, remainder := divDigits(num, den)

	if shouldRoundUp(classifyRemainder(remainder, den), quotient[0]%2 == 1, mode, negative) {
		quotient = addDigits(quotient, []uint8{1})
	}
	return newBCD(quotient, scale, negative), nil
}

// DivInt returns the integer quotient b / other, truncated towards zero.
func (b *BCD) DivInt(other *BCD) (*BCD, error) {
	return b.Div(other, 0, RoundDown)
}

// Mod returns the remainder b - other * DivInt(b, other). Like Go's
// % operator the result has the sign of b.
func (b *BCD) Mod(other *BCD) (*BCD, error) {
	quotient, err := b.DivInt(other)
	if err != nil {
		return nil, err
	}
	return b.Sub(quotient.Mul(other)), nil
}

// Round rounds the BCD to the specified number of decimal places using
// the given mode. Negative places are treated as 0. Values that
// already have fewer decimal places are returned unchanged.
func (b *BCD) Round(places int, mode RoundingMode) *BCD {
	places = max(places, 0)
	if b.scale <= places {
		return b.Copy()
	}

	remove := b.scale - places
	digits := b.digits
	if len(digits) <= remove {
		// Pad with leading zeros so that at least one digit is kept.
		padded := make([]uint8, remove+1)
		copy(padded, digits)
		digits = padded
	}

	roundDigit := digits[remove-1]
	sticky := !isZero(digits[:remove-1])
	kept := slices.Clone(digits[remove:])

	if shouldRoundUp(classifyDigits(roundDigit, sticky), kept[0]%2 == 1, mode, b.IsNegative()) {
		kept = addDigits(kept, []uint8{1})
	}
	return newBCD(kept, places, b.negative)
}

// ToInt64 converts the BCD to int64, truncating towards zero. It
// returns ErrOverflow if the value doesn't fit.
func (b *BCD) ToInt64() (int64, error) {
	n, err := strconv.ParseInt(b.Round(0, RoundDown).String(), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s does not fit into int64", ErrOverflow, b)
	}
	return n, nil
}

// ToFloat64 converts the BCD to the nearest float64.
func (b *BCD) ToFloat64() float64 {
	f, _ := strconv.ParseFloat(b.String(), 64)
	return f
}

// MarshalText implements encoding.TextMarshaler. Together with
// UnmarshalText it lets encoding/json use the exact decimal string.
func (b *BCD) MarshalText() ([]byte, error) {
	return []byte(b.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (b *BCD) UnmarshalText(text []byte) error {
	v, err := parseString(string(text))
	if err != nil {
		return err
	}
	*b = *v
	return nil
}

// Value implements driver.Valuer, storing the BCD as decimal string.
func (b *BCD) Value() (driver.Value, error) {
	return b.String(), nil
}

// Scan implements sql.Scanner for string, []byte, int64, and float64
// database values.
func (b *BCD) Scan(src any) error {
	switch v := src.(type) {
	case string:
		return b.UnmarshalText([]byte(v))
	case []byte:
		return b.UnmarshalText(v)
	case int64:
		*b = *fromInt64(v)
		return nil
	case float64:
		f, err := fromFloat(v, 64, -1, RoundHalfEven)
		if err != nil {
			return err
		}
		*b = *f
		return nil
	default:
		return fmt.Errorf("%w: cannot scan %T", ErrInvalidFormat, src)
	}
}

// shift returns b * 10^n. Negative n divide exactly by raising the scale.
func (b *BCD) shift(n int) *BCD {
	scale := b.scale - n
	if scale < 0 {
		return newBCD(shiftDigits(b.digits, -scale), 0, b.negative)
	}
	return newBCD(slices.Clone(b.digits), scale, b.negative)
}

// fixedParts returns the absolute integer and fraction digits of b
// rounded to exactly places decimal places.
func (b *BCD) fixedParts(places int, mode RoundingMode) (string, string) {
	intPart, fracPart, _ := strings.Cut(b.Round(places, mode).Abs().String(), ".")
	return intPart, fracPart + strings.Repeat("0", places-len(fracPart))
}

// Rounding helpers

// fraction classifies the discarded part of a value during rounding.
type fraction int

const (
	fracZero fraction = iota
	fracBelowHalf
	fracHalf
	fracAboveHalf
)

// classifyDigits classifies a discarded fraction by its first digit
// and whether any of the following digits is non-zero.
func classifyDigits(first uint8, sticky bool) fraction {
	switch {
	case first == 0 && !sticky:
		return fracZero
	case first < 5:
		return fracBelowHalf
	case first == 5 && !sticky:
		return fracHalf
	default:
		return fracAboveHalf
	}
}

// classifyRemainder classifies the fraction remainder / divisor.
func classifyRemainder(remainder, divisor []uint8) fraction {
	if isZero(remainder) {
		return fracZero
	}
	switch compareDigits(addDigits(remainder, remainder), divisor) {
	case -1:
		return fracBelowHalf
	case 0:
		return fracHalf
	default:
		return fracAboveHalf
	}
}

// shouldRoundUp determines if rounding should increase the magnitude.
func shouldRoundUp(frac fraction, odd bool, mode RoundingMode, negative bool) bool {
	if frac == fracZero {
		return false
	}
	switch mode {
	case RoundUp:
		return true
	case RoundHalfUp:
		return frac >= fracHalf
	case RoundHalfDown:
		return frac == fracAboveHalf
	case RoundHalfEven:
		return frac == fracAboveHalf || (frac == fracHalf && odd)
	case RoundCeiling:
		return !negative
	case RoundFloor:
		return negative
	default:
		// RoundDown and unknown modes truncate.
		return false
	}
}

// Digit helpers. They work on little-endian digit slices representing
// non-negative integers and never modify their arguments.

// isZero checks if all digits are zero.
func isZero(digits []uint8) bool {
	for _, d := range digits {
		if d != 0 {
			return false
		}
	}
	return true
}

// trimDigits removes leading zeros. Zero results in an empty slice.
func trimDigits(digits []uint8) []uint8 {
	n := len(digits)
	for n > 0 && digits[n-1] == 0 {
		n--
	}
	return digits[:n]
}

// stripFractionZeros removes up to scale trailing fractional zeros.
func stripFractionZeros(digits []uint8, scale int) ([]uint8, int) {
	if isZero(digits) {
		return []uint8{0}, 0
	}
	i := 0
	for i < scale && digits[i] == 0 {
		i++
	}
	return digits[i:], scale - i
}

// shiftDigits returns a copy of digits multiplied by 10^n.
func shiftDigits(digits []uint8, n int) []uint8 {
	shifted := make([]uint8, n+len(digits))
	copy(shifted[n:], digits)
	return shifted
}

// compareDigits compares two magnitudes.
func compareDigits(x, y []uint8) int {
	x, y = trimDigits(x), trimDigits(y)
	if len(x) != len(y) {
		if len(x) > len(y) {
			return 1
		}
		return -1
	}
	for i := len(x) - 1; i >= 0; i-- {
		switch {
		case x[i] > y[i]:
			return 1
		case x[i] < y[i]:
			return -1
		}
	}
	return 0
}

// compareMagnitudes compares the absolute values of two BCDs.
func compareMagnitudes(a, b *BCD) int {
	scale := max(a.scale, b.scale)
	return compareDigits(shiftDigits(a.digits, scale-a.scale), shiftDigits(b.digits, scale-b.scale))
}

// addDigits returns x + y.
func addDigits(x, y []uint8) []uint8 {
	n := max(len(x), len(y))
	sum := make([]uint8, n+1)
	var carry uint8
	for i := range n {
		s := carry
		if i < len(x) {
			s += x[i]
		}
		if i < len(y) {
			s += y[i]
		}
		sum[i] = s % 10
		carry = s / 10
	}
	sum[n] = carry
	return trimDigits(sum)
}

// subDigits returns x - y, x must be greater than or equal to y.
func subDigits(x, y []uint8) []uint8 {
	diff := make([]uint8, len(x))
	var borrow int8
	for i := range x {
		d := int8(x[i]) - borrow
		if i < len(y) {
			d -= int8(y[i])
		}
		borrow = 0
		if d < 0 {
			d += 10
			borrow = 1
		}
		diff[i] = uint8(d)
	}
	return trimDigits(diff)
}

// mulDigits returns x * y using schoolbook multiplication.
func mulDigits(x, y []uint8) []uint8 {
	product := make([]uint8, len(x)+len(y)+1)
	for i, xd := range x {
		if xd == 0 {
			continue
		}
		var carry uint8
		for j, yd := range y {
			// At most 9*9 + 9 + 9 = 99, fits into uint8.
			p := xd*yd + product[i+j] + carry
			product[i+j] = p % 10
			carry = p / 10
		}
		for k := i + len(y); carry > 0; k++ {
			s := product[k] + carry
			product[k] = s % 10
			carry = s / 10
		}
	}
	return trimDigits(product)
}

// divDigits returns quotient and remainder of x / y. Both results have
// at least one digit. y must not be zero.
func divDigits(x, y []uint8) ([]uint8, []uint8) {
	x, y = trimDigits(x), trimDigits(y)
	if len(y) == 0 {
		panic("bcd: division by zero")
	}

	// Fast path for values fitting into uint64.
	if len(x) <= maxUint64Digits && len(y) <= maxUint64Digits {
		xv, yv := digitsToUint64(x), digitsToUint64(y)
		return uint64ToDigits(xv / yv), uint64ToDigits(xv % yv)
	}

	// Schoolbook long division from the most significant digit.
	quotient := make([]uint8, len(x))
	remainder := make([]uint8, 0, len(y)+1)
	for i := len(x) - 1; i >= 0; i-- {
		remainder = trimDigits(slices.Insert(remainder, 0, x[i]))
		var q uint8
		for compareDigits(remainder, y) >= 0 {
			remainder = subDigits(remainder, y)
			q++
		}
		quotient[i] = q
	}
	quotient = trimDigits(quotient)
	if len(quotient) == 0 {
		quotient = []uint8{0}
	}
	if len(remainder) == 0 {
		remainder = []uint8{0}
	}
	return quotient, remainder
}

// digitsToUint64 converts at most maxUint64Digits digits to uint64.
func digitsToUint64(digits []uint8) uint64 {
	var v uint64
	for i := len(digits) - 1; i >= 0; i-- {
		v = v*10 + uint64(digits[i])
	}
	return v
}

// uint64ToDigits converts an uint64 into digits.
func uint64ToDigits(v uint64) []uint8 {
	if v == 0 {
		return []uint8{0}
	}
	digits := make([]uint8, 0, 20)
	for v > 0 {
		digits = append(digits, uint8(v%10))
		v /= 10
	}
	return digits
}
