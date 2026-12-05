// Package badtags has tags that tagman rejects.
package badtags

import "errors"

//tagman:rule twice
func TwiceString(v string) error { return nil }

//tagman:rule twice
func TwiceAny[S ~string](v S) error { return nil }

//tagman:rule level
func Level(v int, name string, strict bool) error { return nil }

type Inner struct{ X int }

type Tags struct {
	Unknown  string         `validate:"requird"`
	Mismatch int            `validate:"email"`
	Ambig    string         `validate:"twice"`
	Count    string         `validate:"min"`
	Few      int            `validate:"level=1 x"`
	NotInt   int            `validate:"level=1 x yes,min=abc"`
	Overflow int8           `validate:"min=300"`
	Empty    string         `validate:""`
	Spaces   string         `validate:"required, email"`
	Omit     string         `validate:"required,omitempty"`
	Quote    string         `validate:"oneof='a b"`
	DiveEnd  []string       `validate:"dive"`
	DiveNo   string         `validate:"dive,required"`
	OmitSt   Inner          `validate:"omitempty"`
	Skip     string         `validate:"required,-"`
	NoArgs   string         `validate:"max="`
	MapElem  map[string]int `validate:"dive,email"`
	Inf      float64        `validate:"lte=1e400"`
	Tiny     float64        `validate:"gte=1e-400"`
	Big      int            `validate:"max=3000000000"`
	BigU     uint           `validate:"max=5000000000"`
}

var _ = errors.New
