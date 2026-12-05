package tagman

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func TestErrors(t *testing.T) {
	var errs Errors
	if errs.Err() != nil {
		t.Fatal("empty Errors must be a nil error")
	}
	errs.Add(Path{Field("email")}, "required", nil, errors.New("is required"))

	// A nested value returns Errors, a FieldError or another error.
	var inner Errors
	inner.Add(Path{Field("city")}, "required", nil, errors.New("is required"))
	inner.Add(nil, "", nil, errors.New("whole"))
	errs.Nested(Path{Field("address")}, inner)
	errs.Nested(Path{Field("items"), Index(2)}, Errorf("sku", "is unknown"))
	errs.Nested(Path{Field("tags"), Key("x")}, errors.New("plain"))
	errs.Nested(nil, Errorf("end", "must be after start"))

	want := []string{"email", "address.city", "address", "items[2].sku", "tags[x]", "end"}
	if len(errs) != len(want) {
		t.Fatalf("got %d errors: %v", len(errs), errs)
	}
	for i, p := range want {
		if got := errs[i].Path.String(); got != p {
			t.Errorf("error %d: path %q, want %q", i, got, p)
		}
	}
	if inner[0].Path.String() != "city" {
		t.Error("Nested changed the errors it copied")
	}
	if got := errs.Error(); got != "email: is required; address.city: is required; address: whole; items[2].sku: is unknown; tags[x]: plain; end: must be after start" {
		t.Errorf("Error() = %q", got)
	}
	var fe *FieldError
	if err := errs.Err(); !errors.As(err, &fe) || fe.Path.String() != "email" {
		t.Errorf("errors.As: %v", fe)
	}
	if got := (&FieldError{Err: errors.New("x")}).Error(); got != "x" {
		t.Errorf("FieldError without path: %q", got)
	}
}

func TestPath(t *testing.T) {
	for _, tt := range []struct {
		path      Path
		str, ptr  string
		roundTrip bool
	}{
		{nil, "", "", true},
		{Path{Field("email")}, "email", "/email", true},
		{Path{Field("items"), Index(2), Field("sku")}, "items[2].sku", "/items/2/sku", true},
		{Path{Field("m"), Index(0), Index(1)}, "m[0][1]", "/m/0/1", true},
		{Path{Field("labels"), Key("a.b/c~d")}, "labels[a.b/c~d]", "/labels/a.b~1c~0d", true},
		{Path{Field("byID"), Key(7)}, "byID[7]", "/byID/7", false}, // a number in brackets reads as an index
		{Path{Field("labels"), Key("x]y")}, "labels[x]y]", "/labels/x]y", false},
	} {
		if got := tt.path.String(); got != tt.str {
			t.Errorf("String(%v) = %q, want %q", tt.path, got, tt.str)
		}
		if got := tt.path.Pointer(); got != tt.ptr {
			t.Errorf("Pointer(%v) = %q, want %q", tt.path, got, tt.ptr)
		}
		if got := ParsePath(tt.str); tt.roundTrip && !slices.Equal(got, tt.path) {
			t.Errorf("ParsePath(%q) = %v, want %v", tt.str, got, tt.path)
		}
	}
	a := Path{Field("a")}
	if j := a.Join(Path{Index(1)}); j.String() != "a[1]" || len(a) != 1 {
		t.Errorf("Join = %v, and a = %v", j, a)
	}
}

func TestJSON(t *testing.T) {
	var errs Errors
	errs.Add(Path{Field("items"), Index(2), Field("sku")}, "max", []string{"5"}, errors.New("must be at most 5"))
	errs.Nested(nil, errors.New("whole"))
	got, err := json.Marshal(errs)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"path":"items[2].sku","pointer":"/items/2/sku","rule":"max","params":["5"],"message":"must be at most 5"},{"path":"","pointer":"","message":"whole"}]`
	if string(got) != want {
		t.Errorf("JSON:\n%s\nwant\n%s", got, want)
	}
}

// TestNestedNil checks that a nil Errors returned as an error adds nothing.
func TestNestedNil(t *testing.T) {
	var none Errors
	var err error = none // not a nil error: a nil slice in an interface
	var errs Errors
	errs.Nested(Path{Field("x")}, err)
	if len(errs) != 0 || errs.Err() != nil {
		t.Errorf("Nested(nil Errors) = %v", errs)
	}
}
