package btree

import (
	"slices"
	"testing"
)

func TestBenchmarkAnswers(t *testing.T) {
	for _, shape := range []string{"clustered", "sparse", "random64"} {
		w := workload(shape)
		present := make(map[uint64]bool, len(w.insert))
		for _, k := range w.insert {
			present[k] = true
		}
		want := slices.Clone(w.insert[len(w.remove):])
		slices.Sort(want)
		for _, s := range []methods[uint64]{NewOrderedG[uint64](32), reference[uint64](32), reference[uint64](64), reference[uint64](256)} {
			for _, k := range w.insert {
				same(t, pair(s.ReplaceOrInsert(k)), pair(uint64(0), false))
			}
			for _, k := range w.probe {
				same(t, s.Has(k), present[k])
			}
			for _, k := range w.remove {
				same(t, pair(s.Delete(k)), pair(k, true))
			}
			if !slices.Equal(collect(s.Ascend, len(want)+1), want) {
				t.Fatal("scan differs from sorted survivors")
			}
		}
	}
}
