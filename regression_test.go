// Tideland Go BCD
//
// Copyright (C) 2025 Frank Mueller / Tideland / Germany
//
// All rights reserved. Use of this source code is governed
// by the new BSD license.

package bcd

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"tideland.dev/go/asserts/verify"
)

// withTimeout fails the test instead of hanging when fn does not return.
func withTimeout(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("operation did not finish within 5s")
	}
}

func TestRegressionRound(t *testing.T) {
	tests := []struct {
		value  string
		places int
		mode   RoundingMode
		want   string
	}{
		{"10.4", 0, RoundDown, "10"},
		{"100.5", 0, RoundHalfUp, "101"},
		{"1000.4", 0, RoundHalfEven, "1000"},
		{"0.006", 2, RoundHalfUp, "0.01"},
		{"0.0006", 2, RoundHalfUp, "0"},
		{"0.06", 0, RoundHalfUp, "0"},
		{"0.6", 0, RoundHalfUp, "1"},
		{"0.005", 2, RoundHalfEven, "0"},
		{"0.015", 2, RoundHalfEven, "0.02"},
		{"0.2500001", 1, RoundHalfEven, "0.3"},
		{"0.2500001", 1, RoundHalfDown, "0.3"},
		{"1.0001", 1, RoundUp, "1.1"},
		{"-1.0001", 1, RoundFloor, "-1.1"},
		{"-1.0001", 1, RoundCeiling, "-1"},
		{"9.99", 1, RoundHalfUp, "10"},
		{"-0.004", 2, RoundHalfUp, "0"},
		{"123", 2, RoundHalfUp, "123"},
	}
	for _, tt := range tests {
		got := Must(tt.value).Round(tt.places, tt.mode)
		verify.Equal(t, got.Normalize().String(), tt.want, tt.value)
		verify.True(t, got.Scale() <= max(tt.places, 0), tt.value)
	}
	// Rounding to zero must not leave a negative zero behind.
	verify.Equal(t, Must("-0.004").Round(2, RoundHalfUp).Cmp(Zero()), 0)
}

func TestRegressionDiv(t *testing.T) {
	tests := []struct {
		a, b  string
		scale int
		mode  RoundingMode
		want  string
	}{
		{"1000", "1000000", 1, RoundUp, "0.1"},
		{"1", "3", 2, RoundHalfUp, "0.33"},
		{"2", "3", 2, RoundHalfUp, "0.67"},
		{"1", "8", 2, RoundHalfEven, "0.12"},
		{"3", "8", 2, RoundHalfEven, "0.38"},
		{"-1", "3", 2, RoundFloor, "-0.34"},
		{"-1", "3", 2, RoundCeiling, "-0.33"},
		{"1", "7.5", 20, RoundHalfEven, "0.13333333333333333333"},
		{"123456789012345678901234567890", "12345678901", 5, RoundHalfEven, "10000000000189999992.71361"},
		{"0.0001", "0.03", 4, RoundHalfUp, "0.0033"},
		{"10.50", "3.25", 4, RoundHalfUp, "3.2308"},
	}
	for _, tt := range tests {
		withTimeout(t, func() {
			got, err := Must(tt.a).Div(Must(tt.b), tt.scale, tt.mode)
			verify.NoError(t, err)
			verify.Equal(t, got.String(), tt.want, tt.a+" / "+tt.b)
		})
	}
	_, err := Must(1).Div(Zero(), 2, RoundHalfUp)
	verify.IsError(t, err, ErrDivisionByZero)
}

func TestRegressionModDivInt(t *testing.T) {
	tests := []struct {
		a, b      string
		quot, mod string
	}{
		{"5.5", "2", "2", "1.5"},
		{"7", "2.5", "2", "2"},
		{"10.50", "3.25", "3", "0.75"},
		{"-7", "2", "-3", "-1"},
		{"7", "-2", "-3", "1"},
		{"-6", "3", "-2", "0"},
		{"-1", "3", "0", "-1"},
		{"1", "3", "0", "1"},
	}
	for _, tt := range tests {
		q, err := Must(tt.a).DivInt(Must(tt.b))
		verify.NoError(t, err)
		verify.Equal(t, q.String(), tt.quot, tt.a+" div "+tt.b)
		verify.Equal(t, q.Cmp(Must(tt.quot)), 0, tt.a+" div "+tt.b)
		m, err := Must(tt.a).Mod(Must(tt.b))
		verify.NoError(t, err)
		verify.Equal(t, m.Normalize().String(), tt.mod, tt.a+" mod "+tt.b)
		verify.Equal(t, m.Cmp(Must(tt.mod)), 0, tt.a+" mod "+tt.b)
	}
}

func TestRegressionIntegers(t *testing.T) {
	verify.Equal(t, Must(int64(math.MinInt64)).String(), "-9223372036854775808")
	verify.Equal(t, Must(uint64(math.MaxUint64)).String(), "18446744073709551615")

	tests := []struct {
		value   string
		want    int64
		wantErr bool
	}{
		{"1000000000000000000", 1e18, false},
		{"9223372036854775807", math.MaxInt64, false},
		{"-9223372036854775808", math.MinInt64, false},
		{"9223372036854775808", 0, true},
		{"-9223372036854775809", 0, true},
		{"-0.9", 0, false},
	}
	for _, tt := range tests {
		got, err := Must(tt.value).ToInt64()
		if tt.wantErr {
			verify.IsError(t, err, ErrOverflow)
		} else {
			verify.NoError(t, err)
			verify.Equal(t, got, tt.want, tt.value)
		}
	}
}

func TestRegressionNamedTypes(t *testing.T) {
	type Cents int
	type Rate float64
	type Text string
	verify.Equal(t, Must(Cents(5)).String(), "5")
	verify.Equal(t, Must(Rate(0.25)).String(), "0.25")
	verify.Equal(t, Must(Text("1.5")).String(), "1.5")
}

func TestRegressionParse(t *testing.T) {
	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{"12345678901234567891e0", "12345678901234567891", false},
		{"1.5e3", "1500", false},
		{"-1.5E-3", "-0.0015", false},
		{"123456789.123456789e-5", "1234.56789123456789", false},
		{"5.", "5", false},
		{"-0", "0", false},
		{"", "", true},
		{"-", "", true},
		{".", "", true},
		{"+-5", "", true},
		{"1e", "", true},
		{"e5", "", true},
		{"1e99999999", "", true},
		{"1 000", "", true},
	}
	for _, tt := range tests {
		got, err := New(tt.input)
		if tt.wantErr {
			verify.Error(t, err)
		} else {
			verify.NoError(t, err)
			verify.Equal(t, got.String(), tt.want, tt.input)
		}
	}
}

func TestRegressionOptions(t *testing.T) {
	verify.Equal(t, Must(1.2399, WithScale(2), WithRounding(RoundDown)).String(), "1.23")
	verify.Equal(t, Must(1.2301, WithScale(2), WithRounding(RoundUp)).String(), "1.24")
	verify.Equal(t, Must(1.5, WithScale(-1)).String(), "2")
}

func TestRegressionZeroValue(t *testing.T) {
	var z BCD
	verify.Equal(t, z.String(), "0")
	verify.True(t, z.IsZero())
	verify.Equal(t, z.Cmp(Zero()), 0)
	verify.Equal(t, Must(5).Add(&z).String(), "5")
	verify.Equal(t, Must("-0.5").Add(Must("0.5")).Cmp(Zero()), 0)
}

func TestRegressionMarshaling(t *testing.T) {
	type doc struct {
		Value *BCD `json:"value"`
	}
	data, err := json.Marshal(doc{Value: Must("-12.34")})
	verify.NoError(t, err)
	verify.Equal(t, string(data), `{"value":"-12.34"}`)

	var d doc
	verify.NoError(t, json.Unmarshal(data, &d))
	verify.Equal(t, d.Value.String(), "-12.34")

	var b BCD
	verify.NoError(t, b.Scan([]byte("1.5")))
	verify.Equal(t, b.String(), "1.5")
	verify.NoError(t, b.Scan(int64(-3)))
	verify.Equal(t, b.String(), "-3")
	v, err := Must("2.5").Value()
	verify.NoError(t, err)
	verify.Equal(t, v.(string), "2.5")
}

// randomDecimal returns a random decimal string with up to 30 integer
// and 12 fractional digits.
func randomDecimal(rng *rand.Rand) string {
	var sb strings.Builder
	if rng.IntN(2) == 0 {
		sb.WriteByte('-')
	}
	for range 1 + rng.IntN(30) {
		sb.WriteByte(byte('0' + rng.IntN(10)))
	}
	if n := rng.IntN(13); n > 0 {
		sb.WriteByte('.')
		for range n {
			sb.WriteByte(byte('0' + rng.IntN(10)))
		}
	}
	return sb.String()
}

// referenceRound rounds the exact rational x to places decimal places.
func referenceRound(x *big.Rat, places int, mode RoundingMode) *big.Rat {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	scaled := new(big.Rat).Mul(x, new(big.Rat).SetInt(scale))
	negative := scaled.Sign() < 0
	num := new(big.Int).Abs(scaled.Num())
	q, r := new(big.Int).QuoRem(num, scaled.Denom(), new(big.Int))
	twice := new(big.Int).Mul(r, big.NewInt(2))
	half := twice.Cmp(scaled.Denom())
	up := false
	if r.Sign() != 0 {
		switch mode {
		case RoundUp:
			up = true
		case RoundHalfUp:
			up = half >= 0
		case RoundHalfDown:
			up = half > 0
		case RoundHalfEven:
			up = half > 0 || (half == 0 && q.Bit(0) == 1)
		case RoundCeiling:
			up = !negative
		case RoundFloor:
			up = negative
		}
	}
	if up {
		q.Add(q, big.NewInt(1))
	}
	if negative {
		q.Neg(q)
	}
	return new(big.Rat).SetFrac(q, scale)
}

func TestDifferentialBigRat(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	rat := func(s string) *big.Rat {
		r, ok := new(big.Rat).SetString(s)
		if !ok {
			t.Fatalf("invalid rational %q", s)
		}
		return r
	}
	check := func(op string, got *BCD, want *big.Rat) {
		t.Helper()
		if rat(got.String()).Cmp(want) != 0 {
			t.Fatalf("%s: got %s, want %s", op, got, want.FloatString(20))
		}
	}
	modes := []RoundingMode{RoundDown, RoundUp, RoundHalfUp, RoundHalfDown, RoundHalfEven, RoundCeiling, RoundFloor}

	for range 3000 {
		as, bs := randomDecimal(rng), randomDecimal(rng)
		a, b := Must(as), Must(bs)
		ar, br := rat(as), rat(bs)

		check(as+" + "+bs, a.Add(b), new(big.Rat).Add(ar, br))
		check(as+" - "+bs, a.Sub(b), new(big.Rat).Sub(ar, br))
		check(as+" * "+bs, a.Mul(b), new(big.Rat).Mul(ar, br))
		verify.Equal(t, a.Cmp(b), ar.Cmp(br), as+" cmp "+bs)

		mode := modes[rng.IntN(len(modes))]
		places := rng.IntN(15)
		check(fmt.Sprintf("round(%s, %d, %d)", as, places, mode), a.Round(places, mode), referenceRound(ar, places, mode))

		if br.Sign() != 0 {
			q, err := a.Div(b, places, mode)
			verify.NoError(t, err)
			check(fmt.Sprintf("%s / %s (%d, %d)", as, bs, places, mode), q, referenceRound(new(big.Rat).Quo(ar, br), places, mode))

			m, err := a.Mod(b)
			verify.NoError(t, err)
			trunc := referenceRound(new(big.Rat).Quo(ar, br), 0, RoundDown)
			check(as+" mod "+bs, m, new(big.Rat).Sub(ar, new(big.Rat).Mul(trunc, br)))
		}
	}
}
