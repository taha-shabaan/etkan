package money

import (
	"errors"
	"fmt"
)

// Money represents a monetary amount in the smallest currency unit (e.g. cents/piasters).
// Single currency per tenant -- no FX in MVP.
type Money struct {
	amount       int64
	currencyCode string
}

// New creates a new Money value with the given amount and currency code.
func New(amount int64, currencyCode string) (Money, error) {
	if currencyCode == "" {
		return Money{}, errors.New("currency code is required")
	}
	return Money{amount: amount, currencyCode: currencyCode}, nil
}

// MustNew creates a new Money value and panics if the currency code is invalid.
func MustNew(amount int64, currencyCode string) Money {
	m, err := New(amount, currencyCode)
	if err != nil {
		panic(err)
	}
	return m
}

// Zero returns a Money value with zero amount for the given currency.
func Zero(currencyCode string) Money {
	return Money{amount: 0, currencyCode: currencyCode}
}

// Amount returns the monetary amount in the smallest currency unit.
func (m Money) Amount() int64 { return m.amount }

// CurrencyCode returns the ISO currency code.
func (m Money) CurrencyCode() string { return m.currencyCode }

// IsZero returns true if the amount is zero.
func (m Money) IsZero() bool { return m.amount == 0 }

// IsPositive returns true if the amount is greater than zero.
func (m Money) IsPositive() bool { return m.amount > 0 }

// IsNegative returns true if the amount is less than zero.
func (m Money) IsNegative() bool { return m.amount < 0 }

// Add returns the sum of two Money values (must be same currency).
func (m Money) Add(other Money) (Money, error) {
	if err := m.ensureSameCurrency(other); err != nil {
		return Money{}, err
	}
	return Money{amount: m.amount + other.amount, currencyCode: m.currencyCode}, nil
}

// Sub returns the difference between two Money values (must be same currency).
func (m Money) Sub(other Money) (Money, error) {
	if err := m.ensureSameCurrency(other); err != nil {
		return Money{}, err
	}
	return Money{amount: m.amount - other.amount, currencyCode: m.currencyCode}, nil
}

// Mul returns a new Money value multiplied by the given factor.
func (m Money) Mul(factor int64) Money {
	return Money{amount: m.amount * factor, currencyCode: m.currencyCode}
}

// Negate returns a new Money value with the opposite sign.
func (m Money) Negate() Money {
	return Money{amount: -m.amount, currencyCode: m.currencyCode}
}

// Equals returns true if two Money values have the same amount and currency.
func (m Money) Equals(other Money) bool {
	return m.amount == other.amount && m.currencyCode == other.currencyCode
}

// GreaterThan returns true if this Money value is greater than the other (must be same currency).
func (m Money) GreaterThan(other Money) (bool, error) {
	if err := m.ensureSameCurrency(other); err != nil {
		return false, err
	}
	return m.amount > other.amount, nil
}

// LessThan returns true if this Money value is less than the other (must be same currency).
func (m Money) LessThan(other Money) (bool, error) {
	if err := m.ensureSameCurrency(other); err != nil {
		return false, err
	}
	return m.amount < other.amount, nil
}

// GreaterThanOrEqual returns true if this Money value is greater than or equal to the other.
func (m Money) GreaterThanOrEqual(other Money) (bool, error) {
	if err := m.ensureSameCurrency(other); err != nil {
		return false, err
	}
	return m.amount >= other.amount, nil
}

// LessThanOrEqual returns true if this Money value is less than or equal to the other.
func (m Money) LessThanOrEqual(other Money) (bool, error) {
	if err := m.ensureSameCurrency(other); err != nil {
		return false, err
	}
	return m.amount <= other.amount, nil
}

// String returns a human-readable representation (e.g. "1050 EGP" for 10.50 EGP in minor units).
func (m Money) String() string {
	return fmt.Sprintf("%d %s", m.amount, m.currencyCode)
}

func (m Money) ensureSameCurrency(other Money) error {
	if m.currencyCode != other.currencyCode {
		return fmt.Errorf("currency mismatch: %s vs %s", m.currencyCode, other.currencyCode)
	}
	return nil
}
