package btree

import (
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
)

type result[T comparable] struct {
	k  T
	ok bool
}

func pair[T comparable](k T, ok bool) result[T] { return result[T]{k, ok} }
func same[T comparable](t *testing.T, a, b T) {
	t.Helper()
	if a != b {
		t.Fatalf("got %v; want %v", a, b)
	}
}
func collect[T any](run func(ItemIteratorG[T]), limit int) (out []T) {
	run(func(k T) bool { out = append(out, k); return len(out) < limit })
	return
}
func ranges[T Ordered](s methods[T], a, b T) []func(ItemIteratorG[T]) {
	return []func(ItemIteratorG[T]){s.Ascend, s.Descend, func(f ItemIteratorG[T]) { s.AscendRange(a, b, f) }, func(f ItemIteratorG[T]) { s.DescendRange(b, a, f) }, func(f ItemIteratorG[T]) { s.AscendLessThan(a, f) }, func(f ItemIteratorG[T]) { s.AscendGreaterOrEqual(a, f) }, func(f ItemIteratorG[T]) { s.DescendLessOrEqual(b, f) }, func(f ItemIteratorG[T]) { s.DescendGreaterThan(b, f) }}
}
func checkRanges[T Ordered](t *testing.T, x, y methods[T], a, b T, limit int) {
	t.Helper()
	xr, yr := ranges(x, a, b), ranges(y, a, b)
	for i := range xr {
		got, want := collect(xr[i], limit), collect(yr[i], limit)
		if !slices.Equal(got, want) {
			t.Fatalf("range %d (%v,%v) limit %d: %v != %v", i, a, b, limit, got, want)
		}
	}
}
func compare[T integer](t *testing.T, seed uint64, anchor T) {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 7))
	x, y := NewOrderedG[T](8), reference[T](8)
	edges := []T{0, 1, anchor, anchor - 1, anchor + 1, ^T(0)}
	for _, n := range []uint64{63, 64, 65, 4095, 4096, 4097, bandSize - 1, bandSize, bandSize + 1, 1 << 63, 1<<63 - 1, last} {
		edges = append(edges, T(n), anchor+T(n), anchor-T(n))
	}
	key := func() T {
		switch r.IntN(4) {
		case 0:
			return T(r.Uint64())
		case 1:
			return anchor + T(r.IntN(bandSize))
		default:
			return edges[r.IntN(len(edges))]
		}
	}
	x.ReplaceOrInsert(anchor)
	y.ReplaceOrInsert(anchor)
	for i := 0; i < 3000; i++ {
		k := key()
		switch r.IntN(12) {
		case 0, 1, 2, 3, 4:
			same(t, pair(x.ReplaceOrInsert(k)), pair(y.ReplaceOrInsert(k)))
		case 5, 6:
			same(t, pair(x.Delete(k)), pair(y.Delete(k)))
		case 7:
			same(t, pair(x.DeleteMin()), pair(y.DeleteMin()))
		case 8:
			same(t, pair(x.DeleteMax()), pair(y.DeleteMax()))
		case 9:
			if i%199 == 0 {
				x.Clear(i%2 == 0)
				y.Clear(i%2 == 0)
			}
		case 10:
			if i%17 == 0 {
				a, b := x.Clone(), y.Clone()
				a.ReplaceOrInsert(k)
				b.ReplaceOrInsert(k)
				a.DeleteMin()
				b.DeleteMin()
				checkRanges(t, a, b, k, anchor, math.MaxInt)
			}
		}
		same(t, pair(x.Get(k)), pair(y.Get(k)))
		same(t, x.Has(k), y.Has(k))
		same(t, x.Len(), y.Len())
		same(t, pair(x.Min()), pair(y.Min()))
		same(t, pair(x.Max()), pair(y.Max()))
		if i%31 == 0 {
			checkRanges(t, x, y, k, key(), 1+r.IntN(5))
			checkRanges(t, x, y, k, key(), math.MaxInt)
		}
	}
	checkRanges(t, x, y, anchor, anchor, math.MaxInt)
}
func TestIntegerFamilies(t *testing.T) {
	compare(t, 1, int(-4))
	compare(t, 2, int8(-128))
	compare(t, 3, int16(-1))
	compare(t, 4, int32(math.MaxInt32))
	compare(t, 5, int64(math.MinInt64))
	compare(t, 6, uint(41))
	compare(t, 7, uint8(255))
	compare(t, 8, uint16(65535))
	compare(t, 9, uint32(bandSize))
	compare(t, 10, uint64(last))
}
func FuzzIndex(f *testing.F) {
	f.Add(uint64(47), uint64(bandSize))
	f.Add(uint64(0), last)
	f.Fuzz(func(t *testing.T, seed, anchor uint64) { compare(t, seed, anchor) })
}
func TestStopAcrossPartitions(t *testing.T) {
	x, y := NewOrderedG[int64](2), reference[int64](2)
	ks := []int64{471, 0, 2, 63, 64, 4095, 4096, 1<<20 - 1, 1 << 20, 1<<20 + 1, math.MaxInt64, -1, -2, -100, math.MinInt64}
	for _, k := range ks {
		x.ReplaceOrInsert(k)
		y.ReplaceOrInsert(k)
	}
	for _, a := range ks {
		for _, b := range ks {
			for limit := 1; limit <= len(ks)+1; limit++ {
				checkRanges(t, x, y, a, b, limit)
			}
		}
	}
	for _, recycle := range []bool{true, false} {
		x.Clear(recycle)
		y.Clear(recycle)
		same(t, x.Len(), 0)
		same(t, pair(x.DeleteMax()), pair(y.DeleteMax()))
		same(t, pair(x.DeleteMin()), pair(y.DeleteMin()))
		x.ReplaceOrInsert(-10)
		y.ReplaceOrInsert(-10)
		checkRanges(t, x, y, -10, 0, 4)
	}
}
func TestIndependentClones(t *testing.T) {
	x := NewOrderedG[int](4)
	for _, k := range []int{0, -1, 1 << 25, 64} {
		x.ReplaceOrInsert(k)
	}
	v := x.Clone()
	var wg sync.WaitGroup
	for i, s := range []*BTreeG[int]{x, v} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 4096; j++ {
				s.ReplaceOrInsert(i*4096 + j)
				s.ReplaceOrInsert(-65536 - i*4096 - j)
				s.ReplaceOrInsert(1<<25 + i*4096 + j)
			}
		}()
	}
	wg.Wait()
	same(t, x.Has(8191), false)
	same(t, v.Has(4095), false)
	same(t, x.Has(-65537), true)
	same(t, v.Has(-65537), false)
}
func TestFallback(t *testing.T) {
	type row struct {
		id      int
		payload string
	}
	s := NewWithFreeListG(3, func(a, b row) bool { return a.id < b.id }, NewFreeListG[row](4))
	s.ReplaceOrInsert(row{2, "old"})
	same(t, pair(s.ReplaceOrInsert(row{2, "new"})), pair(row{2, "old"}, true))
	v := s.Clone()
	s.Clear(true)
	same(t, pair(v.Get(row{id: 2})), pair(row{2, "new"}, true))
	type named int
	n := NewOrderedG[named](8)
	n.ReplaceOrInsert(1)
	same(t, n.Has(1), true)
	var z BTreeG[int]
	same(t, z.Len(), 0)
	same(t, pair(z.Get(8)), pair(0, false))
	for _, mk := range []func(){func() { NewOrderedG[int](1) }, func() { NewOrderedG[string](0) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("invalid degree accepted")
				}
			}()
			mk()
		}()
	}
}
