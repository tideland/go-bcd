// Tideland Go BCD
//
// Copyright (C) 2025 Frank Mueller / Tideland / Germany
//
// All rights reserved. Use of this source code is governed
// by the new BSD license.

package bcd

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"tideland.dev/go/asserts/verify"
)

func TestAmountMinorUnits(t *testing.T) {
	tests := []struct {
		value string
		code  string
		want  int64
	}{
		{"10.10", "EUR", 1010},
		{"10.1", "EUR", 1010},
		{"-10.10", "EUR", -1010},
		{"100", "JPY", 100},
		{"1.234", "KWD", 1234},
		{"0.01", "USD", 1},
		{"92233720368547758.07", "USD", math.MaxInt64},
	}
	for _, tt := range tests {
		got, err := MustNewAmount(tt.value, tt.code).ToMinorUnits()
		verify.NoError(t, err)
		verify.Equal(t, got, tt.want, tt.value+" "+tt.code)
	}
	_, err := MustNewAmount("92233720368547758.08", "USD").ToMinorUnits()
	verify.IsError(t, err, ErrOverflow)
}

func TestAmountFromMinorUnits(t *testing.T) {
	withTimeout(t, func() {
		verify.Equal(t, MustNewAmountMinor(int64(1e13), "USD").String(), "$100000000000.00")
	})
	verify.Equal(t, MustNewAmountMinor(-5, "USD").String(), "-$0.05")
	verify.Equal(t, MustNewAmountMinor(uint64(math.MaxUint64), "JPY").String(), "¥18446744073709551615")
	verify.Equal(t, MustNewAmountMinor(1234, "KWD").Format(false, true), "1.234 KWD")

	type Cents int64
	verify.Equal(t, MustNewAmountMinor(Cents(199), "EUR").String(), "€1.99")
}

func TestAmountRounding(t *testing.T) {
	verify.Equal(t, MustNewAmount("100.4", "JPY").String(), "¥100")
	verify.Equal(t, MustNewAmount("100.5", "JPY").String(), "¥100")
	verify.Equal(t, MustNewAmount("101.5", "JPY").String(), "¥102")
	verify.Equal(t, MustNewAmount("1000.4", "JPY").String(), "¥1000")
	verify.Equal(t, MustNewAmount("1.005", "USD", WithRounding(RoundHalfUp)).String(), "$1.01")
	verify.Equal(t, MustNewAmount(Must("1.005"), "USD", WithRounding(RoundUp)).String(), "$1.01")

	type Price float64
	verify.Equal(t, MustNewAmount(Price(9.99), "EUR").String(), "€9.99")

	_, err := NewAmount([]int{1}, "USD")
	verify.IsError(t, err, ErrInvalidAmount)
	_, err = NewAmount((*BCD)(nil), "USD")
	verify.IsError(t, err, ErrInvalidAmount)
	_, err = NewAmount(1, "XXX")
	verify.IsError(t, err, ErrUnknownCurrency)
}

func TestAmountSplitAllocate(t *testing.T) {
	sum := func(parts []*Amount) *BCD {
		total := Zero()
		for _, p := range parts {
			total = total.Add(p.Amount())
		}
		return total
	}
	strs := func(parts []*Amount) []string {
		var out []string
		for _, p := range parts {
			out = append(out, p.String())
		}
		return out
	}

	a := MustNewAmount("10.10", "EUR")
	parts, err := a.Split(2)
	verify.NoError(t, err)
	verify.SliceEqual(t, strs(parts), []string{"€5.05", "€5.05"})

	neg := MustNewAmount("-100", "USD")
	parts, err = neg.Split(3)
	verify.NoError(t, err)
	verify.SliceEqual(t, strs(parts), []string{"-$33.34", "-$33.33", "-$33.33"})
	verify.True(t, sum(parts).Equal(neg.Amount()))

	// Largest remainder: 1/6 and 5/6 of 1 cent -> 0.83 cents go to the second part.
	parts, err = MustNewAmount("0.01", "USD").Allocate([]int{1, 5})
	verify.NoError(t, err)
	verify.SliceEqual(t, strs(parts), []string{"$0.00", "$0.01"})

	// Large values must not overflow intermediate products.
	big := MustNewAmountMinor(int64(math.MaxInt64), "JPY")
	parts, err = big.Allocate([]int{math.MaxInt32, math.MaxInt32})
	verify.NoError(t, err)
	verify.True(t, sum(parts).Equal(big.Amount()))

	_, err = a.Allocate(nil)
	verify.IsError(t, err, ErrInvalidAmount)
	_, err = a.Allocate([]int{0, 0})
	verify.IsError(t, err, ErrInvalidAmount)
	_, err = a.Allocate([]int{1, -1})
	verify.IsError(t, err, ErrInvalidAmount)
}

func TestAmountDivMul(t *testing.T) {
	usd := MustNewAmount("10.00", "USD")
	r, err := usd.DivInt64(3)
	verify.NoError(t, err)
	verify.Equal(t, r.String(), "$3.33")

	// 0.03 / 2.0002 = 0.014998..., must not be double-rounded to 0.02.
	r, err = MustNewAmount("0.03", "USD").Div(Must("2.0002"))
	verify.NoError(t, err)
	verify.Equal(t, r.String(), "$0.01")

	r, err = usd.DivFloat64(0.00001)
	verify.NoError(t, err)
	verify.Equal(t, r.String(), "$1000000.00")

	m, err := usd.MulFloat64(1.23456)
	verify.NoError(t, err)
	verify.Equal(t, m.String(), "$12.35")

	_, err = usd.DivInt64(0)
	verify.IsError(t, err, ErrDivisionByZero)
}

func TestParseAmountFormats(t *testing.T) {
	tests := []struct {
		input string
		want  string
		code  string
	}{
		{"-$5.00", "-$5.00", "USD"},
		{"$-5.00", "-$5.00", "USD"},
		{"-5.00 USD", "-$5.00", "USD"},
		{"USD -5", "-$5.00", "USD"},
		{"(€100,50)", "-€100.50", "EUR"},
		{"EUR 1 234,56", "€1234.56", "EUR"},
		{"1.234.567,89 €", "€1234567.89", "EUR"},
		{"1,234,567 USD", "$1234567.00", "USD"},
		{"€ 1.234.567", "€1234567.00", "EUR"},
		{"1234,5 €", "€1234.50", "EUR"},
		{"CHF 2'500.00", "Fr2500.00", "CHF"},
		{"Fr. 10", "Fr10.00", "CHF"},
		{"C$10", "C$10.00", "CAD"},
		{"HK$10", "HK$10.00", "HKD"},
		{"R$10,50", "R$10.50", "BRL"},
		{"R 10", "R10.00", "ZAR"},
		{"Rp 10", "Rp10.00", "IDR"},
		{"10 zł", "zł10.00", "PLN"},
		{"SEK 10", "kr10.00", "SEK"},
		{"¥1,234", "¥1234", "JPY"},
		{"CNY 1,234", "¥1234.00", "CNY"},
		{"usd 5", "$5.00", "USD"},
	}
	for _, tt := range tests {
		got, err := ParseAmount(tt.input)
		if !verify.NoError(t, err) {
			continue
		}
		verify.Equal(t, got.String(), tt.want, tt.input)
		verify.Equal(t, got.Code(), tt.code, tt.input)
	}

	bad := []string{"", "$", "-", "()", "kr 10", "10 kr", "(-$5)", "--$5", "$1,2,3.4.5", "XXX 10", "abc"}
	for _, input := range bad {
		_, err := ParseAmount(input)
		verify.Error(t, err)
	}
}

func TestParseAmountRoundTrip(t *testing.T) {
	for _, code := range SupportedCurrencies() {
		for _, v := range []string{"1234.5", "-1234.5", "0"} {
			a := MustNewAmount(v, code)
			// Code formatting always round-trips.
			back, err := ParseAmount(a.Format(true, true))
			if verify.NoError(t, err) {
				verify.True(t, back.Equal(a), a.Format(true, true))
			}
			back, err = ParseAmount(a.Format(false, true))
			if verify.NoError(t, err) {
				verify.True(t, back.Equal(a), a.Format(false, true))
			}
		}
	}
	// Symbol-only formatting round-trips for unambiguous symbols.
	for _, code := range []string{"USD", "EUR", "GBP", "JPY", "CHF", "CAD", "BRL", "PLN"} {
		a := MustNewAmount("-1234.5", code)
		back, err := ParseAmount(a.String())
		if verify.NoError(t, err) {
			verify.True(t, back.Equal(a), a.String())
		}
	}
}

func TestAmountFormatWithSeparators(t *testing.T) {
	a := MustNewAmount("-1234567.891", "EUR")
	verify.Equal(t, a.FormatWithSeparators(".", ",", true, false), "-€1.234.567,89")
	verify.Equal(t, a.FormatWithSeparators(",", ".", false, true), "-1,234,567.89 EUR")
	verify.Equal(t, MustNewAmount(999, "JPY").FormatWithSeparators(",", ".", true, false), "¥999")
	verify.Equal(t, MustNewAmount(1000, "JPY").FormatWithSeparators(",", ".", true, false), "¥1,000")
	verify.Equal(t, MustNewAmount(0, "USD").FormatWithSeparators(",", ".", true, false), "$0.00")
}

func TestAmountMisc(t *testing.T) {
	codes := SupportedCurrencies()
	verify.True(t, slices.IsSorted(codes))
	verify.True(t, slices.Contains(codes, "KWD"))

	info, ok := GetCurrencyInfo("btc")
	verify.True(t, ok)
	verify.Equal(t, info.NumericCode, "")

	var zero Amount
	verify.True(t, zero.IsZero())
	verify.Equal(t, zero.Format(false, false), "0")

	type doc struct {
		Price *Amount `json:"price"`
	}
	data, err := json.Marshal(doc{Price: MustNewAmount("-12.5", "EUR")})
	verify.NoError(t, err)
	verify.Equal(t, string(data), `{"price":"-12.50 EUR"}`)
	var d doc
	verify.NoError(t, json.Unmarshal(data, &d))
	verify.Equal(t, d.Price.String(), "-€12.50")
}
