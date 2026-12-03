package btree

import (
	"sync"
	"testing"
)

func TestCopyBeforeUseAndAfterClear(t *testing.T) {
	for _, mk := range []func() *BTreeG[int]{func() *BTreeG[int] { return NewOrderedG[int](2) }, func() *BTreeG[int] { return NewG(2, Less[int]()) }, func() *BTreeG[int] { return NewWithFreeListG(4, Less[int](), NewFreeListG[int](5)) }} {
		a := mk()
		for _, cleared := range []bool{false, true} {
			if cleared {
				a.ReplaceOrInsert(7)
				a.Clear(true)
			}
			b := *a
			b.ReplaceOrInsert(7)
			same(t, a.Has(7), false)
			a.ReplaceOrInsert(11)
			same(t, b.Has(11), false)
		}
	}
}
func TestLastBandDrainAndReanchor(t *testing.T) {
	x, y := NewOrderedG[uint64](4), reference[uint64](4)
	for _, anchor := range []uint64{last, bandSize, 0} {
		for _, k := range []uint64{anchor, last, last - 1, last - 63, last - 4095, last - bandSize, 0, 1} {
			x.ReplaceOrInsert(k)
			y.ReplaceOrInsert(k)
		}
		checkRanges(t, x, y, uint64(0), last, 20)
		checkRanges(t, x, y, last-4095, last, 20)
		for x.Len() > 0 {
			same(t, pair(x.DeleteMax()), pair(y.DeleteMax()))
		}
		same(t, y.Len(), 0)
	}
}
func TestConcurrentReadAndCloneClear(t *testing.T) {
	s := NewOrderedG[uint64](2)
	for _, k := range []uint64{1 << 32, 1<<32 + 1, last, 0} {
		s.ReplaceOrInsert(k)
	}
	c := s.Clone()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 1000 {
				if !s.Has(last) || len(collect(s.Ascend, 10)) != 4 {
					t.Error("lost key")
					return
				}
			}
		}()
	}
	c.Delete(last)
	c.Clear(true)
	c.ReplaceOrInsert(10)
	wg.Wait()
	same(t, s.Len(), 4)
	same(t, s.Has(10), false)
}
