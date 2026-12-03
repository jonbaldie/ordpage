package btree

import (
	"math/bits"

	"sync"
)

const bandSize = 1 << 20
const last = ^uint64(0)

type integer interface {
	int | int8 | int16 | int32 | int64 | uint | uint8 | uint16 | uint32 | uint64
}
type owner struct{ id byte }
type directory struct {
	owner *owner
	pages [bandSize / 4096]*page
}
type pagePool struct {
	mu    sync.Mutex
	spare []*page
	sides *FreeListG[uint64]
}

func (s *pagePool) take(o *owner) *page {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.spare)
	if n == 0 {
		return &page{owner: o}
	}
	p := s.spare[n-1]
	s.spare[n-1] = nil
	s.spare = s.spare[:n-1]
	*p = page{owner: o}
	return p
}
func (s *pagePool) put(p *page) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.spare) < DefaultFreeListSize {
		s.spare = append(s.spare, p)
	}
}

type page struct {
	owner    *owner
	words    [64]uint64
	occupied uint64
}
type band[T integer] struct {
	base, sign uint64
	degree, n  int
	*directory
	owner    *owner
	pool     *pagePool
	outliers *fringe
}

func (t *band[T]) clone() fastIndex[T] {
	v := *t
	t.owner, v.owner = new(owner), new(owner)
	if v.outliers != nil {
		v.outliers = v.outliers.Clone()
	}
	return &v
}
func (t *band[T]) writable(i uint64) *page {
	if t.directory.owner != t.owner {
		d := *t.directory
		d.owner = t.owner
		t.directory = &d
	}
	p := t.pages[i]
	if p == nil {
		p = t.pool.take(t.owner)
		t.pages[i] = p
	} else if p.owner != t.owner {
		q := *p
		q.owner = t.owner
		p = &q
		t.pages[i] = p
	}
	return p
}
func (t *band[T]) Has(item T) bool {
	k := uint64(item) ^ t.sign
	offset := k - t.base
	if offset >= bandSize {
		return t.outliers != nil && t.outliers.Has(k)
	}
	p := t.pages[offset>>12]
	return p != nil && p.words[(offset>>6)&63]&(1<<(offset&63)) != 0
}
func (t *band[T]) Get(k T) (T, bool) {
	if t.Has(k) {
		return k, true
	}
	return 0, false
}
func (t *band[T]) Len() int { return t.n }
func (t *band[T]) Clear(recycle bool) {
	if recycle {
		if t.directory.owner == t.owner {
			for _, p := range t.pages {
				if p != nil && p.owner == t.owner {
					t.pool.put(p)
				}
			}
		}
		if t.outliers != nil {
			t.outliers.Clear(true)
		}
	}
}
func (t *band[T]) ReplaceOrInsert(item T) (T, bool) {
	k := uint64(item) ^ t.sign
	if t.n == 0 {
		t.base = k &^ (bandSize - 1)
	}
	off := k - t.base
	if off >= bandSize {
		s := &t.outliers
		if *s == nil {
			*s = &fringe{owner: new(owner), spill: NewWithFreeListG(t.degree, Less[uint64](), t.pool.sides)}
		}
		if _, found := (*s).ReplaceOrInsert(k); found {
			return item, true
		}
	} else {
		p := t.writable(off >> 12)
		w := (off >> 6) & 63
		bit := uint64(1) << (off & 63)
		if p.words[w]&bit != 0 {
			return item, true
		}
		p.words[w] |= bit
		p.occupied |= 1 << w
	}
	t.n++
	return 0, false
}
func (t *band[T]) Delete(item T) (T, bool) {
	k := uint64(item) ^ t.sign
	off := k - t.base
	if off >= bandSize {
		s := t.outliers
		if s == nil {
			return 0, false
		}
		if _, ok := s.Delete(k); !ok {
			return 0, false
		}
	} else {
		p := t.pages[off>>12]
		if p == nil {
			return 0, false
		}
		w := (off >> 6) & 63
		bit := uint64(1) << (off & 63)
		if p.words[w]&bit == 0 {
			return 0, false
		}
		p = t.writable(off >> 12)
		p.words[w] &^= bit
		if p.words[w] == 0 {
			p.occupied &^= 1 << w
			if p.occupied == 0 {
				t.pages[off>>12] = nil
				t.pool.put(p)
			}
		}
	}
	t.n--
	return item, true
}
func edge(mask uint64, desc bool) int {
	if desc {
		return 63 - bits.LeadingZeros64(mask)
	}
	return bits.TrailingZeros64(mask)
}
func between(a, b uint64) uint64 { return (last << (a & 63)) & (last >> (63 - (b & 63))) }
func (t *band[T]) scanPages(lo, hi uint64, desc bool, f ItemIteratorG[T]) bool {
	lo -= t.base
	hi -= t.base
	start, end, step := int(lo>>12), int(hi>>12), 1
	if desc {
		start, end, step = end, start, -1
	}
	for i := start; ; i += step {
		p := t.pages[i]
		if p != nil {
			first, final := max(lo, uint64(i)<<12), min(hi, (uint64(i)<<12)|4095)
			ws := p.occupied & between(first>>6, final>>6)
			for ws != 0 {
				w := edge(ws, desc)
				ws &^= 1 << w
				base := (uint64(i) << 12) | (uint64(w) << 6)
				mask := p.words[w] & between(max(first, base), min(final, base|63))
				for mask != 0 {
					b := edge(mask, desc)
					mask &^= 1 << b
					if !f(T((t.base + base + uint64(b)) ^ t.sign)) {
						return false
					}
				}
			}
		}
		if i == end {
			return true
		}
	}
}
func (t *band[T]) walk(lo, hi uint64, desc bool, f ItemIteratorG[T]) {
	if lo > hi || t.n == 0 {
		return
	}
	end := t.base | (bandSize - 1)
	outside := func(lo, hi uint64) bool {
		s := t.outliers
		if s == nil {
			return true
		}
		return s.walk(lo, hi, desc, func(k uint64) bool { return f(T(k ^ t.sign)) })
	}
	if !desc && lo < t.base && !outside(lo, min(hi, t.base-1)) {
		return
	}
	if desc && hi > end && !outside(max(lo, end+1), hi) {
		return
	}
	if hi >= t.base && lo <= end && !t.scanPages(max(lo, t.base), min(hi, end), desc, f) {
		return
	}
	if desc && lo < t.base {
		outside(lo, min(hi, t.base-1))
	}
	if !desc && hi > end {
		outside(max(lo, end+1), hi)
	}
}
func (t *band[T]) Ascend(f ItemIteratorG[T])  { t.walk(0, last, false, f) }
func (t *band[T]) Descend(f ItemIteratorG[T]) { t.walk(0, last, true, f) }
func (t *band[T]) AscendRange(a, b T, f ItemIteratorG[T]) {
	if a < b {
		t.walk(uint64(a)^t.sign, (uint64(b)^t.sign)-1, false, f)
	}
}
func (t *band[T]) DescendRange(a, b T, f ItemIteratorG[T]) {
	if a > b {
		t.walk((uint64(b)^t.sign)+1, uint64(a)^t.sign, true, f)
	}
}
func (t *band[T]) AscendLessThan(b T, f ItemIteratorG[T]) {
	if k := uint64(b) ^ t.sign; k > 0 {
		t.walk(0, k-1, false, f)
	}
}
func (t *band[T]) AscendGreaterOrEqual(a T, f ItemIteratorG[T]) {
	t.walk(uint64(a)^t.sign, last, false, f)
}
func (t *band[T]) DescendLessOrEqual(b T, f ItemIteratorG[T]) { t.walk(0, uint64(b)^t.sign, true, f) }
func (t *band[T]) DescendGreaterThan(a T, f ItemIteratorG[T]) {
	if k := uint64(a) ^ t.sign; k < last {
		t.walk(k+1, last, true, f)
	}
}
func (t *band[T]) extreme(desc bool) (k T, ok bool) {
	t.walk(0, last, desc, func(v T) bool { k, ok = v, true; return false })
	return
}
func (t *band[T]) Min() (T, bool) { return t.extreme(false) }
func (t *band[T]) Max() (T, bool) { return t.extreme(true) }
func (t *band[T]) DeleteMin() (T, bool) {
	if k, ok := t.Min(); ok {
		return t.Delete(k)
	}
	return 0, false
}
func (t *band[T]) DeleteMax() (T, bool) {
	if k, ok := t.Max(); ok {
		return t.Delete(k)
	}
	return 0, false
}
