// Package external has a type with a Validate method written by hand.
package external

import "errors"

type Money struct{ Cents int64 }

func (m Money) Validate() error {
	if m.Cents < 0 {
		return errors.New("negative")
	}
	return nil
}

// Plain has nothing to validate.
type Plain struct{ X int }
