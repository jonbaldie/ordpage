package btree

import (
	ref "github.com/google/btree/internal/reference"

	"math/bits"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

type trace struct {
	insert, probe, remove []uint64
	want                  counts
}
type counts struct {
	added, hits, deleted, scanned int
	digest                        uint64
}

func (c *counts) visit(v uint64) bool {
	c.scanned++
	c.digest = bits.RotateLeft64(c.digest, 7) ^ v
	return true
}
func workload(shape string) trace {
	const n = 1 << 17
	r := rand.New(rand.NewPCG(17, 91))
	var randomKeys []uint64
	if shape == "random64" {
		prng := rand.New(rand.NewPCG(8765, 19))
		seen := make(map[uint64]bool, 2*n)
		for len(randomKeys) < 2*n {
			k := prng.Uint64()
			if !seen[k] {
				seen[k] = true
				randomKeys = append(randomKeys, k)
			}
		}
	}
	encode := func(i int) uint64 {
		if randomKeys != nil {
			return randomKeys[i]
		}
		k := uint64(i)
		if shape == "sparse" {
			k *= 0x9e3779b97f4a7c15
		}
		return k + (1 << 40)
	}
	var w trace
	for _, i := range r.Perm(2 * n)[:n] {
		w.insert = append(w.insert, encode(i))
	}
	for _, i := range r.Perm(2 * n) {
		w.probe = append(w.probe, encode(i))
	}
	w.remove = w.insert[:n/8]
	ordered := slices.Clone(w.insert[n/8:])
	slices.Sort(ordered)
	w.want = counts{added: n, hits: n, deleted: n / 8}
	for _, k := range ordered {
		w.want.visit(k)
	}
	return w
}

type pointOps interface {
	ReplaceOrInsert(uint64) (uint64, bool)
	Has(uint64) bool
	Delete(uint64) (uint64, bool)
}

func run(s pointOps, scan func(*counts), w trace) counts {
	var c counts
	for _, k := range w.insert {
		if _, found := s.ReplaceOrInsert(k); !found {
			c.added++
		}
	}
	for _, k := range w.probe {
		if s.Has(k) {
			c.hits++
		}
	}
	for _, k := range w.remove {
		if v, ok := s.Delete(k); ok && v == k {
			c.deleted++
		}
	}
	scan(&c)
	return c
}
func BenchmarkCycle(b *testing.B) {
	for _, shape := range []string{"clustered", "sparse", "random64"} {
		b.Run(shape, func(b *testing.B) {
			w := workload(shape)
			for _, d := range []int{2, 4, 8, 16, 32, 64, 128, 256, 512, 1024} {
				b.Run("google-"+strconv.Itoa(d), func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						s := ref.NewOrderedG[uint64](d)
						if c := run(s, func(c *counts) { s.Ascend(c.visit) }, w); c != w.want {
							b.Fatal(c, w.want)
						}
					}
				})
			}
			b.Run("ordpage", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					s := NewOrderedG[uint64](32)
					if c := run(s, func(c *counts) { s.Ascend(c.visit) }, w); c != w.want {
						b.Fatal(c, w.want)
					}
				}
			})
		})
	}
}
