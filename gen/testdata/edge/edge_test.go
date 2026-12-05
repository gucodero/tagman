package edge

import (
	"errors"
	"slices"
	"testing"

	"github.com/gucodero/tagman"
)

type failing struct{}

func (failing) Validate() error { return errors.New("fails") }

// paths returns path and rule of each error of err.
func paths(t *testing.T, err error) []string {
	t.Helper()
	var errs tagman.Errors
	if err != nil && !errors.As(err, &errs) {
		t.Fatalf("not tagman.Errors: %v", err)
	}
	var out []string
	for _, e := range errs {
		out = append(out, e.Path.String()+" "+e.Rule)
	}
	return out
}

func TestEdge(t *testing.T) {
	name, five, four := "Ana", 5, 4
	ok := Edge{Base: Base{ID: "1"}, Name: &name, Level: &five}
	for _, tt := range []struct {
		desc string
		e    Edge
		want []string
	}{
		{"valid", ok, nil},
		{"nil pointers: min is skipped, required still runs", Edge{Base: Base{ID: "1"}}, []string{"name required"}},
		{"validate of the embedded struct runs once", Edge{Base: Base{ID: "x"}, Name: &name}, []string{" "}},
		{"eq on a pointer applies to the value", Edge{Base: Base{ID: "1"}, Name: &name, Level: &four}, []string{"level eq"}},
		{"rule named v", Edge{Base: Base{ID: "1"}, Name: &name, Code: "bad"}, []string{"code v"}},
		{"named slice: elements, then its Validate", Edge{Base: Base{ID: "1"}, Name: &name, Items: Items{{SKU: "a"}, {SKU: "a"}, {}}}, []string{"items[2].sku required", "items "}},
		{"pointer to slice", Edge{Base: Base{ID: "1"}, Name: &name, Ptr: &[]Item{{}}}, []string{"ptr[0].sku required"}},
		{"pointer to map", Edge{Base: Base{ID: "1"}, Name: &name, PMap: &map[string]Item{"k": {}}}, []string{"pmap[k].sku required"}},
		{"interface", Edge{Base: Base{ID: "1"}, Name: &name, Check: failing{}}, []string{"check "}},
	} {
		if got := paths(t, tt.e.Validate()); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.desc, got, tt.want)
		}
	}
}
