package tagman

import (
	"errors"
	"testing"
)

func TestErrors(t *testing.T) {
	var errs Errors
	if errs.Err() != nil {
		t.Fatal("empty Errors must be a nil error")
	}
	errs.Add("email", "required", nil, errors.New("is required"))

	// A nested value returns Errors, a FieldError or another error.
	var inner Errors
	inner.Add("city", "required", nil, errors.New("is required"))
	inner.Add("", "", nil, errors.New("whole"))
	errs.Nested("address", inner)
	errs.Nested(Index("items", 2), Errorf("sku", "is unknown"))
	errs.Nested(Key("tags", "x"), errors.New("plain"))
	errs.Nested("", Errorf("end", "must be after start"))

	want := []string{"email", "address.city", "address", "items[2].sku", "tags[x]", "end"}
	if len(errs) != len(want) {
		t.Fatalf("got %d errors: %v", len(errs), errs)
	}
	for i, p := range want {
		if errs[i].Path != p {
			t.Errorf("error %d: path %q, want %q", i, errs[i].Path, p)
		}
	}
	if inner[0].Path != "city" {
		t.Error("Nested changed the errors it copied")
	}
	if got := errs.Error(); got != "email: is required; address.city: is required; address: whole; items[2].sku: is unknown; tags[x]: plain; end: must be after start" {
		t.Errorf("Error() = %q", got)
	}
	var fe *FieldError
	if err := errs.Err(); !errors.As(err, &fe) || fe.Path != "email" {
		t.Errorf("errors.As: %v", fe)
	}
	if got := (&FieldError{Err: errors.New("x")}).Error(); got != "x" {
		t.Errorf("FieldError without path: %q", got)
	}
}

func TestJoin(t *testing.T) {
	for _, tt := range []struct{ a, b, want string }{
		{"", "x", "x"},
		{"a", "", "a"},
		{"a", "[1]", "a[1]"},
		{"a", "b.c", "a.b.c"},
	} {
		if got := Join(tt.a, tt.b); got != tt.want {
			t.Errorf("Join(%q, %q) = %q", tt.a, tt.b, got)
		}
	}
}

// TestNestedNil checks that a nil Errors returned as an error adds nothing.
func TestNestedNil(t *testing.T) {
	var none Errors
	var err error = none // not a nil error: a nil slice in an interface
	var errs Errors
	errs.Nested("x", err)
	if len(errs) != 0 || errs.Err() != nil {
		t.Errorf("Nested(nil Errors) = %v", errs)
	}
}
