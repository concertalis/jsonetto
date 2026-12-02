package jsonetto

import (
	"errors"
	"slices"
	"testing"
)

func mustSet[V any](t *testing.T, o *Object[V], key string, value V) {
	t.Helper()
	if err := o.Set(key, value); err != nil {
		t.Fatalf("Set(%q): %v", key, err)
	}
}

func assertKeys[V any](t *testing.T, o *Object[V], want ...string) {
	t.Helper()
	if got := o.Keys(); !slices.Equal(got, want) {
		t.Fatalf("Keys() = %v, want %v", got, want)
	}
}

func TestObjectZeroValue(t *testing.T) {
	var o Object[string]

	if got := o.Len(); got != 0 {
		t.Fatalf("Len() = %d, want 0", got)
	}
	if !o.IsZero() {
		t.Fatal("IsZero() = false, want true")
	}
	if _, ok := o.Get("missing"); ok {
		t.Fatal("Get on the zero value reported a member")
	}
	if _, ok := o.Delete("missing"); ok {
		t.Fatal("Delete on the zero value reported a member")
	}
	if got := o.Keys(); len(got) != 0 {
		t.Fatalf("Keys() = %v, want no members", got)
	}

	mustSet(t, &o, "a", "1")
	if o.IsZero() {
		t.Fatal("IsZero() = true after Set, want false")
	}
	mustSet(t, &o, "b", "2")
	assertKeys(t, &o, "a", "b")
	if got, ok := o.Get("a"); !ok || got != "1" {
		t.Fatalf("Get(%q) = %q, %v", "a", got, ok)
	}
}

func TestObjectSetKeepsPosition(t *testing.T) {
	var o Object[int]
	mustSet(t, &o, "a", 1)
	mustSet(t, &o, "b", 2)
	mustSet(t, &o, "c", 3)

	if err := o.Set("b", 20); err != nil {
		t.Fatalf("Set(existing): %v", err)
	}

	assertKeys(t, &o, "a", "b", "c")
	if got, ok := o.Get("b"); !ok || got != 20 {
		t.Fatalf("Get(%q) = %d, %v, want 20, true", "b", got, ok)
	}
	if got := o.Len(); got != 3 {
		t.Fatalf("Len() = %d, want 3", got)
	}
}

func TestObjectSetAppendsNewKey(t *testing.T) {
	var o Object[int]
	mustSet(t, &o, "a", 1)
	mustSet(t, &o, "b", 2)
	mustSet(t, &o, "c", 3)

	assertKeys(t, &o, "a", "b", "c")
}

func TestObjectInsertBefore(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "a", 1)
	mustSet(t, o, "c", 3)

	if err := o.InsertBefore("c", "b", 2); err != nil {
		t.Fatalf("InsertBefore: %v", err)
	}
	assertKeys(t, o, "a", "b", "c")

	if err := o.InsertBefore("a", "z", 0); err != nil {
		t.Fatalf("InsertBefore at the head: %v", err)
	}
	assertKeys(t, o, "z", "a", "b", "c")
}

func TestObjectInsertAfter(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "a", 1)
	mustSet(t, o, "c", 3)

	if err := o.InsertAfter("a", "b", 2); err != nil {
		t.Fatalf("InsertAfter: %v", err)
	}
	assertKeys(t, o, "a", "b", "c")

	if err := o.InsertAfter("c", "z", 0); err != nil {
		t.Fatalf("InsertAfter at the tail: %v", err)
	}
	assertKeys(t, o, "a", "b", "c", "z")
}

func TestObjectInsertRejectsDuplicateKey(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "a", 1)
	mustSet(t, o, "b", 2)

	for name, err := range map[string]error{
		"InsertBefore": o.InsertBefore("b", "a", 10),
		"InsertAfter":  o.InsertAfter("a", "b", 10),
	} {
		if err == nil {
			t.Fatalf("%s of an existing key returned nil", name)
		}
		if !errors.Is(err, ErrDuplicateKey) {
			t.Fatalf("%s error = %v, want ErrDuplicateKey", name, err)
		}
		var je *Error
		if !errors.As(err, &je) {
			t.Fatalf("%s error = %T, want *Error", name, err)
		}
		if je.Op != "Object."+name {
			t.Fatalf("%s Op = %q, want %q", name, je.Op, "Object."+name)
		}
	}
	assertKeys(t, o, "a", "b")
}

func TestObjectInsertUnknownAnchor(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "a", 1)

	err := o.InsertBefore("missing", "b", 2)
	if !errors.Is(err, ErrUnknownAnchor) {
		t.Fatalf("InsertBefore error = %v, want ErrUnknownAnchor", err)
	}
	var je *Error
	if !errors.As(err, &je) {
		t.Fatalf("InsertBefore error = %T, want *Error", err)
	}
	if je.Op != "Object.InsertBefore" || je.Field != "missing" {
		t.Fatalf("error = %+v, want Op Object.InsertBefore and Field missing", je)
	}
	if got := err.Error(); got != "jsonetto: Object.InsertBefore: missing: unknown anchor" {
		t.Fatalf("Error() = %q", got)
	}

	if err := o.InsertAfter("missing", "b", 2); !errors.Is(err, ErrUnknownAnchor) {
		t.Fatalf("InsertAfter error = %v, want ErrUnknownAnchor", err)
	}
	assertKeys(t, o, "a")
}

func TestObjectInsertRejectsInvalidUTF8Key(t *testing.T) {
	o := NewObject[int]()
	if err := o.InsertBefore("anchor", "\xff", 1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("InsertBefore error = %v, want ErrInvalid", err)
	}
	if err := o.Set("\xff", 1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Set error = %v, want ErrInvalid", err)
	}
}

func TestObjectMove(t *testing.T) {
	//nolint:govet // fieldalignment: table readability beats padding here.
	tests := []struct {
		name     string
		anchor   string
		key      string
		position Position
		want     []string
	}{
		{"before", "c", "a", PositionBefore, []string{"b", "a", "c", "d"}},
		{"after", "c", "a", PositionAfter, []string{"b", "c", "a", "d"}},
		{"forward before", "a", "d", PositionBefore, []string{"d", "a", "b", "c"}},
		{"forward after", "a", "d", PositionAfter, []string{"a", "d", "b", "c"}},
		{"neighbour", "b", "c", PositionBefore, []string{"a", "c", "b", "d"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := NewObject[int]()
			for i, key := range []string{"a", "b", "c", "d"} {
				mustSet(t, o, key, i)
			}
			if err := o.Move(tt.anchor, tt.key, tt.position); err != nil {
				t.Fatalf("Move(%q, %q): %v", tt.anchor, tt.key, err)
			}
			assertKeys(t, o, tt.want...)
			for i, key := range tt.want {
				if got, ok := o.Get(key); !ok || got != slices.Index([]string{"a", "b", "c", "d"}, key) {
					t.Fatalf("Get(%q) = %d, %v after Move", key, got, ok)
				}
				if got := o.Keys()[i]; got != key {
					t.Fatalf("Keys()[%d] = %q, want %q", i, got, key)
				}
			}
		})
	}
}

func TestObjectMoveErrors(t *testing.T) {
	newFour := func(t *testing.T) *Object[int] {
		t.Helper()
		o := NewObject[int]()
		for i, key := range []string{"a", "b", "c", "d"} {
			mustSet(t, o, key, i)
		}
		return o
	}

	t.Run("same key", func(t *testing.T) {
		o := newFour(t)
		if err := o.Move("b", "b", PositionBefore); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Move error = %v, want ErrInvalid", err)
		}
		assertKeys(t, o, "a", "b", "c", "d")
	})

	t.Run("unknown key", func(t *testing.T) {
		o := newFour(t)
		if err := o.Move("a", "missing", PositionAfter); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Move error = %v, want ErrInvalid", err)
		}
		assertKeys(t, o, "a", "b", "c", "d")
	})

	t.Run("unknown anchor", func(t *testing.T) {
		o := newFour(t)
		if err := o.Move("missing", "a", PositionAfter); !errors.Is(err, ErrUnknownAnchor) {
			t.Fatalf("Move error = %v, want ErrUnknownAnchor", err)
		}
		assertKeys(t, o, "a", "b", "c", "d")
	})

	t.Run("invalid position", func(t *testing.T) {
		o := newFour(t)
		if err := o.Move("a", "b", Position(0)); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Move error = %v, want ErrInvalid", err)
		}
		assertKeys(t, o, "a", "b", "c", "d")
	})
}

func TestObjectDelete(t *testing.T) {
	o := NewObject[int]()
	for i, key := range []string{"a", "b", "c"} {
		mustSet(t, o, key, i)
	}

	if got, ok := o.Delete("b"); !ok || got != 1 {
		t.Fatalf("Delete(%q) = %d, %v, want 1, true", "b", got, ok)
	}
	assertKeys(t, o, "a", "c")
	if _, ok := o.Get("b"); ok {
		t.Fatal("Get reported a deleted member")
	}
	if got, ok := o.Delete("b"); ok || got != 0 {
		t.Fatalf("second Delete(%q) = %d, %v, want 0, false", "b", got, ok)
	}
	if got := o.Len(); got != 2 {
		t.Fatalf("Len() = %d, want 2", got)
	}

	// A key deleted and set again appends at the end.
	mustSet(t, o, "b", 10)
	assertKeys(t, o, "a", "c", "b")
}

func TestObjectKeysReturnsCopy(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "a", 1)
	mustSet(t, o, "b", 2)

	keys := o.Keys()
	keys[0] = "changed"

	assertKeys(t, o, "a", "b")
}

func TestObjectAllIteratesSnapshot(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "a", 1)
	mustSet(t, o, "b", 2)
	mustSet(t, o, "c", 3)

	gotOrder := make([]string, 0, 3)
	gotValues := make(map[string]int, 3)
	for key, value := range o.All() {
		gotOrder = append(gotOrder, key)
		gotValues[key] = value
		if key == "a" {
			// Mutating during iteration must not be observed and must not
			// leave the index inconsistent.
			if _, ok := o.Delete("b"); !ok {
				t.Fatal("Delete during iteration failed")
			}
			mustSet(t, o, "d", 4)
			if err := o.Set("c", 30); err != nil {
				t.Fatalf("Set during iteration: %v", err)
			}
		}
	}

	if want := []string{"a", "b", "c"}; !slices.Equal(gotOrder, want) {
		t.Fatalf("All() visited %v, want %v", gotOrder, want)
	}
	if gotValues["c"] != 3 {
		t.Fatalf("All() observed the updated value %d, want the snapshot value 3", gotValues["c"])
	}
	assertKeys(t, o, "a", "c", "d")
	for _, key := range []string{"a", "c", "d"} {
		if _, ok := o.Get(key); !ok {
			t.Fatalf("Get(%q) after the iteration reported no member", key)
		}
	}
}

func TestObjectAllEarlyBreak(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "a", 1)
	mustSet(t, o, "b", 2)

	visited := 0
	for range o.All() {
		visited++
		break
	}
	if visited != 1 {
		t.Fatalf("visited %d members, want 1", visited)
	}
	assertKeys(t, o, "a", "b")
}

func TestObjectClone(t *testing.T) {
	o := NewObject[int]()
	mustSet(t, o, "a", 1)
	mustSet(t, o, "b", 2)

	clone := o.Clone()
	mustSet(t, clone, "c", 3)
	if err := clone.Set("a", 10); err != nil {
		t.Fatalf("Set on clone: %v", err)
	}
	if _, ok := clone.Delete("b"); !ok {
		t.Fatal("Delete on clone failed")
	}

	assertKeys(t, o, "a", "b")
	if got, ok := o.Get("a"); !ok || got != 1 {
		t.Fatalf("original a = %d, %v, want 1, true", got, ok)
	}
	assertKeys(t, clone, "a", "c")
	if got, ok := clone.Get("a"); !ok || got != 10 {
		t.Fatalf("clone a = %d, %v, want 10, true", got, ok)
	}
	if _, ok := clone.Get("b"); ok {
		t.Fatal("clone retained a deleted member")
	}

	empty := NewObject[int]()
	emptyClone := empty.Clone()
	if emptyClone == empty {
		t.Fatal("Clone returned the original object")
	}
	if !emptyClone.IsZero() {
		t.Fatal("Clone of an empty object is not empty")
	}
}

// TestObjectOperationsMatchModel exercises the index and the entry slice
// together with a deterministic sequence of valid operations, comparing every
// result against a plain slice of keys.
func TestObjectOperationsMatchModel(t *testing.T) {
	var o Object[int]
	var model []string
	values := make(map[string]int)
	keys := []string{"a", "b", "c", "d", "e", "f"}

	state := uint32(1)
	next := func(n int) int {
		state = state*1103515245 + 12345
		return int((state >> 16) % uint32(n))
	}
	value := 0

	for step := range 400 {
		switch next(4) {
		case 0: // Set, updating or appending.
			key := keys[next(len(keys))]
			if err := o.Set(key, step); err != nil {
				t.Fatalf("step %d: Set(%q): %v", step, key, err)
			}
			if !slices.Contains(model, key) {
				model = append(model, key)
			}
			values[key] = step
		case 1: // Insert beside an existing anchor with an absent key.
			if len(model) == 0 {
				continue
			}
			anchor := model[next(len(model))]
			key := absentKey(keys, values, next(len(keys)))
			if key == "" {
				continue
			}
			position := PositionBefore
			if next(2) == 1 {
				position = PositionAfter
			}
			var err error
			if position == PositionBefore {
				err = o.InsertBefore(anchor, key, step)
			} else {
				err = o.InsertAfter(anchor, key, step)
			}
			if err != nil {
				t.Fatalf("step %d: insert %q beside %q: %v", step, key, anchor, err)
			}
			at := slices.Index(model, anchor)
			if position == PositionAfter {
				at++
			}
			model = slices.Insert(model, at, key)
			values[key] = step
		case 2: // Move an existing key beside a different anchor.
			if len(model) < 2 {
				continue
			}
			key := model[next(len(model))]
			anchor := model[next(len(model))]
			if key == anchor {
				continue
			}
			position := PositionBefore
			if next(2) == 1 {
				position = PositionAfter
			}
			if err := o.Move(anchor, key, position); err != nil {
				t.Fatalf("step %d: Move(%q, %q): %v", step, anchor, key, err)
			}
			model = moveInModel(model, anchor, key, position)
		case 3: // Delete an existing key.
			if len(model) == 0 {
				continue
			}
			key := model[next(len(model))]
			if _, ok := o.Delete(key); !ok {
				t.Fatalf("step %d: Delete(%q) reported no member", step, key)
			}
			model = slices.DeleteFunc(model, func(k string) bool { return k == key })
			delete(values, key)
		}

		if got, want := o.Len(), len(model); got != want {
			t.Fatalf("step %d: Len() = %d, want %d", step, got, want)
		}
		if got := o.Keys(); !slices.Equal(got, model) {
			t.Fatalf("step %d: Keys() = %v, want %v", step, got, model)
		}
		for _, key := range model {
			if got, ok := o.Get(key); !ok || got != values[key] {
				t.Fatalf("step %d: Get(%q) = %d, %v, want %d, true", step, key, got, ok, values[key])
			}
		}
		value = step
	}

	// The clone must carry the same order and values and stay independent.
	clone := o.Clone()
	if got := clone.Keys(); !slices.Equal(got, model) {
		t.Fatalf("clone Keys() = %v, want %v", got, model)
	}
	mustSet(t, clone, "clone-only", value)
	if got, want := o.Len(), len(model); got != want {
		t.Fatalf("original Len() = %d after cloning, want %d", got, want)
	}
}

func absentKey(keys []string, present map[string]int, start int) string {
	for i := range keys {
		key := keys[(start+i)%len(keys)]
		if _, ok := present[key]; !ok {
			return key
		}
	}
	return ""
}

func moveInModel(model []string, anchor, key string, position Position) []string {
	from := slices.Index(model, key)
	moved := model[from]
	model = slices.Delete(model, from, from+1)
	at := slices.Index(model, anchor)
	if position == PositionAfter {
		at++
	}
	return slices.Insert(model, at, moved)
}
