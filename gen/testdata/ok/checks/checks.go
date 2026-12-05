// Package checks has rules of the user, used from another package.
package checks

import (
	"errors"

	"github.com/gucodero/tagman/rules"
)

// Positive is a generic rule.
//
//tagman:rule positive
func Positive[T rules.Number](v T) error {
	if v <= 0 {
		return errors.New("must be positive")
	}
	return nil
}

// Between takes two arguments.
//
//tagman:rule between
func Between(v, min, max int) error {
	if v < min || v > max {
		return errors.New("out of range")
	}
	return nil
}

// Ratio takes a float argument.
//
//tagman:rule ratio
func Ratio(v float64, max float64) error {
	if v > max {
		return errors.New("too high")
	}
	return nil
}

// Flag takes a boolean argument.
//
//tagman:rule flag
func Flag(v bool, want bool) error {
	if v != want {
		return errors.New("wrong flag")
	}
	return nil
}

// Code is overloaded by type: strings and unsigned integers.
//
//tagman:rule code
func CodeString(v string) error { return nil }

//tagman:rule code
func CodeUint[T ~uint8 | ~uint16](v T) error { return nil }

// hidden is unexported: only usable in this package.
//
//tagman:rule hidden
func hidden(v string) error { return nil }
