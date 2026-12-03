package btree

import (
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"
)

func promoted(t *testing.T) (*BTreeG[uint64], oracle[uint64]) {
	t.Helper()
	x, y := NewOrderedG[uint64](8), reference[uint64](8)
	for i := 0; i < promotionSize+12; i++ {
		k := uint64(i) * 0x9e3779b97f4a7c15
		x.ReplaceOrInsert(k)
		y.ReplaceOrInsert(k)
	}
	if !x.hot.(*band[uint64]).outliers.indexed {
		t.Fatal("did not exercise promotion")
	}
	return x, y
}
func TestSparseSpillTransitions(t *testing.T) {
	x, y := promoted(t)
	r := rand.New(rand.NewPCG(223, 41))
	bins := []uint64{0, 1 << 60, 1 << 61, last &^ suffixMask, bandSize}
	for round := 0; round < 4; round++ {
		for _, anchor := range bins {
			for _, off := range r.Perm(80) {
				k := anchor + uint64(off)
				same(t, pair(x.ReplaceOrInsert(k)), pair(y.ReplaceOrInsert(k)))
				same(t, pair(x.ReplaceOrInsert(k)), pair(y.ReplaceOrInsert(k)))
			}
			for _, a := range []uint64{anchor, anchor + 1, anchor + 64} {
				checkRanges(t, x, y, a, anchor+77, 3)
				checkRanges(t, x, y, a, anchor+79, 10000)
			}
			for _, off := range r.Perm(80) {
				k := anchor + uint64(off)
				same(t, pair(x.Delete(k)), pair(y.Delete(k)))
				same(t, x.Has(k), false)
				same(t, pair(x.Get(k)), pair(y.Get(k)))
			}
			same(t, x.Len(), y.Len())
			checkRanges(t, x, y, anchor, anchor+79, 10000)
		}
	}
}
func TestLatePromotionAfterClone(t *testing.T) {
	x := NewOrderedG[uint64](8)
	x.ReplaceOrInsert(0)
	for i := 0; i < promotionSize+32; i++ {
		x.ReplaceOrInsert(bandSize + uint64(i))
	}
	y := x.Clone()
	for i := 1; i <= 3; i++ {
		k := uint64(i) << 60
		y.ReplaceOrInsert(k)
		if x.Has(k) || !y.Has(k) {
			t.Fatal("clone lost independence during promotion")
		}
	}
	if !y.hot.(*band[uint64]).outliers.indexed || x.hot.(*band[uint64]).outliers.indexed {
		t.Fatal("expected only clone to promote")
	}
	for i := 0; i < promotionSize+32; i++ {
		k := bandSize + uint64(i)
		if !x.Has(k) || !y.Has(k) {
			t.Fatalf("lost sampled key %d", k)
		}
	}
	x.Clear(true)
	if y.Len() != promotionSize+36 {
		t.Fatal(y.Len())
	}
}

func TestSparseClones(t *testing.T) {
	x, y := promoted(t)
	k := uint64(1) << 61
	for i := range 60 {
		x.ReplaceOrInsert(k + uint64(i))
		y.ReplaceOrInsert(k + uint64(i))
	}
	want := collect(y.Ascend, 10000)
	var wg sync.WaitGroup
	for i := range 5 {
		s := x.Clone()
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 60 {
				s.Delete(k + uint64(j))
				s.ReplaceOrInsert(k + uint64(j+80+i))
			}
			for j := range 60 {
				if s.Has(k+uint64(j)) || !s.Has(k+uint64(j+80+i)) {
					t.Errorf("wrong clone %d key %d", i, j)
					return
				}
			}
			s.Clear(i%2 == 0)
			s.ReplaceOrInsert(last)
		}()
	}
	wg.Wait()
	if !slices.Equal(collect(x.Ascend, 10000), want) {
		t.Fatal("shared bucket changed")
	}
}
func BenchmarkCallbackFloor(b *testing.B) {
	for _, name := range []string{"google", "ordpage"} {
		b.Run(name, func(b *testing.B) {
			var s methods[uint64] = reference[uint64](64)
			if name == "ordpage" {
				s = NewOrderedG[uint64](32)
			}
			s.ReplaceOrInsert(42)
			for b.Loop() {
				calls := 0
				s.Ascend(func(k uint64) bool {
					if k != 42 {
						b.Fatal(k)
					}
					calls++
					time.Sleep(20 * time.Millisecond)
					return false
				})
				if calls != 1 {
					b.Fatal(calls)
				}
			}
		})
	}
}
