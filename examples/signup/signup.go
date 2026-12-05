// Package signup is an example of tagman: the body of a sign-up request,
// validated by tags, a rule of its own (cuit) and a method validate for the
// rules between fields.
//
// Regenerate tagman_gen.go with:
//
//	go generate ./examples/signup
package signup

//go:generate go run github.com/gucodero/tagman/cmd/tagman

import (
	"errors"
	"time"

	"github.com/gucodero/tagman"
)

// Plan is a named string type: rules accept it like a string.
type Plan string

// SignUp is the body of the request.
type SignUp struct {
	Email    string    `json:"email"     validate:"required,email"`
	Name     string    `json:"name"      validate:"required,min=2,max=80"`
	Age      int       `json:"age"       validate:"gte=18,lte=120"`
	TaxID    string    `json:"tax_id"    validate:"required,cuit"`
	Plan     Plan      `json:"plan"      validate:"oneof=free pro 'pro plus'"`
	Website  *string   `json:"website"   validate:"omitempty,url"`
	Tags     []string  `json:"tags"      validate:"max=5,dive,required,lowercase"`
	Address  Address   `json:"address"`
	Contacts []Contact `json:"contacts"  validate:"min=1"`
	Trial    Trial     `json:"trial"`
	internal int       // no tag and nothing to validate: ignored
}

// Address is validated wherever it is held.
type Address struct {
	Street string `json:"street" validate:"required"`
	City   string `json:"city"   validate:"required"`
}

// Contact is validated for each element of SignUp.Contacts.
type Contact struct {
	Phone string `json:"phone" validate:"required,numeric,len=10"`
}

// Trial has no tags, only a rule between its fields.
type Trial struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func (t Trial) validate() error {
	if !t.End.IsZero() && !t.End.After(t.Start) {
		return tagman.Errorf("end", "must be after start")
	}
	return nil
}

// CUIT is a rule of this package: an Argentine tax ID, 11 digits with a
// check digit.
//
//tagman:rule cuit
func CUIT(v string) error {
	if len(v) != 11 {
		return errors.New("must have 11 digits")
	}
	weights := []int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i, c := range v {
		if c < '0' || c > '9' {
			return errors.New("must have only digits")
		}
		if i < 10 {
			sum += int(c-'0') * weights[i]
		}
	}
	check := 11 - sum%11
	switch check {
	case 11:
		check = 0
	case 10:
		check = 9
	}
	if int(v[10]-'0') != check {
		return errors.New("has a wrong check digit")
	}
	return nil
}
