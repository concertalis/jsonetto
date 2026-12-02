package jsonetto

import (
	jsonv2 "encoding/json/v2"
	"slices"
	"strconv"
	"testing"
)

// Sinks keep the benchmark results observable to the compiler.
var (
	benchInt        int
	benchBytes      []byte
	benchEntrySlice []entry[int]
)

func benchKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = "k" + strconv.Itoa(i)
	}
	return keys
}

func benchObject(n int) *Object[int] {
	keys := benchKeys(n)
	o := &Object[int]{
		entries: make([]entry[int], 0, n),
		index:   make(map[string]int, n),
	}
	for i, key := range keys {
		o.entries = append(o.entries, entry[int]{key: key, value: i})
		o.index[key] = i
	}
	return o
}

func benchMap(n int) map[string]int {
	m := make(map[string]int, n)
	for i, key := range benchKeys(n) {
		m[key] = i
	}
	return m
}

func benchEntries(n int) []entry[int] {
	entries := make([]entry[int], n)
	for i := range entries {
		entries[i] = entry[int]{key: "k" + strconv.Itoa(i), value: i}
	}
	return entries
}

func BenchmarkObjectLookup(b *testing.B) {
	o := benchObject(1000)
	b.ReportAllocs()
	for b.Loop() {
		benchInt, _ = o.Get("k999")
	}
}

func BenchmarkMapLookup(b *testing.B) {
	m := benchMap(1000)
	b.ReportAllocs()
	for b.Loop() {
		benchInt = m["k999"]
	}
}

func BenchmarkSliceLookup(b *testing.B) {
	entries := benchEntries(1000)
	b.ReportAllocs()
	for b.Loop() {
		for _, e := range entries {
			if e.key == "k999" {
				benchInt = e.value
				break
			}
		}
	}
}

func BenchmarkObjectAppend(b *testing.B) {
	keys := benchKeys(100)
	b.ReportAllocs()
	for b.Loop() {
		o := &Object[int]{
			entries: make([]entry[int], 0, len(keys)),
			index:   make(map[string]int, len(keys)),
		}
		for i, key := range keys {
			if err := o.Set(key, i); err != nil {
				b.Fatalf("Set(%q): %v", key, err)
			}
		}
	}
}

func BenchmarkMapAppend(b *testing.B) {
	keys := benchKeys(100)
	b.ReportAllocs()
	for b.Loop() {
		m := make(map[string]int, len(keys))
		for i, key := range keys {
			m[key] = i
		}
	}
}

func BenchmarkSliceAppend(b *testing.B) {
	keys := benchKeys(100)
	b.ReportAllocs()
	var entries []entry[int]
	for b.Loop() {
		entries = make([]entry[int], 0, len(keys))
		for i, key := range keys {
			entries = append(entries, entry[int]{key: key, value: i})
		}
	}
	benchEntrySlice = entries
}

func BenchmarkObjectDelete(b *testing.B) {
	o := benchObject(1000)
	b.ReportAllocs()
	for b.Loop() {
		value, ok := o.Delete("k500")
		if !ok {
			b.Fatal("Delete reported no member")
		}
		if err := o.InsertAfter("k499", "k500", value); err != nil {
			b.Fatalf("InsertAfter: %v", err)
		}
	}
}

func BenchmarkMapDelete(b *testing.B) {
	m := benchMap(1000)
	b.ReportAllocs()
	for b.Loop() {
		value, ok := m["k500"]
		if !ok {
			b.Fatal("missing member")
		}
		delete(m, "k500")
		m["k500"] = value
	}
}

func BenchmarkSliceDelete(b *testing.B) {
	entries := benchEntries(1000)
	b.ReportAllocs()
	for b.Loop() {
		value := entries[500]
		copy(entries[500:], entries[501:])
		entries = entries[:999]
		entries = slices.Insert(entries, 500, value)
	}
}

func BenchmarkObjectMarshal(b *testing.B) {
	o := benchObject(100)
	b.ReportAllocs()
	for b.Loop() {
		out, err := jsonv2.Marshal(&o)
		if err != nil {
			b.Fatalf("Marshal: %v", err)
		}
		benchBytes = out
	}
}

func BenchmarkMapMarshal(b *testing.B) {
	m := benchMap(100)
	b.ReportAllocs()
	for b.Loop() {
		out, err := jsonv2.Marshal(m)
		if err != nil {
			b.Fatalf("Marshal: %v", err)
		}
		benchBytes = out
	}
}

func BenchmarkObjectUnmarshal(b *testing.B) {
	data, err := jsonv2.Marshal(benchObject(100))
	if err != nil {
		b.Fatalf("fixture: %v", err)
	}
	b.ReportAllocs()
	for b.Loop() {
		var o Object[int]
		if err := jsonv2.Unmarshal(data, &o); err != nil {
			b.Fatalf("Unmarshal: %v", err)
		}
	}
}

func BenchmarkMapUnmarshal(b *testing.B) {
	data, err := jsonv2.Marshal(benchMap(100))
	if err != nil {
		b.Fatalf("fixture: %v", err)
	}
	b.ReportAllocs()
	for b.Loop() {
		var m map[string]int
		if err := jsonv2.Unmarshal(data, &m); err != nil {
			b.Fatalf("Unmarshal: %v", err)
		}
	}
}
