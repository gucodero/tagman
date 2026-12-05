package signup

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/gucodero/tagman"
)

func valid() SignUp {
	site := "https://ana.dev"
	return SignUp{
		Email:    "ana@example.com",
		Name:     "Ana",
		Age:      30,
		TaxID:    "20123456786",
		Plan:     "pro plus",
		Website:  &site,
		Tags:     []string{"go", "api"},
		Address:  Address{Street: "Av. Siempre Viva 742", City: "Springfield"},
		Contacts: []Contact{{Phone: "1123456789"}},
		Trial:    Trial{Start: time.Now(), End: time.Now().Add(time.Hour)},
	}
}

func TestValid(t *testing.T) {
	if err := valid().Validate(); err != nil {
		t.Fatalf("Validate = %v", err)
	}
	s := valid()
	s.Website, s.Plan = nil, "free" // omitempty on a nil pointer
	if err := s.Validate(); err != nil {
		t.Fatalf("Validate = %v", err)
	}
}

func TestErrors(t *testing.T) {
	bad := "not a url"
	s := valid()
	s.Email = "ana"
	s.Name = ""
	s.Age = 12
	s.TaxID = "20123456780"
	s.Plan = "gold"
	s.Website = &bad
	s.Tags = []string{"go", "", "API"}
	s.Address.City = ""
	s.Contacts = []Contact{{Phone: "1123456789"}, {Phone: "12ab"}}
	s.Trial.End = s.Trial.Start.Add(-time.Hour)

	err := s.Validate()
	var errs tagman.Errors
	if !errors.As(err, &errs) {
		t.Fatalf("Validate = %v, want tagman.Errors", err)
	}
	type got struct{ path, rule, msg string }
	var list []got
	for _, fe := range errs {
		list = append(list, got{fe.Path.String(), fe.Rule, fe.Err.Error()})
	}
	want := []got{
		{"email", "email", "must be a valid email address"},
		{"name", "required", "is required"},
		{"age", "gte", "must be greater than or equal to 18"},
		{"tax_id", "cuit", "has a wrong check digit"},
		{"plan", "oneof", "must be one of: free, pro, pro plus"},
		{"website", "url", "must be a valid URL"},
		{"tags[1]", "required", "is required"},
		{"tags[2]", "lowercase", "must be lower case"},
		{"address.city", "required", "is required"},
		{"contacts[1].phone", "numeric", "must be a number"},
		{"trial.end", "", "must be after start"},
	}
	if !slices.Equal(list, want) {
		t.Errorf("errors:\n%v\nwant\n%v", list, want)
	}
	if errs[4].Params[2] != "pro plus" {
		t.Errorf("params of oneof: %q", errs[4].Params)
	}
}

// TestAllocations checks that the generated code allocates nothing for a
// valid value: the only allocation is that of the rule url, which parses
// the URL with net/url.
func TestAllocations(t *testing.T) {
	s := valid()
	if n := testing.AllocsPerRun(100, func() { _ = s.Validate() }); n != 1 {
		t.Errorf("Validate of a valid value allocates %v times, want 1 (rule url)", n)
	}
}
