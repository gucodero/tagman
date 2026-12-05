// Package dto has struct types with validate tags.
package dto

import (
	"errors"

	"github.com/gucodero/tagman/internal/generator/testdata/ok/checks"
	"github.com/gucodero/tagman/internal/generator/testdata/ok/external"
)

type Status string

type Item struct {
	SKU   string         `json:"sku" validate:"required,len=8"`
	Qty   int            `json:"qty" validate:"positive"`
	Price external.Money `json:"price"`
}

// Base is embedded: its fields are paths of the outer value.
type Base struct {
	ID string `json:"id" validate:"required,uuid"`
}

// Order uses rules of every kind.
type Order struct {
	Base
	Status   Status            `json:"status"   validate:"oneof=new paid"`
	Items    []Item            `json:"items"    validate:"required,max=50"`
	ByID     map[string]*Item  `json:"by_id"`
	Matrix   [][]int           `json:"matrix"   validate:"dive,min=1,dive,between=1 9"`
	Labels   map[string]string `json:"labels"   validate:"dive,omitempty,max=20"`
	Ratio    float64           `json:"ratio"    validate:"ratio=0.5"`
	Whole    float32           `json:"whole"    validate:"gte=1"`
	Paid     bool              `json:"paid"     validate:"flag=true"`
	Code     uint8             `json:"code"     validate:"code"`
	Name     *string           `json:"name"     validate:"required,min=2"`
	Note     *string           `json:"note"     validate:"omitempty,max=140"`
	Parent   *Order            `json:"parent"`
	Fixed    [2]Item           `json:"fixed"`
	Total    external.Money    `json:"total"`
	Plain    external.Plain    `json:"plain"`
	Skipped  Item              `json:"skipped"  validate:"-"`
	NoJSON   string            `json:"-"        validate:"required"`
	Ref      string            `validate:"code"`
	internal string
}

// validate checks rules between fields.
func (o *Order) validate() error {
	if o.Paid && len(o.Items) == 0 {
		return errors.New("a paid order has items")
	}
	return nil
}

// Wrapper has no tags: it gets Validate because it holds an Order.
type Wrapper struct {
	Order *Order
	Many  map[int][]Order
}

// Unrelated has nothing to validate: no Validate.
type Unrelated struct {
	Plain external.Plain
}

// uses checks so that the import is used.
var _ = checks.Between
