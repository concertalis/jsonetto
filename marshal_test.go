package jsonetto

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"strings"
	"testing"
)

func TestObjectMarshalPreservesOrder(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "z", 1)
	mustSet(t, o, "a", 2)
	mustSet(t, o, "m", 3)

	out, err := jsonv2.Marshal(&o)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"z":1,"a":2,"m":3}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}

	var decoded Object[int]
	if err := jsonv2.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	assertKeys(t, &decoded, "z", "a", "m")
	if got, ok := decoded.Get("a"); !ok || got != 2 {
		t.Fatalf("Get(%q) = %d, %v, want 2, true", "a", got, ok)
	}
}

func TestObjectMarshalEmpty(t *testing.T) {
	var zero Object[int]
	out, err := jsonv2.Marshal(&zero)
	if err != nil {
		t.Fatalf("Marshal zero value: %v", err)
	}
	if got, want := string(out), `{}`; got != want {
		t.Fatalf("Marshal zero value = %s, want %s", got, want)
	}
}

func TestObjectNestedOrderRoundTrip(t *testing.T) {
	const src = `{"outer":{"z":1,"a":2},"first":{"b":3,"a":4}}`

	var o Object[Object[jsontext.Value]]
	if err := jsonv2.Unmarshal([]byte(src), &o); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	assertKeys(t, &o, "outer", "first")

	outer, ok := o.Get("outer")
	if !ok {
		t.Fatal("missing outer object")
	}
	assertKeys(t, &outer, "z", "a")
	first, ok := o.Get("first")
	if !ok {
		t.Fatal("missing first object")
	}
	assertKeys(t, &first, "b", "a")

	out, err := jsonv2.Marshal(&o)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got := string(out); got != src {
		t.Fatalf("round trip = %s, want %s", got, src)
	}
}

func TestObjectNestedInStructRoundTrip(t *testing.T) {
	//nolint:govet // fieldalignment: the field order documents the schema under test.
	type document struct {
		Name string                         `json:"name"`
		Meta Object[jsontext.Value]         `json:"meta"`
		Data Object[Object[jsontext.Value]] `json:"data"`
	}

	const src = `{"name":"x","meta":{"z":1,"a":2},"data":{"inner":{"q":3,"p":4},"other":{"b":5,"a":6}}}`

	var doc document
	if err := jsonv2.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	assertKeys(t, &doc.Meta, "z", "a")
	assertKeys(t, &doc.Data, "inner", "other")

	out, err := jsonv2.Marshal(&doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got := string(out); got != src {
		t.Fatalf("round trip = %s, want %s", got, src)
	}
}

func TestObjectNumberLexemesPreserved(t *testing.T) {
	const src = `{"big":123456789012345678901234567890,"precise":0.1000000000000000055511151231257827,"exponent":1e400,"trailing":1.2300}`

	var o Object[jsontext.Value]
	if err := jsonv2.Unmarshal([]byte(src), &o); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	out, err := jsonv2.Marshal(&o)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got := string(out); got != src {
		t.Fatalf("round trip = %s, want %s", got, src)
	}

	big, ok := o.Get("big")
	if !ok {
		t.Fatal("missing big member")
	}
	if got, want := string(big), "123456789012345678901234567890"; got != want {
		t.Fatalf("big = %s, want %s", got, want)
	}
}

func TestObjectUnmarshalRejectsDuplicate(t *testing.T) {
	t.Run("decoder allows duplicates", func(t *testing.T) {
		dec := jsontext.NewDecoder(strings.NewReader(`{"a":1,"a":2}`), jsontext.AllowDuplicateNames(true))
		var o Object[int]
		err := o.UnmarshalJSONFrom(dec)
		if !errors.Is(err, ErrDuplicateKey) {
			t.Fatalf("UnmarshalJSONFrom error = %v, want ErrDuplicateKey", err)
		}
		var je *Error
		if !errors.As(err, &je) {
			t.Fatalf("error = %T, want *Error", err)
		}
		if je.Op != "Object.UnmarshalJSONFrom" || je.Field != "a" {
			t.Fatalf("error = %+v, want Op Object.UnmarshalJSONFrom and Field a", je)
		}
		if !o.IsZero() {
			t.Fatal("receiver changed after a failed decode")
		}
	})

	t.Run("jsonv2 default rejects duplicates", func(t *testing.T) {
		var o Object[int]
		err := jsonv2.Unmarshal([]byte(`{"a":1,"a":2}`), &o)
		if !errors.Is(err, ErrDuplicateKey) {
			t.Fatalf("Unmarshal error = %v, want ErrDuplicateKey", err)
		}
		if !o.IsZero() {
			t.Fatal("receiver changed after a failed decode")
		}
	})
}

func TestObjectUnmarshalRejectsMalformed(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{"array", `[1]`},
		{"null", `null`},
		{"truncated", `{"a":1`},
		{"bad value", `{"a":}`},
		{"missing colon", `{"a" 1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var o Object[int]
			err := jsonv2.Unmarshal([]byte(tt.in), &o)
			if err == nil {
				t.Fatalf("Unmarshal(%q) = nil", tt.in)
			}
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("Unmarshal(%q) error = %v, want ErrInvalid", tt.in, err)
			}
			if !o.IsZero() {
				t.Fatal("receiver changed after a failed decode")
			}
		})
	}
}

func TestObjectUnmarshalEmptyInput(t *testing.T) {
	// jsonv2.Unmarshal rejects an empty input before it reaches the method, so
	// drive the decoder directly to check the method's own classification.
	dec := jsontext.NewDecoder(strings.NewReader(""))
	var o Object[int]
	err := o.UnmarshalJSONFrom(dec)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("UnmarshalJSONFrom error = %v, want ErrInvalid", err)
	}
}

func TestObjectUnmarshalReplacesOnlyOnSuccess(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "keep", 1)

	if err := jsonv2.Unmarshal([]byte(`{"a":1,"a":2}`), o); err == nil {
		t.Fatal("Unmarshal with duplicate keys returned nil")
	}
	assertKeys(t, o, "keep")
	if got, ok := o.Get("keep"); !ok || got != 1 {
		t.Fatalf("Get(%q) = %d, %v, want 1, true", "keep", got, ok)
	}

	if err := jsonv2.Unmarshal([]byte(`{"b":2}`), o); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	assertKeys(t, o, "b")
}

func TestObjectMarshalUnsupportedValue(t *testing.T) {
	o := NewObject[chan int]()
	if err := o.Set("c", make(chan int)); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, err := jsonv2.Marshal(&o); err == nil {
		t.Fatal("Marshal of a channel member returned nil")
	}
}
