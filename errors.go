// Package tagman is the runtime of the code that tagman generates: the
// errors that Validate methods return.
//
// tagman generates, for each struct type with validate tags, a method
//
//	func (v T) Validate() error
//
// that runs the rules of its tags, validates the structs it holds, calls the
// method validate of T if it has one, and returns nil or an Errors with one
// FieldError per field that failed. See the README of the repository for the
// tags and the rules.
package tagman

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// FieldError is a rule that a field did not pass.
type FieldError struct {
	// Path names the field as JSON does, from the validated value:
	// "email", "address.city", "items[2].sku". It is empty for an error of
	// the whole value, from its validate method.
	Path string
	// Rule is the name of the rule, such as "min", and Params its arguments
	// in the tag, such as ["3"]. Rule is empty for an error of a validate
	// method.
	Rule   string
	Params []string
	// Err is the error of the rule.
	Err error
}

func (e *FieldError) Error() string {
	if e.Path == "" {
		return e.Err.Error()
	}
	return e.Path + ": " + e.Err.Error()
}

func (e *FieldError) Unwrap() error { return e.Err }

// Errorf returns a FieldError for the field at path, for the validate method
// of a struct, which checks rules that involve several fields:
//
//	func (b Booking) validate() error {
//		if !b.End.After(b.Start) {
//			return tagman.Errorf("end", "must be after start")
//		}
//		return nil
//	}
//
// To report several fields, return an Errors.
func Errorf(path, format string, args ...any) *FieldError {
	return &FieldError{Path: path, Err: fmt.Errorf(format, args...)}
}

// Errors are the fields of a value that did not pass validation, in the
// order of the fields. A Validate method never returns an empty Errors: it
// returns nil.
type Errors []*FieldError

func (e Errors) Error() string {
	msgs := make([]string, len(e))
	for i, fe := range e {
		msgs[i] = fe.Error()
	}
	return strings.Join(msgs, "; ")
}

// Unwrap returns the error of each field, for errors.Is and errors.As.
func (e Errors) Unwrap() []error {
	out := make([]error, len(e))
	for i, fe := range e {
		out[i] = fe
	}
	return out
}

// The methods and functions below are for generated code.

// Add records that the field at path did not pass rule.
func (e *Errors) Add(path, rule string, params []string, err error) {
	*e = append(*e, &FieldError{Path: path, Rule: rule, Params: params, Err: err})
}

// Nested records err, returned by the Validate or validate method of the
// value at path, prefixing path to the paths of its fields.
func (e *Errors) Nested(path string, err error) {
	var list Errors
	var one *FieldError
	switch {
	case errors.As(err, &list):
		// A nil Errors returned as an error, as validate may do when nothing
		// failed, adds nothing.
		for _, fe := range list {
			*e = append(*e, prefixed(path, fe))
		}
	case errors.As(err, &one) && one != nil:
		*e = append(*e, prefixed(path, one))
	default:
		*e = append(*e, &FieldError{Path: path, Err: err})
	}
}

func prefixed(path string, fe *FieldError) *FieldError {
	if path == "" {
		return fe
	}
	c := *fe
	c.Path = Join(path, fe.Path)
	return &c
}

// Join joins the path of a value and the path of something in it.
func Join(path, sub string) string {
	switch {
	case path == "":
		return sub
	case sub == "":
		return path
	case sub[0] == '[':
		return path + sub
	}
	return path + "." + sub
}

// Err returns e, or nil if it is empty.
func (e Errors) Err() error {
	if len(e) == 0 {
		return nil
	}
	return e
}

// Index is the path of the element i of the slice or array at path.
func Index(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

// Key is the path of the value at key k of the map at path.
func Key[K comparable](path string, k K) string { return fmt.Sprintf("%s[%v]", path, k) }
