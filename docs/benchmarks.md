# Benchmarks

These numbers come from one run of the repository's own benchmarks on the
machine below. They are measurements, not guarantees: a different CPU, Go
release or workload size will move them.

## Environment

| | |
|---|---|
| Toolchain | `go version go1.27.4 darwin/arm64` |
| GOOS / GOARCH | `darwin` / `arm64` |
| CPU | Apple M4 |
| `GOMAXPROCS` | 10 (the `-10` suffix in the output) |
| Command | `go test -bench . -benchmem .` |
| Benchtime | default, 1s per benchmark, single run |

## Workloads

All benchmarks live in `bench_test.go` in package `jsonetto`.

| Benchmark | Workload |
|---|---|
| `BenchmarkObjectLookup` | 1000-member `Object[int]`, `Get("k999")` for the last member |
| `BenchmarkMapLookup` | 1000-entry `map[string]int`, same key |
| `BenchmarkSliceLookup` | 1000 `entry` values, linear scan for the last key |
| `BenchmarkObjectAppend` | 100 `Set` calls into a fresh object with preallocated storage |
| `BenchmarkMapAppend` | 100 assignments into a fresh, preallocated map |
| `BenchmarkSliceAppend` | 100 appends into a fresh, preallocated entry slice |
| `BenchmarkObjectDelete` | 1000-member object, delete the middle key and reinsert it beside `k499` |
| `BenchmarkMapDelete` | 1000-entry map, delete and restore the same key |
| `BenchmarkSliceDelete` | 1000 entries, delete the middle entry and insert it back at the same index |
| `BenchmarkObjectMarshal` | 100-member object through `jsonv2.Marshal` |
| `BenchmarkMapMarshal` | 100-entry map through `jsonv2.Marshal` |
| `BenchmarkObjectUnmarshal` | 100-member JSON object into `Object[int]` |
| `BenchmarkMapUnmarshal` | the same JSON object into `map[string]int` |

## Raw results

```text
goos: darwin
goarch: arm64
pkg: github.com/concertalis/jsonetto
cpu: Apple M4
BenchmarkObjectLookup-10       	211337694	         5.695 ns/op	       0 B/op	       0 allocs/op
BenchmarkMapLookup-10          	193226536	         6.180 ns/op	       0 B/op	       0 allocs/op
BenchmarkSliceLookup-10        	 2724825	       419.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkObjectAppend-10       	  624331	      1909 ns/op	    6232 B/op	       5 allocs/op
BenchmarkMapAppend-10          	 1000000	      1117 ns/op	    3496 B/op	       3 allocs/op
BenchmarkSliceAppend-10        	 3571711	       329.8 ns/op	    2688 B/op	       1 allocs/op
BenchmarkObjectDelete-10       	   74390	     16179 ns/op	       0 B/op	       0 allocs/op
BenchmarkMapDelete-10          	51410209	        23.11 ns/op	       0 B/op	       0 allocs/op
BenchmarkSliceDelete-10        	 4158520	       250.1 ns/op	       0 B/op	       0 allocs/op
BenchmarkObjectMarshal-10      	   85939	     14707 ns/op	   11164 B/op	     220 allocs/op
BenchmarkMapMarshal-10         	  294753	      4022 ns/op	     928 B/op	       4 allocs/op
BenchmarkObjectUnmarshal-10    	    66213	     21435 ns/op	   25314 B/op	     339 allocs/op
BenchmarkMapUnmarshal-10       	  132330	      9239 ns/op	    7219 B/op	      86 allocs/op
PASS
ok  	github.com/concertalis/jsonetto	15.744s
```

## Storage layouts

A plain map gives O(1) average lookup but no order: it cannot recover insertion
order, and `encoding/json/v2` does not promise a stable member order for maps
unless determinism is requested, which sorts. A plain entry slice keeps order
and appends in O(1) amortised time, but a lookup scans the members, so the
1000-member hit costs 419.7 ns here and grows with the object. An entry slice
plus a `map[string]int` index keeps one ordered representation and one
authoritative position map: lookup goes through the map, iteration walks the
slice, and no sort is needed to emit insertion order.

The measurements show the trade. Lookup is 5.695 ns against 6.180 ns for the
bare map and 419.7 ns for the slice scan, so the index is effectively free on
the operation it exists to serve. Append costs 19 ns per member against 11 ns
for the bare map, because each `Set` maintains both structures. Structural
edits are the weak point: deleting and restoring a middle member of a
1000-member object costs 16.2 µs against 23 ns for a map, because the index
must be rebuilt for the shifted entries (a slice-only delete shifts memory in
250 ns but cannot answer a key lookup). Rendering pays a per-member dispatch
into `encoding/json/v2`, so 100 members marshal in 14.7 µs against 4.0 µs for a
map, and unmarshal in 21.4 µs against 9.2 µs.

The layout wins on the requirement rather than on every row. Both consumers
need a key lookup *and* source or insertion order; no single map or slice
provides both without either losing order or scanning. Duplicating a map and a
key slice would store every key twice and require keeping them synchronised.
The entry slice plus index stores each key once, makes the ordered walk a
slice traversal, and confines the cost to the operations that must shift
members. That is the documented O(n) price of `Delete`, `InsertBefore`,
`InsertAfter` and `Move`, not a claim that ordered storage is faster at
everything.

The index rebuild reuses its map with `clear`, so those structural edits do not
allocate a fresh map; the delete benchmark above reports 0 allocs/op while still
paying the O(n) writes. Iteration uses a snapshot, so mutating an object during
`All` cannot corrupt the index even though it costs one copy.
