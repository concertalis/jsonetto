// Package jsonetto implements order-preserving JSON serialization, typed
// round-trip documents and optional lossless editing on top of
// encoding/json/v2.
//
// The v0.1.0 public contract is recorded in docs/adr/0001-public-contract.md.
// Object preserves the representation of a JSON object: member order, spelling
// and number lexemes. It does not make object order semantically significant.
package jsonetto

import (
	"iter"
	"slices"
	"unicode/utf8"
)

// entry is one member of an ordered object.
//
//nolint:govet // fieldalignment cannot size a type parameter.
type entry[V any] struct {
	key   string
	value V
}

// Object is an ordered JSON object. Members keep insertion order and lookups
// go through an index, so Get is O(1) on average.
//
// The zero value is a usable empty object, and NewObject is the readable
// constructor. An Object is owned by its caller: it is safe for concurrent
// reads only while no goroutine mutates it. The contract adds no lock; the
// caller serialises writes, as with map.
//
//nolint:govet // fieldalignment cannot size a type parameter.
type Object[V any] struct {
	entries []entry[V]
	index   map[string]int
}

// NewObject returns an empty ordered object.
func NewObject[V any]() *Object[V] {
	return &Object[V]{index: make(map[string]int)}
}

// Len returns the number of members. It never mutates the object.
func (o *Object[V]) Len() int {
	if o == nil {
		return 0
	}
	return len(o.entries)
}

// IsZero reports whether the object is empty, including the zero value.
func (o *Object[V]) IsZero() bool {
	return o.Len() == 0
}

// Get returns the value of key and whether it is present. It never mutates the
// object.
func (o *Object[V]) Get(key string) (V, bool) {
	if o == nil {
		var zero V
		return zero, false
	}
	i, ok := o.index[key]
	if !ok {
		var zero V
		return zero, false
	}
	return o.entries[i].value, true
}

// Set replaces the value of an existing key in place, retaining its position,
// or appends a new member. A key that is not valid UTF-8 returns ErrInvalid.
func (o *Object[V]) Set(key string, value V) error {
	const op = "Object.Set"
	if err := validateKey(op, key); err != nil {
		return err
	}
	o.ensureIndex()
	if i, ok := o.index[key]; ok {
		o.entries[i].value = value
		return nil
	}
	o.entries = append(o.entries, entry[V]{key: key, value: value})
	o.index[key] = len(o.entries) - 1
	return nil
}

// InsertBefore inserts a new member immediately before anchor. A key that is
// already present returns ErrDuplicateKey; an anchor that is not present
// returns ErrUnknownAnchor.
func (o *Object[V]) InsertBefore(anchor, key string, value V) error {
	return o.insert("Object.InsertBefore", anchor, key, value, 0)
}

// InsertAfter inserts a new member immediately after anchor. A key that is
// already present returns ErrDuplicateKey; an anchor that is not present
// returns ErrUnknownAnchor.
func (o *Object[V]) InsertAfter(anchor, key string, value V) error {
	return o.insert("Object.InsertAfter", anchor, key, value, 1)
}

// Move relocates an existing member beside anchor without changing any other
// relative order. The same key as anchor, an unknown key or an unknown
// Position returns ErrInvalid; an anchor that is not present returns
// ErrUnknownAnchor.
func (o *Object[V]) Move(anchor, key string, position Position) error {
	const op = "Object.Move"
	if position != PositionBefore && position != PositionAfter {
		return invalid(op, key, "unknown position")
	}
	o.ensureIndex()
	from, ok := o.index[key]
	if !ok {
		return invalid(op, key, "unknown key")
	}
	if key == anchor {
		return invalid(op, key, "cannot move a key relative to itself")
	}
	to, ok := o.index[anchor]
	if !ok {
		return unknownAnchor(op, anchor)
	}

	moved := o.entries[from]
	entries := slices.Delete(o.entries, from, from+1)
	at := to
	if from < to {
		at--
	}
	if position == PositionAfter {
		at++
	}
	o.entries = slices.Insert(entries, at, moved)
	o.reindex()
	return nil
}

// Delete removes key and returns its value. It is O(n) because the members
// after key shift down. A key that is not present returns the zero value and
// false.
func (o *Object[V]) Delete(key string) (V, bool) {
	if o == nil {
		var zero V
		return zero, false
	}
	i, ok := o.index[key]
	if !ok {
		var zero V
		return zero, false
	}
	removed := o.entries[i]
	o.entries = slices.Delete(o.entries, i, i+1)
	o.reindex()
	return removed.value, true
}

// Keys returns a copy of the member names in order. Mutating the result does
// not affect the object.
func (o *Object[V]) Keys() []string {
	if o == nil {
		return nil
	}
	keys := make([]string, len(o.entries))
	for i, e := range o.entries {
		keys[i] = e.key
	}
	return keys
}

// All iterates a snapshot of the members in order. A mutation during iteration
// is not observed and cannot corrupt the index; the snapshot costs O(n) time
// and temporary memory.
func (o *Object[V]) All() iter.Seq2[string, V] {
	entries := o.snapshot()
	return func(yield func(string, V) bool) {
		for _, e := range entries {
			if !yield(e.key, e.value) {
				return
			}
		}
	}
}

// Clone returns a shallow copy: the entry slice and index are independent, but
// values are copied by Go assignment, not deep-copied.
func (o *Object[V]) Clone() *Object[V] {
	if o == nil {
		return NewObject[V]()
	}
	clone := &Object[V]{entries: slices.Clone(o.entries)}
	clone.reindex()
	return clone
}

// Position selects the side of an anchor that a member moves to.
type Position uint8

// The two positions a member can take relative to an anchor.
const (
	PositionBefore Position = iota + 1
	PositionAfter
)

func (o *Object[V]) insert(op, anchor, key string, value V, offset int) error {
	if err := validateKey(op, key); err != nil {
		return err
	}
	o.ensureIndex()
	if _, ok := o.index[key]; ok {
		return duplicate(op, key)
	}
	at, ok := o.index[anchor]
	if !ok {
		return unknownAnchor(op, anchor)
	}
	o.entries = slices.Insert(o.entries, at+offset, entry[V]{key: key, value: value})
	o.reindex()
	return nil
}

func (o *Object[V]) ensureIndex() {
	if o.index == nil {
		o.reindex()
	}
}

func (o *Object[V]) reindex() {
	if o.index == nil {
		o.index = make(map[string]int, len(o.entries))
	} else {
		// Reuse the map so a delete, insert or move does not allocate a new
		// index for every call. The entry slice still shifts in O(n).
		clear(o.index)
	}
	for i, e := range o.entries {
		o.index[e.key] = i
	}
}

func (o *Object[V]) snapshot() []entry[V] {
	if o == nil {
		return nil
	}
	return slices.Clone(o.entries)
}

func validateKey(op, key string) error {
	if !utf8.ValidString(key) {
		return invalid(op, key, "key is not valid UTF-8")
	}
	return nil
}
