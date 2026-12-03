package btree

import (
	"sync"
	"testing"
)

func TestLazyPageClonesAndRecycling(t *testing.T) {
	x := NewOrderedG[uint64](4)
	for _, k := range []uint64{0, 4096, last} {
		x.ReplaceOrInsert(k)
	}
	y := x.Clone()
	a, b := x.hot.(*band[uint64]), y.hot.(*band[uint64])
	if a.directory != b.directory {
		t.Fatal("clone copied directory eagerly")
	}
	x.ReplaceOrInsert(1)
	if a.pages[0] == b.pages[0] || a.pages[1] != b.pages[1] || y.Has(1) {
		t.Fatal("write did not detach exactly its own page")
	}
	p := a.pages[0]
	x.Clear(true)
	x.ReplaceOrInsert(83)
	if x.hot.(*band[uint64]).pages[0] != p {
		t.Fatal("owned bitmap page not reused")
	}
	for _, k := range []uint64{0, 4096, last} {
		if !y.Has(k) {
			t.Fatalf("lost shared key %d", k)
		}
	}
	if x.Has(0) || x.Has(last) {
		t.Fatal("recycled stale key")
	}
	y.Clear(false)
	if !x.Has(83) {
		t.Fatal("clear leaked across clone")
	}
}
func TestClonePoolRaces(t *testing.T) {
	base := NewOrderedG[int](4)
	for i := 0; i < 256; i++ {
		base.ReplaceOrInsert(i * 4096)
	}
	var wg sync.WaitGroup
	for range 8 {
		s := base.Clone()
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 30 {
				for j := 0; j < 100; j++ {
					s.ReplaceOrInsert(j*4096 + 1)
					s.ReplaceOrInsert(-j - 1)
				}
				s.Clear(true)
			}
		}()
	}
	wg.Wait()
	if base.Len() != 256 || base.Has(1) {
		t.Fatal("cloned writer affected source")
	}
}
