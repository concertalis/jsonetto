package jsonetto

import (
	"errors"
	"strings"
)

// Sentinel errors. Every failure wraps exactly one of these, so a caller can
// test with errors.Is without matching strings.
var (
	ErrInvalid            = errors.New("jsonetto: invalid value")
	ErrDuplicateKey       = errors.New("jsonetto: duplicate key")
	ErrUnknownAnchor      = errors.New("jsonetto: unknown anchor")
	ErrUnknownField       = errors.New("jsonetto: unknown field")
	ErrInvalidPermutation = errors.New("jsonetto: invalid permutation")
	ErrLimitExceeded      = errors.New("jsonetto: limit exceeded")
	ErrNotFound           = errors.New("jsonetto: not found")
	ErrTestFailed         = errors.New("jsonetto: test failed")
)

// Error names the operation, the offending field and the rule it broke.
//
//nolint:govet // fieldalignment: the fields read in the order they print.
type Error struct {
	Op      string
	Field   string
	Problem string
	Err     error
}

// Error renders one line: jsonetto: Op: Field: Problem. Empty parts are
// omitted and no JSON payload is ever included, because it may hold caller
// data.
func (e *Error) Error() string {
	parts := []string{"jsonetto"}
	if e.Op != "" {
		parts = append(parts, e.Op)
	}
	if e.Field != "" {
		parts = append(parts, e.Field)
	}
	if e.Problem != "" {
		parts = append(parts, e.Problem)
	}
	return strings.Join(parts, ": ")
}

// Unwrap exposes the sentinel to errors.Is.
func (e *Error) Unwrap() error {
	return e.Err
}

func invalid(op, field, problem string) *Error {
	return &Error{Op: op, Field: field, Problem: problem, Err: ErrInvalid}
}

func duplicate(op, field string) *Error {
	return &Error{Op: op, Field: field, Problem: "duplicate key", Err: ErrDuplicateKey}
}

func unknownAnchor(op, field string) *Error {
	return &Error{Op: op, Field: field, Problem: "unknown anchor", Err: ErrUnknownAnchor}
}

func unknownField(op, field string) *Error {
	return &Error{Op: op, Field: field, Problem: "unknown field", Err: ErrUnknownField}
}

func invalidPermutation(op, field, problem string) *Error {
	return &Error{Op: op, Field: field, Problem: problem, Err: ErrInvalidPermutation}
}

func limitExceeded(op, field, problem string) *Error {
	return &Error{Op: op, Field: field, Problem: problem, Err: ErrLimitExceeded}
}

func notFound(op, field string) *Error {
	return &Error{Op: op, Field: field, Problem: "not found", Err: ErrNotFound}
}

func testFailed(op, field string) *Error {
	return &Error{Op: op, Field: field, Problem: "test failed", Err: ErrTestFailed}
}
