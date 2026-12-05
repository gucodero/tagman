// Package badrules has rules and types that tagman rejects before looking
// at the tags.
package badrules

import "errors"

//tagman:rule noparams
func NoParams() error { return nil }

//tagman:rule noerror
func NoError(v string) bool { return v != "" }

//tagman:rule badparam
func BadParam(v string, list []string) error { return nil }

//tagman:rule Bad-Name
func BadName(v string) error { return nil }

//tagman:rule dive
func Dive(v string) error { return nil }

//tagman:rule two words
func TwoWords(v string) error { return nil }

//tagman:rule email
func MyEmail(v string) error { return nil }

type T struct{}

//tagman:rule method
func (T) Method(v string) error { return nil }

//tagman:rule detached

// Declared writes Validate by hand and has tags.
type Declared struct {
	A string `validate:"required"`
}

func (d Declared) Validate() error { return nil }

// BadHook has a validate method that Validate cannot call.
type BadHook struct {
	A string `validate:"required"`
}

func (b BadHook) validate() bool { return true }

// Generic has tags but type parameters.
type Generic[T any] struct {
	V T `validate:"required"`
}

var _ = errors.New

// Unbound cannot be used: no field determines U.
//
//tagman:rule unbound
func Unbound[T any, U any](v T) error { return nil }

// HasField has a field named like the generated method.
type HasField struct {
	Validate string `validate:"required"`
}
