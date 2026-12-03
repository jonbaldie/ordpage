package btree

import "math/bits"

const promotionSize = 512

const groupShift = 60
const slotBits = 14
const slotCount = 1 << slotBits
const suffixBits = groupShift - slotBits
const suffixMask = uint64(1)<<suffixBits - 1
const extra = uint64(1) << 48
const spillFlag = uint64(1) << 63
const valueMask = extra - 1

func secondary(x uint64) int { return int((x&^spillFlag)>>48) - 1 }

// The low 48 bits store one plus the smallest suffix (zero means empty).
// A one-based offset in bits 48..62 locates a second suffix. Bit 63
// permits further, strictly larger keys in the spill tree.
type group struct {
	owner  *owner
	first  [slotCount]uint64
	used   [slotCount / 64]uint64
	second []uint64
}
type fringe struct {
	groups  [16]*group
	indexed bool
	regions uint16
	spill   *BTreeG[uint64]
	owner   *owner
}

func (s *fringe) Clone() *fringe {
	v := *s
	s.owner, v.owner = new(owner), new(owner)
	v.spill = s.spill.Clone()
	return &v
}
func (s *fringe) writable(i uint64) *group {
	g := s.groups[i]
	if g == nil {
		g = &group{owner: s.owner}
		s.groups[i] = g
	} else if g.owner != s.owner {
		v := *g
		v.owner = s.owner
		if g.second != nil {
			v.second = append([]uint64(nil), g.second...)
		}
		g = &v
		s.groups[i] = g
	}
	return g
}
func (s *fringe) Has(k uint64) bool {
	if !s.indexed {
		return s.spill.Has(k)
	}
	g := s.groups[k>>groupShift]
	if g == nil {
		return false
	}
	i := (k >> suffixBits) & (slotCount - 1)
	x := g.first[i]
	v := (k & suffixMask) + 1
	if x < extra {
		return x == v
	}
	b := g.second[secondary(x)]
	if x&spillFlag != 0 && v > b {
		return s.spill.Has(k)
	}
	return v == x&valueMask || v == b
}
func (s *fringe) sample(k uint64) (uint64, bool) {
	old, found := s.spill.ReplaceOrInsert(k)
	if !found {
		s.regions |= 1 << (k >> groupShift)
		if s.spill.Len() >= promotionSize && bits.OnesCount16(s.regions) >= 4 {
			previous := s.spill
			s.spill = NewWithFreeListG(previous.degree, Less[uint64](), previous.cow.freelist)
			s.indexed = true
			previous.Ascend(func(v uint64) bool { s.insert(v); return true })
			previous.Clear(true)
		}
	}
	return old, found
}
func (s *fringe) ReplaceOrInsert(k uint64) (uint64, bool) {
	if !s.indexed {
		return s.sample(k)
	}
	return s.insert(k)
}
func (s *fringe) insert(k uint64) (uint64, bool) {
	g := s.writable(k >> groupShift)
	i := k >> suffixBits & (slotCount - 1)
	v := (k & suffixMask) + 1
	x := g.first[i]
	if x == 0 {
		g.first[i] = v
		g.used[i>>6] |= 1 << (i & 63)
		return 0, false
	}
	a := x & valueMask
	if a == 0 {
		g.first[i] = x | v
		g.used[i>>6] |= 1 << (i & 63)
		return 0, false
	}
	if v == a {
		return k, true
	}
	if x < extra {
		g.second = append(g.second, max(a, v))
		g.first[i] = min(a, v) | uint64(len(g.second))*extra
		return 0, false
	}
	j := secondary(x)
	b := g.second[j]
	if b == 0 {
		g.first[i] = (x &^ valueMask) | min(a, v)
		g.second[j] = max(a, v)
		return 0, false
	}
	if b == v {
		return k, true
	}
	g.first[i] = min(a, v) | (x &^ valueMask) | spillFlag
	if v > b {
		return s.spill.ReplaceOrInsert(k)
	}
	g.second[j] = max(a, v)
	s.spill.ReplaceOrInsert(k&^suffixMask | (b - 1))
	return 0, false
}
func (s *fringe) Delete(k uint64) (uint64, bool) {
	if !s.indexed {
		return s.spill.Delete(k)
	}
	g := s.groups[k>>groupShift]
	if g == nil {
		return 0, false
	}
	i := k >> suffixBits & (slotCount - 1)
	v := (k & suffixMask) + 1
	x := g.first[i]
	a := x & valueMask
	if x < extra {
		if a != v {
			return 0, false
		}
		g = s.writable(k >> groupShift)
		g.first[i] = 0
		g.used[i>>6] &^= 1 << (i & 63)
		return k, true
	}
	j := secondary(x)
	b := g.second[j]
	if v != a && v != b {
		if x&spillFlag != 0 {
			return s.spill.Delete(k)
		}
		return 0, false
	}
	g = s.writable(k >> groupShift)
	if a == v {
		a = b
	}
	g.first[i] = (x &^ (valueMask | spillFlag)) | a
	if a == 0 {
		g.used[i>>6] &^= 1 << (i & 63)
	}
	g.second[j] = 0
	if x&spillFlag != 0 {
		found := false
		var next uint64
		s.spill.AscendGreaterOrEqual(k&^suffixMask, func(w uint64) bool { next, found = w, w>>suffixBits == k>>suffixBits; return false })
		if found {
			g.first[i] |= spillFlag
			g.second[j] = (next & suffixMask) + 1
			s.spill.Delete(next)
		}
	}
	return k, true
}
func (s *fringe) walkSpill(lo, hi uint64, desc bool, f func(uint64) bool) bool {
	more := true
	visit := func(k uint64) bool {
		if k < lo || k > hi {
			return false
		}
		more = f(k)
		return more
	}
	if desc {
		s.spill.DescendLessOrEqual(hi, visit)
	} else {
		s.spill.AscendGreaterOrEqual(lo, visit)
	}
	return more
}
func (s *fringe) walk(lo, hi uint64, desc bool, f func(uint64) bool) bool {
	if lo > hi {
		return true
	}
	if !s.indexed {
		return s.walkSpill(lo, hi, desc, f)
	}
	a, b, step := int(lo>>groupShift), int(hi>>groupShift), 1
	if desc {
		a, b, step = b, a, -1
	}
	for ai := a; ; ai += step {
		if g := s.groups[ai]; g != nil {
			base := uint64(ai) << groupShift
			l, h := (max(lo, base)-base)>>suffixBits, (min(hi, base|((1<<groupShift)-1))-base)>>suffixBits
			w, z := int(l>>6), int(h>>6)
			if desc {
				w, z = z, w
			}
			for ; ; w += step {
				low, high := max(l, uint64(w)<<6), min(h, uint64(w)<<6|63)
				mask := g.used[w] & between(low, high)
				for mask != 0 {
					j := edge(mask, desc)
					mask &^= 1 << j
					i := w*64 + j
					prefix := base | uint64(i)<<suffixBits
					x := g.first[i]
					v := prefix | ((x & valueMask) - 1)
					if x >= extra && g.second[secondary(x)] != 0 {
						u := prefix | (g.second[secondary(x)] - 1)
						if desc {
							if x&spillFlag != 0 && !s.walkSpill(max(lo, prefix), min(hi, prefix|suffixMask), true, f) {
								return false
							}
							u, v = v, u
						}
						if v >= lo && v <= hi && !f(v) {
							return false
						}
						v = u
					}
					if v >= lo && v <= hi && !f(v) {
						return false
					}
					if !desc && x&spillFlag != 0 && !s.walkSpill(max(lo, prefix), min(hi, prefix|suffixMask), false, f) {
						return false
					}
				}
				if w == z {
					break
				}
			}
		}
		if ai == b {
			break
		}
	}
	return true
}
func (s *fringe) Clear(recycle bool) { s.spill.Clear(recycle) }
