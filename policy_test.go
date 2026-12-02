package jsonetto

import (
	"errors"
	"testing"
)

func TestPolicyStrings(t *testing.T) {
	unknown := map[UnknownPolicy]string{
		UnknownReject:      "reject",
		UnknownRetain:      "retain",
		UnknownDiscard:     "discard",
		UnknownPolicy(0):   "invalid",
		UnknownPolicy(255): "invalid",
	}
	for policy, want := range unknown {
		if got := policy.String(); got != want {
			t.Fatalf("UnknownPolicy(%d).String() = %q, want %q", policy, got, want)
		}
	}

	order := map[OrderPolicy]string{
		OrderPreserve:    "preserve",
		OrderDeclaration: "declaration",
		OrderLexical:     "lexical",
		OrderCustom:      "custom",
		OrderPolicy(0):   "invalid",
		OrderPolicy(255): "invalid",
	}
	for policy, want := range order {
		if got := policy.String(); got != want {
			t.Fatalf("OrderPolicy(%d).String() = %q, want %q", policy, got, want)
		}
	}
}

// TestCustomPermutationValidation is the policies acceptance criterion: a
// complete, duplicate-free permutation works, and an invalid custom
// permutation returns ErrInvalidPermutation on both decode and marshal.
func TestCustomPermutationValidation(t *testing.T) {
	source := []byte(`{"name":"Alice","age":30}`)

	doc, err := DecodeDocument[personDocument](source, DecodeOptions{
		Order:       OrderCustom,
		Permutation: []string{"age", "name"},
	})
	if err != nil {
		t.Fatalf("DecodeDocument with a valid permutation: %v", err)
	}
	out, err := Marshal(doc, MarshalOptions{
		Order:       OrderCustom,
		Permutation: []string{"age", "name"},
	})
	if err != nil {
		t.Fatalf("Marshal with a valid permutation: %v", err)
	}
	if got, want := string(out), `{"age":30,"name":"Alice"}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}

	invalid := [][]string{
		nil,
		{"name"},
		{"name", "name"},
		{"name", "missing"},
		{"name", "age", "extra"},
	}
	for _, permutation := range invalid {
		if _, err := DecodeDocument[personDocument](source, DecodeOptions{
			Order:       OrderCustom,
			Permutation: permutation,
		}); !errors.Is(err, ErrInvalidPermutation) {
			t.Fatalf("DecodeDocument permutation %v error = %v, want ErrInvalidPermutation", permutation, err)
		}
		if _, err := Marshal(doc, MarshalOptions{
			Order:       OrderCustom,
			Permutation: permutation,
		}); !errors.Is(err, ErrInvalidPermutation) {
			t.Fatalf("Marshal permutation %v error = %v, want ErrInvalidPermutation", permutation, err)
		}
	}
}

func TestCustomPermutationIncludesRetainedUnknown(t *testing.T) {
	source := []byte(`{"name":"Alice","extra":true,"age":30}`)
	doc, err := DecodeDocument[personDocument](source, DecodeOptions{Unknown: UnknownRetain})
	if err != nil {
		t.Fatalf("DecodeDocument: %v", err)
	}

	out, err := Marshal(doc, MarshalOptions{
		Order:       OrderCustom,
		Permutation: []string{"extra", "age", "name"},
	})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if got, want := string(out), `{"extra":true,"age":30,"name":"Alice"}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}
}

func TestOptionMerging(t *testing.T) {
	source := []byte(`{"name":"Alice","extra":true}`)

	// No options keeps the documented defaults: reject unknown members.
	if _, err := DecodeDocument[personDocument](source); !errors.Is(err, ErrUnknownField) {
		t.Fatalf("default unknown policy error = %v, want ErrUnknownField", err)
	}

	// A later non-zero field wins.
	doc, err := DecodeDocument[personDocument](
		source,
		DecodeOptions{Unknown: UnknownDiscard},
		DecodeOptions{Unknown: UnknownRetain},
	)
	if err != nil {
		t.Fatalf("DecodeDocument with merged options: %v", err)
	}
	if doc.UnknownFields() == nil {
		t.Fatal("the later retain option did not win")
	}

	// The invalid option surfaces even after a valid one.
	if _, err := DecodeDocument[personDocument](source, DecodeOptions{}, DecodeOptions{MaxSize: -1}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negative limit error = %v, want ErrInvalid", err)
	}
}

func TestOrderPolicyEnum(t *testing.T) {
	if OrderPreserve != 1 || OrderDeclaration != 2 || OrderLexical != 3 || OrderCustom != 4 {
		t.Fatalf("order enum values = %d, %d, %d, %d", OrderPreserve, OrderDeclaration, OrderLexical, OrderCustom)
	}
	if UnknownReject != 1 || UnknownRetain != 2 || UnknownDiscard != 3 {
		t.Fatalf("unknown enum values = %d, %d, %d", UnknownReject, UnknownRetain, UnknownDiscard)
	}
}
