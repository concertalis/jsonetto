package jsonetto

import (
	"slices"
	"strings"
)

// UnknownPolicy decides what happens to an object member that the target type
// does not name.
type UnknownPolicy uint8

// The three unknown-member policies.
const (
	// UnknownReject fails the decode with ErrUnknownField. It is the default.
	UnknownReject UnknownPolicy = iota + 1
	// UnknownRetain keeps the raw member for Document.UnknownFields and writes
	// it back on Marshal.
	UnknownRetain
	// UnknownDiscard drops the member and never writes it back.
	UnknownDiscard
)

// String renders the policy name.
func (p UnknownPolicy) String() string {
	switch p {
	case UnknownReject:
		return "reject"
	case UnknownRetain:
		return "retain"
	case UnknownDiscard:
		return "discard"
	default:
		return "invalid"
	}
}

// OrderPolicy decides the member order Marshal renders.
type OrderPolicy uint8

// The four ordering policies.
const (
	// OrderPreserve keeps the source order and appends new members. It is the
	// default.
	OrderPreserve OrderPolicy = iota + 1
	// OrderDeclaration uses the Go struct declaration order and is only
	// meaningful for struct-backed values.
	OrderDeclaration
	// OrderLexical sorts members by name in JSON code-unit order, which is not
	// RFC 8785 canonicalization.
	OrderLexical
	// OrderCustom uses DecodeOptions.Permutation or MarshalOptions.Permutation.
	OrderCustom
)

// String renders the policy name.
func (p OrderPolicy) String() string {
	switch p {
	case OrderPreserve:
		return "preserve"
	case OrderDeclaration:
		return "declaration"
	case OrderLexical:
		return "lexical"
	case OrderCustom:
		return "custom"
	default:
		return "invalid"
	}
}

// DecodeOptions configures DecodeDocument. Zero fields take the documented
// default: UnknownReject, OrderPreserve, no limits.
//
//nolint:govet // fieldalignment: the ADR field order is the public contract.
type DecodeOptions struct {
	Unknown     UnknownPolicy
	Order       OrderPolicy
	Permutation []string
	MaxDepth    int
	MaxSize     int64
}

// MarshalOptions configures Marshal. Zero fields take the documented default:
// OrderPreserve, compact output.
//
//nolint:govet // fieldalignment: readable option order beats the padding.
type MarshalOptions struct {
	Order       OrderPolicy
	Permutation []string
	Indent      string
}

// resolveDecodeOptions merges options in order. A later non-zero field wins and
// a zero field leaves the documented default in place.
func resolveDecodeOptions(options []DecodeOptions) DecodeOptions {
	opts := DecodeOptions{Unknown: UnknownReject, Order: OrderPreserve}
	for _, option := range options {
		if option.Unknown != 0 {
			opts.Unknown = option.Unknown
		}
		if option.Order != 0 {
			opts.Order = option.Order
		}
		if option.Permutation != nil {
			opts.Permutation = slices.Clone(option.Permutation)
		}
		if option.MaxDepth != 0 {
			opts.MaxDepth = option.MaxDepth
		}
		if option.MaxSize != 0 {
			opts.MaxSize = option.MaxSize
		}
	}
	return opts
}

// resolveMarshalOptions merges options in order. A later non-zero field wins
// and a zero field leaves the documented default in place.
func resolveMarshalOptions(options []MarshalOptions) MarshalOptions {
	opts := MarshalOptions{Order: OrderPreserve}
	for _, option := range options {
		if option.Order != 0 {
			opts.Order = option.Order
		}
		if option.Permutation != nil {
			opts.Permutation = slices.Clone(option.Permutation)
		}
		if option.Indent != "" {
			opts.Indent = option.Indent
		}
	}
	return opts
}

func (o DecodeOptions) validate(op string) error {
	if o.Unknown < UnknownReject || o.Unknown > UnknownDiscard {
		return invalid(op, "options.unknown", "unknown policy")
	}
	if o.Order < OrderPreserve || o.Order > OrderCustom {
		return invalid(op, "options.order", "unknown order policy")
	}
	if o.MaxDepth < 0 {
		return invalid(op, "options.max_depth", "limit must not be negative")
	}
	if o.MaxSize < 0 {
		return invalid(op, "options.max_size", "limit must not be negative")
	}
	return nil
}

func (o MarshalOptions) validate(op string) error {
	if o.Order < OrderPreserve || o.Order > OrderCustom {
		return invalid(op, "options.order", "unknown order policy")
	}
	if !validIndent(o.Indent) {
		return invalid(op, "options.indent", "indent must contain only spaces and tabs")
	}
	return nil
}

func validIndent(indent string) bool {
	return strings.IndexFunc(indent, func(r rune) bool {
		return r != ' ' && r != '\t'
	}) < 0
}

// validatePermutation checks that permutation names every present member
// exactly once. It returns ErrInvalidPermutation otherwise.
func validatePermutation(op string, present, permutation []string) error {
	if len(permutation) != len(present) {
		return invalidPermutation(op, "options.permutation", "permutation must name every member exactly once")
	}
	presentSet := make(map[string]struct{}, len(present))
	for _, name := range present {
		presentSet[name] = struct{}{}
	}
	seen := make(map[string]struct{}, len(permutation))
	for _, name := range permutation {
		if _, ok := seen[name]; ok {
			return invalidPermutation(op, "options.permutation", "duplicate member name: "+name)
		}
		seen[name] = struct{}{}
		if _, ok := presentSet[name]; !ok {
			return invalidPermutation(op, "options.permutation", "unknown member name: "+name)
		}
	}
	return nil
}
