// Package edge has the cases that the first version of tagman got wrong.
package edge

import "errors"

// v is a rule named like the receiver of generated methods.
//
//tagman:rule v
func v(s string) error {
	if s == "bad" {
		return errors.New("is bad")
	}
	return nil
}

// e0 is named like a loop variable.
//
//tagman:rule e0
func e0(s string) error { return nil }

type Item struct {
	SKU string `json:"sku" validate:"required"`
}

// Items validates its elements and then checks them together.
type Items []Item

func (items Items) Validate() error {
	seen := make(map[string]bool)
	for _, it := range items {
		if it.SKU != "" && seen[it.SKU] {
			return errors.New("has a duplicate sku")
		}
		seen[it.SKU] = true
	}
	return nil
}

// Base has a validate method; Edge, which embeds it, calls it once.
type Base struct {
	ID string `json:"id" validate:"required"`
}

func (b Base) validate() error {
	if b.ID == "x" {
		return errors.New("base hook")
	}
	return nil
}

type Checker interface{ Validate() error }

type Edge struct {
	Base
	Name  *string          `json:"name"  validate:"min=2,required"`
	Level *int             `json:"level" validate:"eq=5"`
	Code  string           `json:"code"  validate:"v,e0"`
	Items Items            `json:"items"`
	Ptr   *[]Item          `json:"ptr"`
	PMap  *map[string]Item `json:"pmap"`
	Check Checker          `json:"check"`
	Ratio float32          `json:"ratio" validate:"lte=1e10"`
}
