package dto

import (
	"errors"
	"slices"
	"testing"

	"github.com/gucodero/tagman"
	"github.com/gucodero/tagman/gen/testdata/ok/external"
)

// This test runs from generator_test with the generated file overlaid.
func TestPaths(t *testing.T) {
	name, long := "Ana", string(make([]byte, 141))
	o := Order{
		Status: "new",
		Items:  []Item{{SKU: "ABCDEFGH", Qty: 1}, {SKU: "short", Qty: 0, Price: external.Money{Cents: -1}}},
		ByID:   map[string]*Item{"a": {SKU: "ABCDEFGH", Qty: 1}, "nil": nil},
		Matrix: [][]int{{1, 10}, {}},
		Labels: map[string]string{"k": "", "x": "a label longer than twenty"},
		Ratio:  0.4,
		Whole:  1,
		Paid:   true,
		Name:   &name,
		Note:   &long,
		Parent: &Order{},
		NoJSON: "x",
	}
	var errs tagman.Errors
	if !errors.As(o.Validate(), &errs) {
		t.Fatal("want tagman.Errors")
	}
	var paths []string
	for _, e := range errs {
		paths = append(paths, e.Path.String()+" "+e.Rule)
	}
	want := []string{
		"id required",
		"items[1].sku len",
		"items[1].qty positive",
		"items[1].price ",
		"matrix[0][1] between",
		"matrix[1] min",
		"labels[x] max",
		"note max",
		"parent.id required",
		"parent.status oneof",
		"parent.items required",
		"parent.whole gte",
		"parent.paid flag",
		"parent.name required",
		"parent.fixed[0].sku required",
		"parent.fixed[0].qty positive",
		"parent.fixed[1].sku required",
		"parent.fixed[1].qty positive",
		"parent.NoJSON required",
		"fixed[0].sku required",
		"fixed[0].qty positive",
		"fixed[1].sku required",
		"fixed[1].qty positive",
	}
	if !slices.Equal(paths, want) {
		t.Errorf("paths:\n%q\nwant\n%q", paths, want)
	}

	w := Wrapper{Many: map[int][]Order{7: {{}}}}
	if err := w.Validate(); err == nil || !errors.As(err, &errs) || errs[0].Path.String() != "Many[7][0].id" {
		t.Errorf("Wrapper: %v", err)
	}
	if err := (Wrapper{}).Validate(); err != nil {
		t.Errorf("empty Wrapper: %v", err)
	}
}
