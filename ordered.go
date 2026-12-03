package btree

type methods[T any] interface {
	ReplaceOrInsert(T) (T, bool)
	Delete(T) (T, bool)
	Get(T) (T, bool)
	Has(T) bool
	Len() int
	Clear(bool)
	Min() (T, bool)
	Max() (T, bool)
	DeleteMin() (T, bool)
	DeleteMax() (T, bool)
	Ascend(ItemIteratorG[T])
	Descend(ItemIteratorG[T])
	AscendRange(T, T, ItemIteratorG[T])
	DescendRange(T, T, ItemIteratorG[T])
	AscendLessThan(T, ItemIteratorG[T])
	AscendGreaterOrEqual(T, ItemIteratorG[T])
	DescendLessOrEqual(T, ItemIteratorG[T])
	DescendGreaterThan(T, ItemIteratorG[T])
}
type fastIndex[T any] interface {
	methods[T]
	clone() fastIndex[T]
}
type factory[T any] struct{ make func(int) fastIndex[T] }

func factoryFor[T Ordered]() *factory[T] {
	var zero T
	switch any(zero).(type) {
	case uint64:
		return newFactory[T, uint64](0)
	case uint32:
		return newFactory[T, uint32](0)
	case uint16:
		return newFactory[T, uint16](0)
	case uint8:
		return newFactory[T, uint8](0)
	case uint:
		return newFactory[T, uint](0)
	case int64:
		return newFactory[T, int64](1 << 63)
	case int32:
		return newFactory[T, int32](1 << 63)
	case int16:
		return newFactory[T, int16](1 << 63)
	case int8:
		return newFactory[T, int8](1 << 63)
	case int:
		return newFactory[T, int](1 << 63)
	}
	return nil
}
func newFactory[T any, K integer](sign uint64) *factory[T] {
	pool := &pagePool{sides: NewFreeListG[uint64](DefaultFreeListSize)}
	return &factory[T]{make: func(degree int) fastIndex[T] {
		o := new(owner)
		b := &band[K]{degree: degree, sign: sign, owner: o, directory: &directory{owner: o}, pool: pool}
		return any(b).(fastIndex[T])
	}}
}
