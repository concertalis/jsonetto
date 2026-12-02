package jsonetto

import (
	"bytes"
	"errors"
	"testing"
)

// TestCanonicalizeRFC8785Vectors runs the RFC 8785 primitives, object
// ordering, large-integer and escape vectors. The expected strings are the JCS
// output, including the ECMAScript number format and UTF-16 member ordering.
func TestCanonicalizeRFC8785Vectors(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "Primitives",
			in: `{
		"numbers": [333333333.33333329, 1E30, 4.50,
					2e-3, 0.000000000000000000000000001, -0],
		"string": "\u20ac$\u000F\u000aA'\u0042\u0022\u005c\\\"\/",
		"literals": [null, true, false]
	}`,
			want: `{"literals":[null,true,false],"numbers":[333333333.3333333,1e+30,4.5,0.002,1e-27,0],"string":"€$\u000f\nA'B\"\\\\\"/"}`,
		},
		{
			name: "ObjectOrdering",
			in: `{
		"\u20ac": "Euro Sign",
		"\r": "Carriage Return",
		"\ufb33": "Hebrew Letter Dalet With Dagesh",
		"1": "One",
		"\ud83d\ude00": "Emoji: Grinning Face",
		"\u0080": "Control",
		"\u00f6": "Latin Small Letter O With Diaeresis"
	}`,
			want: `{"\r":"Carriage Return","1":"One","` + "\u0080" + `":"Control","ö":"Latin Small Letter O With Diaeresis","€":"Euro Sign","😀":"Emoji: Grinning Face","` + "\ufb33" + `":"Hebrew Letter Dalet With Dagesh"}`,
		},
		{
			name: "LargeIntegers",
			in:   `[-9223372036854775808,9223372036854775807]`,
			want: `[-9223372036854776000,9223372036854776000]`,
		},
		{
			name: "UppercaseEscaped",
			in:   `"\u000B"`,
			want: `"\u000b"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			in := []byte(test.in)
			original := bytes.Clone(in)

			got, err := Canonicalize(in)
			if err != nil {
				t.Fatalf("Canonicalize: %v", err)
			}
			if string(got) != test.want {
				t.Fatalf("Canonicalize = %s, want %s", got, test.want)
			}
			if !bytes.Equal(in, original) {
				t.Fatalf("Canonicalize mutated its input: %s", in)
			}

			again, err := Canonicalize(got)
			if err != nil {
				t.Fatalf("second Canonicalize: %v", err)
			}
			if !bytes.Equal(again, got) {
				t.Fatalf("Canonicalize is not idempotent: %s then %s", got, again)
			}
		})
	}
}

// TestCanonicalizeNumbers pins the RFC 8785 number serialization: every lexeme
// is treated as an IEEE 754 double and rendered in the ECMAScript format.
func TestCanonicalizeNumbers(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"333333333.33333329", "333333333.3333333"},
		{"1E30", "1e+30"},
		{"4.50", "4.5"},
		{"2e-3", "0.002"},
		{"0.000000000000000000000000001", "1e-27"},
		{"-0", "0"},
		{"9007199254740992", "9007199254740992"},
		{"9223372036854775807", "9223372036854776000"},
	}

	for _, test := range tests {
		got, err := Canonicalize([]byte(test.in))
		if err != nil {
			t.Fatalf("Canonicalize(%s): %v", test.in, err)
		}
		if string(got) != test.want {
			t.Fatalf("Canonicalize(%s) = %s, want %s", test.in, got, test.want)
		}
	}
}

func TestCanonicalizeRejectsMalformed(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
	}{
		{"duplicate names", []byte(`{"0":0,"1":1,"0":0}`)},
		{"whitespace only", []byte(" \n\r\t")},
		{"invalid UTF-8", []byte{'"', 0xff, '"'}},
		{"truncated", []byte(`{"a":`)},
		{"empty", nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Canonicalize(test.in); !errors.Is(err, ErrInvalid) {
				t.Fatalf("Canonicalize error = %v, want ErrInvalid", err)
			}
		})
	}
}
