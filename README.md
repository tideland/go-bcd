# BCD - Binary Coded Decimal Package for Go

[![GitHub release](https://img.shields.io/github/release/tideland/go-bcd.svg)](https://github.com/tideland/go-bcd)
[![GitHub license](https://img.shields.io/badge/license-New%20BSD-blue.svg)](https://raw.githubusercontent.com/tideland/go-bcd/master/LICENSE)
[![Go Module](https://img.shields.io/github/go-mod/go-version/tideland/go-bcd)](https://github.com/tideland/go-bcd/blob/master/go.mod)
[![GoDoc](https://godoc.org/tideland.dev/go/bcd?status.svg)](https://pkg.go.dev/mod/tideland.dev/go/bcd?tab=packages)
![Workflow](https://github.com/tideland/go-bcd/actions/workflows/build.yml/badge.svg)
[![Go Report Card](https://goreportcard.com/badge/github.com/tideland/go-bcd)](https://goreportcard.com/report/tideland.dev/go/bcd)

Package `bcd` provides a Binary Coded Decimal (BCD) implementation for precise decimal arithmetic in Go. It's particularly useful for financial and currency calculations where floating-point errors are unacceptable.

## Features

- **Exact Decimal Arithmetic**: No floating-point rounding errors
- **Generic API**: Single function handles all numeric types with compile-time safety
- **Currency Support**: Built-in support for ISO 4217 currency codes
- **Multiple Rounding Modes**: Including banker's rounding (round half to even)
- **Arbitrary Precision**: Handle very large and very small numbers
- **Currency Allocation**: Split amounts without losing pennies
- **International Format Parsing**: Parse various currency formats (e.g., $1,234.56 or €1.234,56)

## Installation

```bash
go get tideland.dev/go/bcd
```

**Note**: This package requires Go 1.24 or later.

## Quick Start

### Basic BCD Arithmetic

```go
package main

import (
    "fmt"
    "tideland.dev/go/bcd"
)

func main() {
    // Create BCD numbers from any numeric type
    a, _ := bcd.New("123.45")  // from string
    b, _ := bcd.New(67.89)     // from float64
    c, _ := bcd.New(100)       // from int

    // Perform exact arithmetic
    sum := a.Add(b)
    product := a.Mul(b)
    quotient, _ := a.Div(b, 4, bcd.RoundHalfUp)

    fmt.Println("Sum:", sum)         // Sum: 191.34
    fmt.Println("Product:", product)  // Product: 8381.0205
}
```

### Amount Handling

```go
// Create currency amounts from any numeric type
price, _ := bcd.NewAmount("19.99", "USD")  // from string
tax, _ := bcd.NewAmount(1.60, "USD")       // from float
shipping := bcd.MustNewAmount(5, "USD")    // from int

// Calculate total
subtotal, _ := price.Add(tax)
total, _ := subtotal.Add(shipping)
fmt.Println("Total:", total)  // Total: $26.59

// Parse formatted currency strings
amount, _ := bcd.ParseAmount("$1,234.56")
fmt.Println(amount)  // $1234.56
```

## Why Use BCD?

### The Floating-Point Problem

```go
// With float64
fmt.Println(0.1 + 0.2)  // 0.30000000000000004

// With BCD
a, _ := bcd.New("0.1")
b, _ := bcd.New("0.2")
fmt.Println(a.Add(b))  // 0.3
```

### Perfect for Money

```go
// Split $100 among 3 people - works with any numeric type
bill := bcd.MustNewAmount(100, "USD")  // from int
shares, _ := bill.Split(3)

// Results:
// Person 1: $33.34
// Person 2: $33.33
// Person 3: $33.33
// Total: $100.00 (no pennies lost!)
```

## Core Types

### BCD

The `BCD` type represents a decimal number using binary coded decimal encoding:

- `New[T Numeric](value T, opts ...Option) (*BCD, error)` - Create from any numeric type
- `Must[T Numeric](value T, opts ...Option) *BCD` - Create and panic on error
- `Zero() *BCD` - Create zero value
- Options: `WithScale(int)`, `WithRounding(RoundingMode)` for float conversions
- Named types like `type Cents int` are accepted, strings are parsed exactly
  (also in scientific notation like `"1.5e-3"`), floats start from their
  shortest exact representation
- `*BCD` implements `encoding.TextMarshaler`/`TextUnmarshaler` (JSON as
  decimal string) and `sql.Scanner`/`driver.Valuer`

### Amount

The `Amount` type wraps BCD with currency-specific features:

- `NewAmount[T any](value T, code string, opts ...Option) (*Amount, error)` - Create from any numeric type, string, or `*BCD`
- `NewAmountMinor[T IntegerType](minorUnits T, code string) (*Amount, error)` - Create from minor units (cents)
- `MustNewAmount[T any](value T, code string, opts ...Option) *Amount` - Create and panic on error
- `ParseAmount(string) (*Amount, error)` - Parse formatted currency string
- `Format(includeSymbol, includeCode bool)` and
  `FormatWithSeparators(thousandsSep, decimalSep string, includeSymbol, includeCode bool)`
- `*Amount` implements `encoding.TextMarshaler`/`TextUnmarshaler` using the
  format `"-1234.50 USD"`

## Arithmetic Operations

### BCD Operations

```go
a.Add(b)                    // Addition
a.Sub(b)                    // Subtraction
a.Mul(b)                    // Multiplication
a.Div(b, scale, rounding)   // Division with scale and rounding
a.DivInt(b)                 // Integer quotient, truncated towards zero
a.Mod(b)                    // Remainder with the sign of a (like Go's %)
a.Abs()                     // Absolute value
a.Neg()                     // Negation
```

### Currency Operations

```go
curr1.Add(curr2)            // Add (same currency only)
curr1.Sub(curr2)            // Subtract (same currency only)
curr.Mul(factor)            // Multiply by BCD
curr.MulInt64(n)            // Multiply by integer
curr.Div(divisor)           // Divide by BCD
curr.DivInt64(n)            // Divide by integer
curr.Allocate(ratios)       // Distribute by ratios (largest remainder method)
curr.Split(n)               // Distribute evenly
```

## Rounding Modes

The package supports multiple rounding modes:

- `RoundDown` - Round towards zero (truncate)
- `RoundUp` - Round away from zero
- `RoundHalfUp` - Round to nearest, ties away from zero
- `RoundHalfDown` - Round to nearest, ties towards zero
- `RoundHalfEven` - Round to nearest, ties to even (banker's rounding)
- `RoundCeiling` - Round towards positive infinity
- `RoundFloor` - Round towards negative infinity

```go
value := bcd.Must("1.2350")  // Use Must for known-good values
rounded := value.Round(2, bcd.RoundHalfEven)  // 1.24

// Or with float input and options
value2, _ := bcd.New(1.2350, bcd.WithScale(4))
rounded2 := value2.Round(2, bcd.RoundHalfEven)  // 1.24
```

## Amount Allocation

Distribute amounts without losing pennies:

```go
// Split evenly - using generic API
total := bcd.MustNewAmount(100, "USD")  // from int
parts, _ := total.Split(3)
// Results: $33.34, $33.33, $33.33

// Allocate by ratios
rent := bcd.MustNewAmount(2000.00, "USD")  // from float
shares, _ := rent.Allocate([]int{1, 2, 2})  // 1:2:2 ratio
// Results: $400.00, $800.00, $800.00
```

## Supported Currencies

The package includes built-in support for major world currencies:

- Fiat: USD, EUR, GBP, JPY, CHF, CAD, AUD, CNY, and many more
- Three decimal places: KWD, BHD
- Crypto: BTC, ETH (with 8 decimal places, no ISO numeric code)
- Precious metals: XAU (gold), XAG (silver), XPT (platinum), XPD (palladium)

Each currency has the correct number of decimal places (e.g., 2 for USD, 0 for JPY).

## Format Parsing

Parse various international currency formats:

```go
amounts := []string{
    "$1,234.56",      // US format
    "€1.234,56",      // European format
    "CHF 2'500.00",   // Swiss format
    "($50.00)",       // Negative (accounting)
    "-$50.00",        // Negative
    "1.234,56 €",     // Symbol after the number
    "SEK 1 234,56",   // ISO code, space as thousands separator
    "¥1,234",         // Japanese (no decimals)
}

for _, s := range amounts {
    curr, _ := bcd.ParseAmount(s)
    fmt.Println(curr)
}

// Parsing rules:
// - ISO codes (case-insensitive) or symbols before or after the number.
// - "$" means USD and "¥" means JPY; "kr" is ambiguous and rejected,
//   use the ISO code (SEK, NOK, DKK) instead.
// - If both "." and "," occur, the last one is the decimal separator.
// - Several occurrences of only one of them are thousands separators.
// - A single "," followed by exactly three digits is a thousands
//   separator, otherwise a decimal one; a single "." is always decimal.
// - Spaces, apostrophes, and underscores are thousands separators.

// You can also create amounts directly with the generic API
usd := bcd.MustNewAmount(1234.56, "USD")
eur := bcd.MustNewAmount("1234.56", "EUR")
jpy := bcd.MustNewAmount(1234, "JPY")
```

## Error Handling

The package defines several error types:

- `ErrDivisionByZero` - Division by zero attempted
- `ErrInvalidFormat` - Invalid decimal string format
- `ErrOverflow` - Value doesn't fit (e.g. `ToInt64`, `ToMinorUnits`) or exponent out of range
- `ErrUnknownCurrency` - Unknown currency code
- `ErrCurrencyMismatch` - Operation on different currencies
- `ErrInvalidAmount` - Invalid amount, ratio, or unparsable amount string

## Performance Considerations

BCD arithmetic is slower than native floating-point operations but provides exact decimal arithmetic. Use BCD when:

- Accuracy is more important than speed
- Working with money or financial calculations
- Decimal precision must be maintained
- Rounding behavior must be predictable

## Generic API Examples

The generic API provides a clean, type-safe interface:

```go
// Create from any numeric type
a := bcd.Must("123.45")           // string
b := bcd.Must(123)                // int
c := bcd.Must(123.45)             // float64
d := bcd.Must(int32(123))         // int32
e := bcd.Must(uint64(123))        // uint64

// Type safety at compile time
// bcd.Must(complex(1, 2))        // Compile error!

// Currency with type inference
price1 := bcd.MustNewAmount("19.99", "USD")
price2 := bcd.MustNewAmount(19.99, "USD")
price3 := bcd.MustNewAmount(1999, "JPY")  // No decimals for JPY

// Minor units (cents) with any integer type
cents := bcd.MustNewAmountMinor(1999, "USD")  // $19.99
pence := bcd.MustNewAmountMinor(uint32(1999), "GBP")  // £19.99
```

See the [examples_test.go](examples_test.go) file for comprehensive examples including:

- Generic API usage patterns
- Basic arithmetic operations
- Currency calculations
- Invoice generation
- International pricing
- Allocation and splitting
- Various rounding modes

## License

This project is licensed under the BSD License - see the [LICENSE](LICENSE) file for details.

## Contributors

- Frank Mueller (https://github.com/themue / https://github.com/tideland / https://themue.dev)