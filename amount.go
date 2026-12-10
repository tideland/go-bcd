// Tideland Go BCD
//
// Copyright (C) 2025 Frank Mueller / Tideland / Germany
//
// All rights reserved. Use of this source code is governed
// by the new BSD license.

package bcd

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/bits"
	"regexp"
	"slices"
	"strings"
)

// Amount errors.
var (
	ErrUnknownCurrency  = errors.New("unknown currency code")
	ErrCurrencyMismatch = errors.New("currency mismatch")
	ErrInvalidAmount    = errors.New("invalid amount")
)

// CurrencyInfo contains information about a currency.
type CurrencyInfo struct {
	Code string
	// NumericCode is the ISO 4217 numeric code. It is empty for
	// currencies without one, e.g. cryptocurrencies.
	NumericCode   string
	DecimalPlaces int
	Symbol        string
	Name          string
}

// currencyData maps ISO 4217 currency codes to their information.
var currencyData = map[string]CurrencyInfo{
	// Major currencies
	"USD": {"USD", "840", 2, "$", "US Dollar"},
	"EUR": {"EUR", "978", 2, "€", "Euro"},
	"GBP": {"GBP", "826", 2, "£", "British Pound"},
	"JPY": {"JPY", "392", 0, "¥", "Japanese Yen"},
	"CHF": {"CHF", "756", 2, "Fr", "Swiss Franc"},
	"CAD": {"CAD", "124", 2, "C$", "Canadian Dollar"},
	"AUD": {"AUD", "036", 2, "A$", "Australian Dollar"},
	"NZD": {"NZD", "554", 2, "NZ$", "New Zealand Dollar"},
	"CNY": {"CNY", "156", 2, "¥", "Chinese Yuan"},
	"INR": {"INR", "356", 2, "₹", "Indian Rupee"},
	"KRW": {"KRW", "410", 0, "₩", "South Korean Won"},
	"SGD": {"SGD", "702", 2, "S$", "Singapore Dollar"},
	"HKD": {"HKD", "344", 2, "HK$", "Hong Kong Dollar"},
	"SEK": {"SEK", "752", 2, "kr", "Swedish Krona"},
	"NOK": {"NOK", "578", 2, "kr", "Norwegian Krone"},
	"DKK": {"DKK", "208", 2, "kr", "Danish Krone"},
	"PLN": {"PLN", "985", 2, "zł", "Polish Zloty"},
	"CZK": {"CZK", "203", 2, "Kč", "Czech Koruna"},
	"HUF": {"HUF", "348", 2, "Ft", "Hungarian Forint"},
	"RUB": {"RUB", "643", 2, "₽", "Russian Ruble"},
	"TRY": {"TRY", "949", 2, "₺", "Turkish Lira"},
	"BRL": {"BRL", "986", 2, "R$", "Brazilian Real"},
	"MXN": {"MXN", "484", 2, "Mex$", "Mexican Peso"},
	"ZAR": {"ZAR", "710", 2, "R", "South African Rand"},
	"AED": {"AED", "784", 2, "د.إ", "UAE Dirham"},
	"SAR": {"SAR", "682", 2, "﷼", "Saudi Riyal"},
	"THB": {"THB", "764", 2, "฿", "Thai Baht"},
	"MYR": {"MYR", "458", 2, "RM", "Malaysian Ringgit"},
	"IDR": {"IDR", "360", 2, "Rp", "Indonesian Rupiah"},
	"PHP": {"PHP", "608", 2, "₱", "Philippine Peso"},
	"VND": {"VND", "704", 0, "₫", "Vietnamese Dong"},
	"ILS": {"ILS", "376", 2, "₪", "Israeli Shekel"},
	"KWD": {"KWD", "414", 3, "KD", "Kuwaiti Dinar"},
	"BHD": {"BHD", "048", 3, "BD", "Bahraini Dinar"},

	// Cryptocurrencies (not part of ISO 4217)
	"BTC": {"BTC", "", 8, "₿", "Bitcoin"},
	"ETH": {"ETH", "", 8, "Ξ", "Ethereum"},

	// Precious metals
	"XAU": {"XAU", "959", 2, "Au", "Gold (ounce)"},
	"XAG": {"XAG", "961", 2, "Ag", "Silver (ounce)"},
	"XPT": {"XPT", "962", 2, "Pt", "Platinum (ounce)"},
	"XPD": {"XPD", "964", 2, "Pd", "Palladium (ounce)"},
}

// currencySymbols maps symbols to currency codes for ParseAmount.
// Symbols shared by several currencies are mapped to the most common
// one ("$" to USD, "¥" to JPY) or listed in ambiguousSymbols. The
// list is sorted by descending length so that e.g. "HK$" is tried
// before "$".
var currencySymbols = func() []struct{ symbol, code string } {
	symbols := []struct{ symbol, code string }{
		{"$", "USD"}, {"US$", "USD"}, {"€", "EUR"}, {"£", "GBP"},
		{"¥", "JPY"}, {"￥", "JPY"}, {"Fr.", "CHF"}, {"Fr", "CHF"},
		{"C$", "CAD"}, {"A$", "AUD"}, {"NZ$", "NZD"}, {"₹", "INR"},
		{"₩", "KRW"}, {"S$", "SGD"}, {"HK$", "HKD"}, {"zł", "PLN"},
		{"Kč", "CZK"}, {"Ft", "HUF"}, {"₽", "RUB"}, {"₺", "TRY"},
		{"R$", "BRL"}, {"Mex$", "MXN"}, {"R", "ZAR"}, {"د.إ", "AED"},
		{"﷼", "SAR"}, {"฿", "THB"}, {"RM", "MYR"}, {"Rp", "IDR"},
		{"₱", "PHP"}, {"₫", "VND"}, {"₪", "ILS"}, {"KD", "KWD"},
		{"BD", "BHD"}, {"₿", "BTC"}, {"Ξ", "ETH"},
	}
	slices.SortStableFunc(symbols, func(a, b struct{ symbol, code string }) int {
		return cmp.Compare(len(b.symbol), len(a.symbol))
	})
	return symbols
}()

// ambiguousSymbols are used by several currencies. Amounts using them
// must be parsed with their ISO code.
var ambiguousSymbols = []string{"kr"}

// Patterns for ISO codes at the beginning or the end of an amount.
var (
	leadingCodePattern  = regexp.MustCompile(`(?i)^([a-z]{3})([^a-z].*)?$`)
	trailingCodePattern = regexp.MustCompile(`(?i)^(.*[^a-z])?([a-z]{3})$`)
)

// lookupCurrency returns the information for a currency code.
func lookupCurrency(code string) (CurrencyInfo, error) {
	info, ok := currencyData[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return CurrencyInfo{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, code)
	}
	return info, nil
}

// Amount represents a monetary amount in a specific currency. Its
// value always has at most the currency's number of decimal places.
// The zero value is an amount of 0 without currency.
type Amount struct {
	amount *BCD
	info   CurrencyInfo
}

// NewAmount creates an Amount from any numeric type supported by New,
// a decimal string, or a BCD (*BCD or BCD). The value is rounded to the
// currency's decimal places using RoundHalfEven or the mode set by
// WithRounding.
func NewAmount[T any](value T, code string, opts ...Option) (*Amount, error) {
	info, err := lookupCurrency(code)
	if err != nil {
		return nil, err
	}
	o := newOptions(info.DecimalPlaces, opts)

	var amount *BCD
	switch v := any(value).(type) {
	case *BCD:
		if v == nil {
			return nil, fmt.Errorf("%w: nil BCD", ErrInvalidAmount)
		}
		amount = v
	case BCD:
		amount = &v
	default:
		amount, err = fromValue(value, o)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidAmount, err)
		}
	}
	return newAmount(amount, info, o.roundingMode), nil
}

// newAmount creates an Amount with the value rounded to the currency.
func newAmount(amount *BCD, info CurrencyInfo, mode RoundingMode) *Amount {
	return &Amount{
		amount: amount.Round(info.DecimalPlaces, mode),
		info:   info,
	}
}

// MustNewAmount creates an Amount and panics on error.
func MustNewAmount[T any](value T, code string, opts ...Option) *Amount {
	a, err := NewAmount(value, code, opts...)
	if err != nil {
		panic(fmt.Sprintf("bcd.MustNewAmount: %v", err))
	}
	return a
}

// IntegerType contains all types accepted as minor units.
type IntegerType interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

// NewAmountMinor creates an Amount from minor units (cents, pence, etc.).
func NewAmountMinor[T IntegerType](minorUnits T, code string) (*Amount, error) {
	info, err := lookupCurrency(code)
	if err != nil {
		return nil, err
	}
	units, err := fromValue(minorUnits, options{})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidAmount, err)
	}
	return &Amount{
		amount: units.shift(-info.DecimalPlaces),
		info:   info,
	}, nil
}

// MustNewAmountMinor creates an Amount from minor units and panics on error.
func MustNewAmountMinor[T IntegerType](minorUnits T, code string) *Amount {
	a, err := NewAmountMinor(minorUnits, code)
	if err != nil {
		panic(fmt.Sprintf("bcd.MustNewAmountMinor: %v", err))
	}
	return a
}

// ParseAmount parses a formatted currency string. The currency is
// identified by an ISO code at the beginning or end ("USD 1,234.56",
// "1.234,56 EUR") or by a symbol before or after the number ("$5",
// "5 €"). Negative amounts use a leading minus ("-$5", "$-5") or the
// accounting format ("($5.00)").
//
// Symbols shared by several currencies resolve to the most common one,
// "$" to USD and "¥" to JPY. The symbol "kr" is rejected as ambiguous,
// use the ISO code instead.
//
// Spaces, apostrophes and underscores are accepted as thousands
// separators. If both "." and "," are present, the last one is the
// decimal separator. Several occurrences of only one of them are
// thousands separators. A single "," followed by exactly three digits
// is a thousands separator, otherwise a decimal one. A single "." is
// always the decimal separator.
func ParseAmount(s string) (*Amount, error) {
	str := strings.TrimSpace(s)

	negative := false
	if strings.HasPrefix(str, "(") && strings.HasSuffix(str, ")") {
		negative = true
		str = strings.TrimSpace(str[1 : len(str)-1])
	}
	if rest, ok := strings.CutPrefix(str, "-"); ok {
		if negative {
			return nil, fmt.Errorf("%w: %q has two signs", ErrInvalidAmount, s)
		}
		negative = true
		str = strings.TrimSpace(rest)
	}

	info, number, err := splitCurrency(str)
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", ErrInvalidAmount, s, err)
	}
	amount, err := parseLocalizedNumber(number)
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", ErrInvalidAmount, s, err)
	}
	if negative {
		if amount.IsNegative() {
			return nil, fmt.Errorf("%w: %q has two signs", ErrInvalidAmount, s)
		}
		amount = amount.Neg()
	}
	return newAmount(amount, info, RoundHalfEven), nil
}

// splitCurrency identifies the currency of str and returns it
// together with the remaining number.
func splitCurrency(str string) (CurrencyInfo, string, error) {
	// ISO code at the beginning or the end. A code may be accompanied
	// by the currency's own symbol, e.g. "$5.00 USD".
	if m := leadingCodePattern.FindStringSubmatch(str); m != nil {
		if info, err := lookupCurrency(m[1]); err == nil {
			return info, stripSymbol(m[2], info.Symbol), nil
		}
	}
	if m := trailingCodePattern.FindStringSubmatch(str); m != nil {
		if info, err := lookupCurrency(m[2]); err == nil {
			return info, stripSymbol(m[1], info.Symbol), nil
		}
	}

	// Symbol before or after the number.
	for _, symbol := range ambiguousSymbols {
		if strings.HasPrefix(str, symbol) || strings.HasSuffix(str, symbol) {
			return CurrencyInfo{}, "", fmt.Errorf("ambiguous currency symbol %q, use an ISO code", symbol)
		}
	}
	for _, cs := range currencySymbols {
		number, found := strings.CutPrefix(str, cs.symbol)
		if !found {
			number, found = strings.CutSuffix(str, cs.symbol)
		}
		if found {
			info, err := lookupCurrency(cs.code)
			return info, number, err
		}
	}
	return CurrencyInfo{}, "", errors.New("cannot identify currency")
}

// stripSymbol removes symbol from the beginning or end of number.
func stripSymbol(number, symbol string) string {
	number = strings.TrimSpace(number)
	if rest, ok := strings.CutPrefix(number, symbol); ok {
		return rest
	}
	if rest, ok := strings.CutSuffix(number, symbol); ok {
		return rest
	}
	return number
}

// parseLocalizedNumber parses a number with thousands and decimal
// separators as described at ParseAmount.
func parseLocalizedNumber(s string) (*BCD, error) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', ' ', ' ', '\'', '’', '_':
			return -1
		}
		return r
	}, s)

	dots, commas := strings.Count(s, "."), strings.Count(s, ",")
	switch {
	case dots > 0 && commas > 0:
		decimalSep, thousandsSep := ".", ","
		if strings.LastIndex(s, ",") > strings.LastIndex(s, ".") {
			decimalSep, thousandsSep = ",", "."
		}
		if strings.Count(s, decimalSep) > 1 {
			return nil, fmt.Errorf("%w: %q has several decimal separators", ErrInvalidFormat, s)
		}
		s = strings.ReplaceAll(s, thousandsSep, "")
		s = strings.Replace(s, decimalSep, ".", 1)
	case dots > 1:
		s = strings.ReplaceAll(s, ".", "")
	case commas > 1:
		s = strings.ReplaceAll(s, ",", "")
	case commas == 1:
		intPart, fracPart, _ := strings.Cut(s, ",")
		if len(fracPart) == 3 && strings.Trim(intPart, "+-0") != "" {
			s = intPart + fracPart
		} else {
			s = intPart + "." + fracPart
		}
	}
	return parseString(s)
}

// value returns the amount's value, zero for the zero Amount.
func (a *Amount) value() *BCD {
	if a.amount == nil {
		return Zero()
	}
	return a.amount
}

// Amount returns the BCD amount.
func (a *Amount) Amount() *BCD {
	return a.value().Copy()
}

// Code returns the ISO 4217 currency code.
func (a *Amount) Code() string {
	return a.info.Code
}

// Symbol returns the currency symbol.
func (a *Amount) Symbol() string {
	return a.info.Symbol
}

// Name returns the currency name.
func (a *Amount) Name() string {
	return a.info.Name
}

// DecimalPlaces returns the number of decimal places for the currency.
func (a *Amount) DecimalPlaces() int {
	return a.info.DecimalPlaces
}

// String returns the default string representation with symbol,
// e.g. "-$1234.50".
func (a *Amount) String() string {
	return a.Format(true, false)
}

// Format formats the amount with the currency's decimal places,
// optionally prefixed by the symbol and followed by the code,
// e.g. "-$1234.50 USD".
func (a *Amount) Format(includeSymbol, includeCode bool) string {
	return a.format("", ".", includeSymbol, includeCode)
}

// FormatWithSeparators formats the amount like Format but with the
// given thousands and decimal separators, e.g. "1.234,50" for
// FormatWithSeparators(".", ",", false, false).
func (a *Amount) FormatWithSeparators(thousandsSep, decimalSep string, includeSymbol, includeCode bool) string {
	return a.format(thousandsSep, decimalSep, includeSymbol, includeCode)
}

// format implements Format and FormatWithSeparators.
func (a *Amount) format(thousandsSep, decimalSep string, includeSymbol, includeCode bool) string {
	value := a.value()
	intPart, fracPart := value.fixedParts(a.info.DecimalPlaces, RoundHalfEven)

	var sb strings.Builder
	if value.IsNegative() {
		sb.WriteByte('-')
	}
	if includeSymbol {
		sb.WriteString(a.info.Symbol)
	}
	sb.WriteString(groupThousands(intPart, thousandsSep))
	if fracPart != "" {
		sb.WriteString(decimalSep)
		sb.WriteString(fracPart)
	}
	if includeCode {
		sb.WriteByte(' ')
		sb.WriteString(a.info.Code)
	}
	return sb.String()
}

// groupThousands inserts sep between groups of three digits.
func groupThousands(digits, sep string) string {
	if sep == "" || len(digits) <= 3 {
		return digits
	}
	var sb strings.Builder
	head := len(digits) % 3
	if head == 0 {
		head = 3
	}
	sb.WriteString(digits[:head])
	for i := head; i < len(digits); i += 3 {
		sb.WriteString(sep)
		sb.WriteString(digits[i : i+3])
	}
	return sb.String()
}

// ToMinorUnits converts the amount to its minor units (e.g., cents).
// It returns ErrOverflow if the result doesn't fit into an int64.
func (a *Amount) ToMinorUnits() (int64, error) {
	return a.value().shift(a.info.DecimalPlaces).ToInt64()
}

// MarshalText implements encoding.TextMarshaler using the format
// "-1234.50 USD", which ParseAmount reads back.
func (a *Amount) MarshalText() ([]byte, error) {
	if a.info.Code == "" {
		return nil, fmt.Errorf("%w: amount without currency", ErrUnknownCurrency)
	}
	return []byte(a.Format(false, true)), nil
}

// UnmarshalText implements encoding.TextUnmarshaler using ParseAmount.
func (a *Amount) UnmarshalText(text []byte) error {
	v, err := ParseAmount(string(text))
	if err != nil {
		return err
	}
	*a = *v
	return nil
}

// Arithmetic operations

// checkCurrency returns ErrCurrencyMismatch if the currencies differ.
func (a *Amount) checkCurrency(other *Amount) error {
	if a.info.Code != other.info.Code {
		return fmt.Errorf("%w: %s != %s", ErrCurrencyMismatch, a.info.Code, other.info.Code)
	}
	return nil
}

// Add adds two amounts of the same currency.
func (a *Amount) Add(other *Amount) (*Amount, error) {
	if err := a.checkCurrency(other); err != nil {
		return nil, err
	}
	return &Amount{amount: a.value().Add(other.value()), info: a.info}, nil
}

// Sub subtracts two amounts of the same currency.
func (a *Amount) Sub(other *Amount) (*Amount, error) {
	if err := a.checkCurrency(other); err != nil {
		return nil, err
	}
	return &Amount{amount: a.value().Sub(other.value()), info: a.info}, nil
}

// Mul multiplies the amount by a factor, rounding the result to the
// currency's decimal places with RoundHalfEven.
func (a *Amount) Mul(factor *BCD) *Amount {
	return newAmount(a.value().Mul(factor), a.info, RoundHalfEven)
}

// MulInt64 multiplies the amount by an integer.
func (a *Amount) MulInt64(n int64) *Amount {
	return a.Mul(fromInt64(n))
}

// MulFloat64 multiplies the amount by a float. The factor is used with
// its shortest exact decimal representation, e.g. 1.23456.
func (a *Amount) MulFloat64(f float64) (*Amount, error) {
	factor, err := fromFloat(f, 64, -1, RoundHalfEven)
	if err != nil {
		return nil, err
	}
	return a.Mul(factor), nil
}

// Div divides the amount by a divisor, rounding the result once to the
// currency's decimal places with RoundHalfEven.
func (a *Amount) Div(divisor *BCD) (*Amount, error) {
	result, err := a.value().Div(divisor, a.info.DecimalPlaces, RoundHalfEven)
	if err != nil {
		return nil, err
	}
	return &Amount{amount: result, info: a.info}, nil
}

// DivInt64 divides the amount by an integer.
func (a *Amount) DivInt64(n int64) (*Amount, error) {
	return a.Div(fromInt64(n))
}

// DivFloat64 divides the amount by a float. The divisor is used with
// its shortest exact decimal representation.
func (a *Amount) DivFloat64(f float64) (*Amount, error) {
	divisor, err := fromFloat(f, 64, -1, RoundHalfEven)
	if err != nil {
		return nil, err
	}
	return a.Div(divisor)
}

// Allocate distributes the amount according to the given ratios. The
// sum of the allocated amounts equals the original amount (no pennies
// lost). Minor units left over after the proportional distribution go
// to the parts with the largest remainders, ties to the earlier part.
func (a *Amount) Allocate(ratios []int) ([]*Amount, error) {
	if len(ratios) == 0 {
		return nil, fmt.Errorf("%w: no ratios provided", ErrInvalidAmount)
	}
	var total uint64
	for _, ratio := range ratios {
		if ratio < 0 {
			return nil, fmt.Errorf("%w: negative ratio", ErrInvalidAmount)
		}
		if total > math.MaxUint64-uint64(ratio) {
			return nil, fmt.Errorf("%w: sum of ratios", ErrOverflow)
		}
		total += uint64(ratio)
	}
	if total == 0 {
		return nil, fmt.Errorf("%w: total ratio is zero", ErrInvalidAmount)
	}

	minorUnits, err := a.ToMinorUnits()
	if err != nil {
		return nil, err
	}
	negative := minorUnits < 0
	units := uint64(minorUnits)
	if negative {
		units = -units
	}

	// units * ratio / total with 128 bit intermediates. The quotient
	// fits into 64 bits because ratio <= total.
	shares := make([]uint64, len(ratios))
	remainders := make([]uint64, len(ratios))
	var allocated uint64
	for i, ratio := range ratios {
		hi, lo := bits.Mul64(units, uint64(ratio))
		shares[i], remainders[i] = bits.Div64(hi, lo, total)
		allocated += shares[i]
	}

	// Less than len(ratios) units are left over.
	order := make([]int, len(ratios))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(x, y int) int {
		return cmp.Compare(remainders[y], remainders[x])
	})
	for _, i := range order[:units-allocated] {
		shares[i]++
	}

	result := make([]*Amount, len(shares))
	for i, share := range shares {
		v := fromUint64(share).shift(-a.info.DecimalPlaces)
		if negative {
			v = v.Neg()
		}
		result[i] = &Amount{amount: v, info: a.info}
	}
	return result, nil
}

// Split divides the amount evenly among n parts.
func (a *Amount) Split(n int) ([]*Amount, error) {
	if n <= 0 {
		return nil, fmt.Errorf("%w: invalid split count", ErrInvalidAmount)
	}
	ratios := make([]int, n)
	for i := range ratios {
		ratios[i] = 1
	}
	return a.Allocate(ratios)
}

// Comparison operations

// IsZero returns true if the amount is zero.
func (a *Amount) IsZero() bool {
	return a.value().IsZero()
}

// IsNegative returns true if the amount is negative.
func (a *Amount) IsNegative() bool {
	return a.value().IsNegative()
}

// IsPositive returns true if the amount is positive.
func (a *Amount) IsPositive() bool {
	return a.value().IsPositive()
}

// Abs returns the absolute value of the amount.
func (a *Amount) Abs() *Amount {
	return &Amount{amount: a.value().Abs(), info: a.info}
}

// Neg returns the negation of the amount.
func (a *Amount) Neg() *Amount {
	return &Amount{amount: a.value().Neg(), info: a.info}
}

// Cmp compares two amounts of the same currency.
// Returns -1 if a < other, 0 if a == other, 1 if a > other.
func (a *Amount) Cmp(other *Amount) (int, error) {
	if err := a.checkCurrency(other); err != nil {
		return 0, err
	}
	return a.value().Cmp(other.value()), nil
}

// Equal returns true if both amounts are equal.
// Returns false if currencies don't match.
func (a *Amount) Equal(other *Amount) bool {
	return a.info.Code == other.info.Code && a.value().Equal(other.value())
}

// GetCurrencyInfo returns the CurrencyInfo for the given code.
func GetCurrencyInfo(code string) (CurrencyInfo, bool) {
	info, err := lookupCurrency(code)
	return info, err == nil
}

// SupportedCurrencies returns the sorted list of all supported
// currency codes.
func SupportedCurrencies() []string {
	return slices.Sorted(maps.Keys(currencyData))
}
