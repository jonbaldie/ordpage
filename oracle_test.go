package btree

import ref "github.com/google/btree/internal/reference"

type oracle[T Ordered] struct{ *ref.BTreeG[T] }

func reference[T Ordered](degree int) oracle[T] { return oracle[T]{ref.NewOrderedG[T](degree)} }
func (o oracle[T]) Clone() oracle[T]            { return oracle[T]{o.BTreeG.Clone()} }
func (o oracle[T]) Ascend(f ItemIteratorG[T])   { o.BTreeG.Ascend(ref.ItemIteratorG[T](f)) }
func (o oracle[T]) Descend(f ItemIteratorG[T])  { o.BTreeG.Descend(ref.ItemIteratorG[T](f)) }
func (o oracle[T]) AscendRange(a, b T, f ItemIteratorG[T]) {
	o.BTreeG.AscendRange(a, b, ref.ItemIteratorG[T](f))
}
func (o oracle[T]) DescendRange(a, b T, f ItemIteratorG[T]) {
	o.BTreeG.DescendRange(a, b, ref.ItemIteratorG[T](f))
}
func (o oracle[T]) AscendLessThan(b T, f ItemIteratorG[T]) {
	o.BTreeG.AscendLessThan(b, ref.ItemIteratorG[T](f))
}
func (o oracle[T]) AscendGreaterOrEqual(a T, f ItemIteratorG[T]) {
	o.BTreeG.AscendGreaterOrEqual(a, ref.ItemIteratorG[T](f))
}
func (o oracle[T]) DescendLessOrEqual(b T, f ItemIteratorG[T]) {
	o.BTreeG.DescendLessOrEqual(b, ref.ItemIteratorG[T](f))
}
func (o oracle[T]) DescendGreaterThan(a T, f ItemIteratorG[T]) {
	o.BTreeG.DescendGreaterThan(a, ref.ItemIteratorG[T](f))
}
