package jsonetto

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
)

// ApplyPatch applies an RFC 6902 JSON Patch to document and returns the patched
// document.
//
// Operations are applied in order and the patch is one unit: if any operation
// fails, including a test whose value does not match the target, ApplyPatch
// returns an error and no document. The document is never mutated, so a failed
// patch leaves the caller's bytes untouched.
//
// Only the spans an operation edits are rewritten. Number lexemes, member
// spelling and whitespace outside the edited span survive, and a patch with no
// operations returns bytes identical to the input.
//
// A failed test returns ErrTestFailed; a missing target, an out-of-range array
// index or a missing from member returns ErrNotFound; a malformed patch or
// document, an unknown operation, a missing required member or an invalid
// pointer returns ErrInvalid. Every failure is a *jsonetto.Error.
func ApplyPatch(document jsontext.Value, patch jsontext.Value) (jsontext.Value, error) {
	const op = "ApplyPatch"

	if !document.IsValid() {
		return nil, invalid(op, "document", "malformed JSON")
	}
	if !patch.IsValid() {
		return nil, invalid(op, "patch", "malformed JSON")
	}

	operations, err := parsePatchOperations(patch)
	if err != nil {
		return nil, err
	}
	if len(operations) == 0 {
		return document.Clone(), nil
	}

	patched := []byte(document)
	for _, operation := range operations {
		updated, applyErr := applyPatchOperation(patched, operation)
		if applyErr != nil {
			return nil, applyErr
		}
		patched = updated
	}
	return jsontext.Value(patched), nil
}

// patchOperation is one parsed operation of a patch document.
//
//nolint:govet // fieldalignment: the fields read in declaration order.
type patchOperation struct {
	path     Pointer
	from     Pointer
	value    jsontext.Value
	kind     string
	index    int
	hasFrom  bool
	hasValue bool
}

func parsePatchOperations(patch jsontext.Value) ([]patchOperation, error) {
	root, err := parseLosslessDocument(patch)
	if err != nil {
		return nil, invalid("ApplyPatch", "patch", "malformed JSON")
	}
	if root.kind != losslessArray {
		return nil, invalid("ApplyPatch", "patch", "patch must be an array")
	}

	operations := make([]patchOperation, 0, len(root.elements))
	for index, element := range root.elements {
		field := patchField(index)
		if element.kind != losslessObject {
			return nil, invalid("ApplyPatch", field, "operation must be an object")
		}

		kind, ok := losslessMemberString(element, patch, "op")
		if !ok {
			return nil, invalid("ApplyPatch", field, "missing or invalid op")
		}
		pathText, ok := losslessMemberString(element, patch, "path")
		if !ok {
			return nil, invalid("ApplyPatch", field, "missing or invalid path")
		}
		path, parseErr := ParsePointer(pathText)
		if parseErr != nil {
			return nil, wrapPatchError(index, parseErr)
		}

		operation := patchOperation{kind: kind, path: path, index: index}
		switch kind {
		case "add", "replace", "test":
			member, found := element.member("value")
			if !found {
				return nil, invalid("ApplyPatch", field, "missing value")
			}
			operation.value = patch[member.value.start:member.value.end].Clone()
			operation.hasValue = true
		case "move", "copy":
			fromText, found := losslessMemberString(element, patch, "from")
			if !found {
				return nil, invalid("ApplyPatch", field, "missing or invalid from")
			}
			from, fromErr := ParsePointer(fromText)
			if fromErr != nil {
				return nil, wrapPatchError(index, fromErr)
			}
			operation.from = from
			operation.hasFrom = true
		}
		operations = append(operations, operation)
	}
	return operations, nil
}

func patchField(index int) string {
	return fmt.Sprintf("patch[%d]", index)
}

func wrapPatchError(index int, err error) error {
	if jsonErr, ok := errors.AsType[*Error](err); ok {
		return &Error{Op: "ApplyPatch", Field: patchField(index), Problem: jsonErr.Problem, Err: jsonErr.Err}
	}
	return invalid("ApplyPatch", patchField(index), "invalid operation")
}

// applyPatchOperation applies one operation to document and returns the next
// document. document is never modified in place.
func applyPatchOperation(document []byte, operation patchOperation) ([]byte, error) {
	root, err := parseLosslessDocument(document)
	if err != nil {
		return nil, invalid("ApplyPatch", "document", "malformed JSON")
	}

	switch operation.kind {
	case "add":
		return addPatchValue(document, root, operation.path, operation.value)
	case "remove":
		return removePatchValue(document, root, operation.path)
	case "replace":
		return replacePatchValue(document, root, operation.path, operation.value)
	case "move":
		return movePatchValue(document, root, operation.path, operation.from)
	case "copy":
		return copyPatchValue(document, root, operation.path, operation.from)
	case "test":
		return testPatchValue(document, root, operation.path, operation.value)
	default:
		return nil, invalid("ApplyPatch", patchField(operation.index), "unknown operation")
	}
}

func addPatchValue(document []byte, root *losslessNode, path Pointer, value jsontext.Value) ([]byte, error) {
	tokens := path.tokens
	if len(tokens) == 0 {
		return spliceBytes(document, 0, len(document), value), nil
	}

	parent, err := resolveLosslessNode(root, tokens[:len(tokens)-1])
	if err != nil {
		return nil, err
	}
	token := tokens[len(tokens)-1]

	switch parent.kind {
	case losslessObject:
		if member, found := parent.member(token); found {
			return spliceBytes(document, member.value.start, member.value.end, value), nil
		}
		position, text, insertErr := objectInsertion(document, parent, token, value)
		if insertErr != nil {
			return nil, insertErr
		}
		return spliceBytes(document, position, position, text), nil
	case losslessArray:
		index, indexErr := patchArrayIndex(token)
		if indexErr != nil {
			return nil, indexErr
		}
		if index < 0 {
			index = len(parent.elements)
		}
		if index > len(parent.elements) {
			return nil, notFound("ApplyPatch", path.String())
		}
		position, text := arrayInsertion(document, parent, index, value)
		return spliceBytes(document, position, position, text), nil
	default:
		return nil, invalid("ApplyPatch", path.String(), "cannot add inside a scalar")
	}
}

func removePatchValue(document []byte, root *losslessNode, path Pointer) ([]byte, error) {
	tokens := path.tokens
	if len(tokens) == 0 {
		return nil, invalid("ApplyPatch", path.String(), "cannot remove the document root")
	}

	parent, err := resolveLosslessNode(root, tokens[:len(tokens)-1])
	if err != nil {
		return nil, err
	}
	start, end, err := removalSpan(parent, tokens[len(tokens)-1], path.String())
	if err != nil {
		return nil, err
	}
	return spliceBytes(document, start, end, nil), nil
}

func removalSpan(parent *losslessNode, token, path string) (int, int, error) {
	switch parent.kind {
	case losslessObject:
		for i, member := range parent.members {
			if member.name != token {
				continue
			}
			if len(parent.members) == 1 {
				return member.nameStart, member.value.end, nil
			}
			if i == 0 {
				return member.nameStart, parent.members[1].nameStart, nil
			}
			return parent.members[i-1].value.end, member.value.end, nil
		}
		return 0, 0, notFound("ApplyPatch", path)
	case losslessArray:
		index, err := patchArrayIndex(token)
		if err != nil {
			return 0, 0, err
		}
		if index < 0 || index >= len(parent.elements) {
			return 0, 0, notFound("ApplyPatch", path)
		}
		if len(parent.elements) == 1 {
			return parent.elements[0].start, parent.elements[0].end, nil
		}
		if index == 0 {
			return parent.elements[0].start, parent.elements[1].start, nil
		}
		return parent.elements[index-1].end, parent.elements[index].end, nil
	default:
		return 0, 0, invalid("ApplyPatch", path, "cannot remove from a scalar")
	}
}

func replacePatchValue(document []byte, root *losslessNode, path Pointer, value jsontext.Value) ([]byte, error) {
	if len(path.tokens) == 0 {
		return spliceBytes(document, 0, len(document), value), nil
	}

	target, err := resolveLosslessNode(root, path.tokens)
	if err != nil {
		return nil, err
	}
	return spliceBytes(document, target.start, target.end, value), nil
}

func movePatchValue(document []byte, root *losslessNode, path, from Pointer) ([]byte, error) {
	if samePointer(from, path) {
		return document, nil
	}
	if isProperPrefix(from.tokens, path.tokens) {
		return nil, invalid("ApplyPatch", path.String(), "cannot move a value into its own child")
	}

	source, err := resolveLosslessNode(root, from.tokens)
	if err != nil {
		return nil, err
	}
	value := jsontext.Value(document[source.start:source.end]).Clone()

	without, err := removePatchValue(document, root, from)
	if err != nil {
		// The removal cannot fail after the source resolved.
		return nil, err
	}
	newRoot, err := parseLosslessDocument(without)
	if err != nil {
		return nil, invalid("ApplyPatch", path.String(), "document became malformed")
	}
	return addPatchValue(without, newRoot, path, value)
}

func copyPatchValue(document []byte, root *losslessNode, path, from Pointer) ([]byte, error) {
	source, err := resolveLosslessNode(root, from.tokens)
	if err != nil {
		return nil, err
	}
	value := jsontext.Value(document[source.start:source.end]).Clone()
	return addPatchValue(document, root, path, value)
}

func testPatchValue(document []byte, root *losslessNode, path Pointer, value jsontext.Value) ([]byte, error) {
	target, err := resolveLosslessNode(root, path.tokens)
	if err != nil {
		return nil, err
	}
	expected, err := parseLosslessDocument(value)
	if err != nil {
		return nil, invalid("ApplyPatch", path.String(), "test value is malformed")
	}
	if !losslessEqual(document, target, value, expected) {
		return nil, testFailed("ApplyPatch", path.String())
	}
	return document, nil
}

func resolveLosslessNode(root *losslessNode, tokens []string) (*losslessNode, error) {
	current := root
	for _, token := range tokens {
		switch current.kind {
		case losslessObject:
			member, found := current.member(token)
			if !found {
				return nil, notFound("ApplyPatch", token)
			}
			current = member.value
		case losslessArray:
			index, err := patchArrayIndex(token)
			if err != nil {
				return nil, err
			}
			if index < 0 || index >= len(current.elements) {
				return nil, notFound("ApplyPatch", token)
			}
			current = current.elements[index]
		default:
			return nil, invalid("ApplyPatch", token, "cannot descend into a scalar")
		}
	}
	return current, nil
}

func patchArrayIndex(token string) (int, error) {
	index, err := pointerArrayIndex("ApplyPatch", token)
	if err != nil {
		return 0, err
	}
	return index, nil
}

func samePointer(a, b Pointer) bool {
	if len(a.tokens) != len(b.tokens) {
		return false
	}
	for i := range a.tokens {
		if a.tokens[i] != b.tokens[i] {
			return false
		}
	}
	return true
}

func isProperPrefix(prefix, tokens []string) bool {
	if len(prefix) >= len(tokens) {
		return false
	}
	for i := range prefix {
		if prefix[i] != tokens[i] {
			return false
		}
	}
	return true
}
