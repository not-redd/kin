package component

import (
	"reflect"
	"unsafe"

	"github.com/not-redd/kin/internal/id"
)

type noCopy struct{}

func (*noCopy) Lock()   {}
func (*noCopy) Unlock() {}

type Column struct {
	_ noCopy

	// hot path
	base       unsafe.Pointer
	len        int // use how many
	size       uintptr
	needGcScan bool

	// cold path
	id    id.ID
	typ   reflect.Type
	slice reflect.Value // []T
}

func NewColumn(info Info) *Column {
	if info.IsTag() {
		panic("cannot create column for tag component, since it has no data")
	}

	return &Column{
		size:       info.Size,
		needGcScan: info.NeedGCScan,
		id:         info.ID,
		typ:        info.Type,
	}
}

func (c *Column) Len() int {
	return c.len
}

func (c *Column) Ptr(row int) unsafe.Pointer {

	if row < 0 || row >= c.len {
		panic("index out of range")
	}

	return unsafe.Add(c.base, c.size*uintptr(row))
}

func (c *Column) grow() {
	newCap := 8
	if c.slice.IsValid() {
		newCap = c.slice.Cap() * 2
	}
	newSlice := reflect.MakeSlice(reflect.SliceOf(c.typ), newCap, newCap)
	if c.slice.IsValid() {
		reflect.Copy(newSlice, c.slice.Slice(0, c.len))
	}
	c.slice = newSlice
	c.base = newSlice.UnsafePointer()
}

func (c *Column) AppendZero() int {
	if !c.slice.IsValid() || c.len == c.slice.Cap() {
		c.grow()
	}
	row := c.len
	c.len++
	return row
}

func (c *Column) clearElem(p unsafe.Pointer) {
	if c.needGcScan {
		val := reflect.NewAt(c.typ, p).Elem()
		val.SetZero()
	} else {
		p := unsafe.Slice((*byte)(p), c.size)
		for i := range p {
			p[i] = 0
		}
	}
}

func (c *Column) copyElem(dst, src unsafe.Pointer) {
	if c.needGcScan {
		srcVal := reflect.NewAt(c.typ, src).Elem()
		dstVal := reflect.NewAt(c.typ, dst).Elem()
		dstVal.Set(srcVal)
	} else {
		dstSlice := unsafe.Slice((*byte)(dst), c.size)
		copy(dstSlice, unsafe.Slice((*byte)(src), c.size))
	}
}

// SwapRemove deletes row by moving the last row into its place.
// Returns true if a row was moved.
func (c *Column) SwapRemove(row int) bool {

	// check row is valid
	if row < 0 || row >= c.len {
		panic("index out of range")
	}

	last := c.len - 1
	if row != last {
		c.copyElem(c.Ptr(row), c.Ptr(last))
	}
	c.clearElem(c.Ptr(last))
	c.len--
	return row != last
}

func (c *Column) CopyRowTo(dst *Column, row int) int {
	if row < 0 || row >= c.len {
		panic("index out of range")
	}
	if c.id != dst.id {
		panic("cannot copy between columns of different types")
	}
	dstRow := dst.AppendZero()
	dst.copyElem(dst.Ptr(dstRow), c.Ptr(row))
	return dstRow
}

// View returns the column as a []T for fast iteration.
// Panics if T is not the column's component type.
// Like Ptr, the slice is invalidated when the column grows.
func (c *Column) View[T any]() []T {
	// check type
	if c.typ != reflect.TypeFor[T]() {
		panic("View: column type does not match requested type")
	}
	return unsafe.Slice((*T)(c.base), c.len)
}

func (c *Column) SetFrom(row int, src unsafe.Pointer) {
	c.copyElem(c.Ptr(row), src)
}

// Base returns the address of row 0. Valid until the column grows.
// For an empty column that has never allocated, it is nil.
func (c *Column) Base() unsafe.Pointer {
	return c.base
}

// Size returns the size in bytes of one element.
func (c *Column) Size() uintptr {
	return c.size
}
