package component

import (
	"fmt"
	"reflect"
	"runtime"
	"testing"
	"unsafe"
	"weak"

	"github.com/not-redd/kin/internal/id"
)

// infoFor registers T in a fresh registry and returns its Info.
func infoFor[T any](t *testing.T) Info {
	t.Helper()
	r := NewRegistry()
	r.Add[T](id.NewEntity(0, 1))
	info, ok := r.LookupByType(reflect.TypeFor[T]())
	if !ok {
		t.Fatalf("setup: could not register %v", reflect.TypeFor[T]())
	}
	return info
}

func TestNewColumnIsEmpty(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	if n := c.Len(); n != 0 {
		t.Fatalf("Len() of new column = %d, want 0", n)
	}
}

func TestNewColumnPanicsOnTag(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("NewColumn(tag) did not panic")
		}
	}()
	NewColumn(infoFor[tag](t))
}

func TestAppendZeroReturnsNextRow(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	for want := 0; want < 3; want++ {
		if got := c.AppendZero(); got != want {
			t.Fatalf("AppendZero() = %d, want %d", got, want)
		}
	}
	if n := c.Len(); n != 3 {
		t.Fatalf("Len() = %d, want 3", n)
	}
}

func TestAppendZeroGivesZeroValue(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	row := c.AppendZero()
	if got := *(*position)(c.Ptr(row)); got != (position{}) {
		t.Fatalf("new row = %+v, want zero value", got)
	}
}

func TestWriteAndReadThroughPtr(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	a := c.AppendZero()
	b := c.AppendZero()

	*(*position)(c.Ptr(a)) = position{1, 2}
	*(*position)(c.Ptr(b)) = position{3, 4}

	if got := *(*position)(c.Ptr(a)); got != (position{1, 2}) {
		t.Errorf("row %d = %+v, want {1 2}", a, got)
	}
	if got := *(*position)(c.Ptr(b)); got != (position{3, 4}) {
		t.Errorf("row %d = %+v, want {3 4} (rows overlap? check Ptr's offset)", b, got)
	}
}

// Appending far past the first allocation forces several grows;
// every value written before a grow must still be there afterwards.
func TestGrowKeepsData(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	const n = 1000
	for i := 0; i < n; i++ {
		row := c.AppendZero()
		*(*position)(c.Ptr(row)) = position{float64(i), float64(-i)}
	}

	if got := c.Len(); got != n {
		t.Fatalf("Len() = %d, want %d", got, n)
	}
	for i := 0; i < n; i++ {
		want := position{float64(i), float64(-i)}
		if got := *(*position)(c.Ptr(i)); got != want {
			t.Fatalf("row %d = %+v, want %+v (data lost during grow?)", i, got, want)
		}
	}
}

// Strings hold pointers. If the column's memory were invisible to the GC,
// the string data could be freed and these values would come back corrupted.
func TestPointerColumnSurvivesGC(t *testing.T) {
	c := NewColumn(infoFor[named](t))
	const n = 1000
	for i := 0; i < n; i++ {
		row := c.AppendZero()
		*(*named)(c.Ptr(row)) = named{Name: fmt.Sprintf("entity-%d", i)}
	}

	runtime.GC()
	runtime.GC()

	for i := 0; i < n; i++ {
		want := fmt.Sprintf("entity-%d", i)
		if got := (*named)(c.Ptr(i)).Name; got != want {
			t.Fatalf("row %d = %q, want %q", i, got, want)
		}
	}
}

func TestCopyElemPlain(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	src := c.AppendZero()
	dst := c.AppendZero()
	*(*position)(c.Ptr(src)) = position{1, 2}

	c.copyElem(c.Ptr(dst), c.Ptr(src))

	if got := *(*position)(c.Ptr(dst)); got != (position{1, 2}) {
		t.Errorf("dst = %+v, want {1 2}", got)
	}
	if got := *(*position)(c.Ptr(src)); got != (position{1, 2}) {
		t.Errorf("src changed to %+v (copy direction reversed?)", got)
	}
}

func TestCopyElemWithPointers(t *testing.T) {
	c := NewColumn(infoFor[named](t))
	src := c.AppendZero()
	dst := c.AppendZero()
	*(*named)(c.Ptr(src)) = named{Name: "hello"}

	c.copyElem(c.Ptr(dst), c.Ptr(src))
	runtime.GC()

	if got := (*named)(c.Ptr(dst)).Name; got != "hello" {
		t.Errorf("dst.Name = %q, want %q", got, "hello")
	}
	if got := (*named)(c.Ptr(src)).Name; got != "hello" {
		t.Errorf("src.Name changed to %q (copy direction reversed?)", got)
	}
}

// The two rows must be fully independent after the copy.
func TestCopyElemIndependent(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	src := c.AppendZero()
	dst := c.AppendZero()
	*(*position)(c.Ptr(src)) = position{1, 2}

	c.copyElem(c.Ptr(dst), c.Ptr(src))
	*(*position)(c.Ptr(src)) = position{9, 9}

	if got := *(*position)(c.Ptr(dst)); got != (position{1, 2}) {
		t.Errorf("dst = %+v after changing src, want {1 2}", got)
	}
}

// Copy between two different columns of the same component, both paths.
func TestCopyElemAcrossColumns(t *testing.T) {
	a := NewColumn(infoFor[position](t))
	b := NewColumn(infoFor[position](t))
	*(*position)(a.Ptr(a.AppendZero())) = position{5, 6}
	b.AppendZero()
	a.copyElem(b.Ptr(0), a.Ptr(0))
	if got := *(*position)(b.Ptr(0)); got != (position{5, 6}) {
		t.Errorf("plain across columns: got %+v, want {5 6}", got)
	}

	x := NewColumn(infoFor[named](t))
	y := NewColumn(infoFor[named](t))
	*(*named)(x.Ptr(x.AppendZero())) = named{Name: "moved"}
	y.AppendZero()
	x.copyElem(y.Ptr(0), x.Ptr(0))
	if got := (*named)(y.Ptr(0)).Name; got != "moved" {
		t.Errorf("pointer across columns: got %q, want %q", got, "moved")
	}
}

type holder struct{ P *[64]byte }

func TestClearElemPlain(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	row := c.AppendZero()
	*(*position)(c.Ptr(row)) = position{1, 2}

	c.clearElem(c.Ptr(row))

	if got := *(*position)(c.Ptr(row)); got != (position{}) {
		t.Fatalf("after clearElem = %+v, want zero value", got)
	}
}

func TestClearElemWithPointers(t *testing.T) {
	c := NewColumn(infoFor[named](t))
	row := c.AppendZero()
	*(*named)(c.Ptr(row)) = named{Name: "hello"}

	c.clearElem(c.Ptr(row))

	if got := *(*named)(c.Ptr(row)); got != (named{}) {
		t.Fatalf("after clearElem = %+v, want zero value", got)
	}
}

// clearElem must touch exactly one element, not its neighbours.
func TestClearElemOnlyThatRow(t *testing.T) {
	p := NewColumn(infoFor[position](t))
	for i := 0; i < 3; i++ {
		*(*position)(p.Ptr(p.AppendZero())) = position{float64(i + 1), float64(i + 1)}
	}
	p.clearElem(p.Ptr(1))
	if got := *(*position)(p.Ptr(0)); got != (position{1, 1}) {
		t.Errorf("plain: row 0 = %+v, want {1 1}", got)
	}
	if got := *(*position)(p.Ptr(2)); got != (position{3, 3}) {
		t.Errorf("plain: row 2 = %+v, want {3 3}", got)
	}

	n := NewColumn(infoFor[named](t))
	for _, s := range []string{"a", "b", "c"} {
		*(*named)(n.Ptr(n.AppendZero())) = named{Name: s}
	}
	n.clearElem(n.Ptr(1))
	if got := (*named)(n.Ptr(0)).Name; got != "a" {
		t.Errorf("pointer: row 0 = %q, want %q", got, "a")
	}
	if got := (*named)(n.Ptr(2)).Name; got != "c" {
		t.Errorf("pointer: row 2 = %q, want %q", got, "c")
	}
}

// The reason clearElem exists: once a slot is cleared, the memory its old
// pointer referenced must become collectable. A weak pointer tells us
// whether the GC freed it.
func TestClearElemReleasesReferencedMemory(t *testing.T) {
	c := NewColumn(infoFor[holder](t))
	row := c.AppendZero()

	obj := new([64]byte)
	wp := weak.Make(obj)
	*(*holder)(c.Ptr(row)) = holder{P: obj}
	obj = nil

	runtime.GC()
	if wp.Value() == nil {
		t.Fatalf("object was freed while the column still referenced it (column memory not visible to the GC?)")
	}

	c.clearElem(c.Ptr(row))
	runtime.GC()
	if wp.Value() != nil {
		t.Fatalf("object still alive after clearElem (old pointer not cleared → memory leak)")
	}
	// Keep the column alive until here. Otherwise the GC could free the whole
	// column, and the object with it, and the test would pass without clearing.
	runtime.KeepAlive(c)
}

// fillPositions appends one position per value: {v, v}.
func fillPositions(c *Column, vals ...float64) {
	for _, v := range vals {
		*(*position)(c.Ptr(c.AppendZero())) = position{v, v}
	}
}

func xs(c *Column) []float64 {
	out := make([]float64, c.Len())
	for i := range out {
		out[i] = (*position)(c.Ptr(i)).X
	}
	return out
}

func TestSwapRemoveMiddle(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10, 20, 30, 40)

	moved := c.SwapRemove(1) // remove 20; 40 moves into row 1

	if !moved {
		t.Errorf("SwapRemove(1) = false, want true (the last row moved)")
	}
	if got, want := fmt.Sprint(xs(c)), "[10 40 30]"; got != want {
		t.Errorf("after SwapRemove(1): %s, want %s", got, want)
	}
}

func TestSwapRemoveLast(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10, 20, 30)

	moved := c.SwapRemove(2)

	if moved {
		t.Errorf("SwapRemove(last) = true, want false (nothing moved)")
	}
	if got, want := fmt.Sprint(xs(c)), "[10 20]"; got != want {
		t.Errorf("after SwapRemove(2): %s, want %s", got, want)
	}
}

func TestSwapRemoveOnlyRow(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10)

	if c.SwapRemove(0) {
		t.Errorf("SwapRemove(only row) = true, want false")
	}
	if n := c.Len(); n != 0 {
		t.Errorf("Len() = %d, want 0", n)
	}
}

func TestSwapRemoveFirst(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10, 20, 30)

	c.SwapRemove(0)

	if got, want := fmt.Sprint(xs(c)), "[30 20]"; got != want {
		t.Errorf("after SwapRemove(0): %s, want %s", got, want)
	}
}

func TestSwapRemoveOutOfRangePanics(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10)
	for _, row := range []int{-1, 1, 5} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("SwapRemove(%d) with Len 1 did not panic", row)
				}
			}()
			c.SwapRemove(row)
		}()
	}
}

// The slot freed at the end must be cleared, so the next AppendZero
// hands out a zero value again. Both copy strategies.
func TestAppendZeroAfterSwapRemoveIsZero(t *testing.T) {
	p := NewColumn(infoFor[position](t))
	fillPositions(p, 10, 20)
	p.SwapRemove(0)
	if got := *(*position)(p.Ptr(p.AppendZero())); got != (position{}) {
		t.Errorf("plain: reused slot = %+v, want zero value", got)
	}

	n := NewColumn(infoFor[named](t))
	for _, s := range []string{"a", "b"} {
		*(*named)(n.Ptr(n.AppendZero())) = named{Name: s}
	}
	n.SwapRemove(1) // removing the last row: no move, but the slot must still be cleared
	if got := *(*named)(n.Ptr(n.AppendZero())); got != (named{}) {
		t.Errorf("pointer: reused slot = %+v, want zero value", got)
	}
}

// After removal, the removed component's memory must be collectable,
// while the moved component must stay alive and intact.
func TestSwapRemoveReleasesRemovedOnly(t *testing.T) {
	c := NewColumn(infoFor[holder](t))
	removed, kept := new([64]byte), new([64]byte)
	kept[0] = 42
	wRemoved, wKept := weak.Make(removed), weak.Make(kept)
	*(*holder)(c.Ptr(c.AppendZero())) = holder{P: removed}
	*(*holder)(c.Ptr(c.AppendZero())) = holder{P: kept}
	removed, kept = nil, nil

	c.SwapRemove(0) // kept moves from row 1 to row 0
	runtime.GC()

	if wRemoved.Value() != nil {
		t.Errorf("removed component still alive (slot not cleared → leak)")
	}
	if wKept.Value() == nil {
		t.Fatalf("moved component was freed")
	}
	if got := (*holder)(c.Ptr(0)).P; got == nil || got[0] != 42 {
		t.Errorf("row 0 does not hold the moved component")
	}
	runtime.KeepAlive(c)
}

type speed struct{ X, Y float64 } // same shape as position, different component

// infoWithID registers T under a chosen entity index, so tests can build
// columns for different components with different ids.
func infoWithID[T any](t *testing.T, index uint32) Info {
	t.Helper()
	r := NewRegistry()
	r.Add[T](id.NewEntity(0, index))
	info, ok := r.LookupByType(reflect.TypeFor[T]())
	if !ok {
		t.Fatalf("setup: could not register %v", reflect.TypeFor[T]())
	}
	return info
}

func TestCopyRowToAppendsToDst(t *testing.T) {
	info := infoFor[position](t)
	src, dst := NewColumn(info), NewColumn(info)
	fillPositions(src, 10, 20, 30)
	fillPositions(dst, 99)

	got := src.CopyRowTo(dst, 1)

	if got != 1 {
		t.Errorf("CopyRowTo returned row %d, want 1 (end of dst)", got)
	}
	if s, want := fmt.Sprint(xs(dst)), "[99 20]"; s != want {
		t.Errorf("dst = %s, want %s", s, want)
	}
	if s, want := fmt.Sprint(xs(src)), "[10 20 30]"; s != want {
		t.Errorf("src = %s, want %s (CopyRowTo must not change src)", s, want)
	}
}

func TestCopyRowToWithPointers(t *testing.T) {
	info := infoFor[named](t)
	src, dst := NewColumn(info), NewColumn(info)
	for _, s := range []string{"a", "b"} {
		*(*named)(src.Ptr(src.AppendZero())) = named{Name: s}
	}

	row := src.CopyRowTo(dst, 1)
	runtime.GC()

	if got := (*named)(dst.Ptr(row)).Name; got != "b" {
		t.Errorf("dst row %d = %q, want %q", row, got, "b")
	}
	if got := (*named)(src.Ptr(1)).Name; got != "b" {
		t.Errorf("src row 1 = %q, want %q (CopyRowTo must not change src)", got, "b")
	}
}

func TestCopyRowToIndependent(t *testing.T) {
	info := infoFor[position](t)
	src, dst := NewColumn(info), NewColumn(info)
	fillPositions(src, 10)

	row := src.CopyRowTo(dst, 0)
	*(*position)(src.Ptr(0)) = position{-1, -1}

	if got := *(*position)(dst.Ptr(row)); got != (position{10, 10}) {
		t.Errorf("dst = %+v after changing src, want {10 10}", got)
	}
}

// Copying many rows into an empty dst forces dst to grow several times.
func TestCopyRowToGrowsDst(t *testing.T) {
	info := infoFor[position](t)
	src, dst := NewColumn(info), NewColumn(info)
	const n = 100
	for i := 0; i < n; i++ {
		fillPositions(src, float64(i))
	}

	for i := 0; i < n; i++ {
		if got := src.CopyRowTo(dst, i); got != i {
			t.Fatalf("copy %d returned row %d, want %d", i, got, i)
		}
	}
	for i := 0; i < n; i++ {
		if got := (*position)(dst.Ptr(i)).X; got != float64(i) {
			t.Fatalf("dst row %d = %v, want %v", i, got, float64(i))
		}
	}
}

func TestCopyRowToDifferentComponentPanics(t *testing.T) {
	src := NewColumn(infoWithID[position](t, 1))
	dst := NewColumn(infoWithID[speed](t, 2))
	fillPositions(src, 10)

	defer func() {
		if recover() == nil {
			t.Fatalf("CopyRowTo between different components did not panic")
		}
		if n := dst.Len(); n != 0 {
			t.Errorf("dst.Len() = %d after the panic, want 0 (check before appending)", n)
		}
	}()
	src.CopyRowTo(dst, 0)
}

// An invalid source row must panic without leaving an extra row in dst.
func TestCopyRowToBadRowPanicsWithoutTouchingDst(t *testing.T) {
	info := infoFor[position](t)
	src, dst := NewColumn(info), NewColumn(info)
	fillPositions(src, 10)

	defer func() {
		if recover() == nil {
			t.Fatalf("CopyRowTo(dst, 5) with src.Len 1 did not panic")
		}
		if n := dst.Len(); n != 0 {
			t.Errorf("dst.Len() = %d after the panic, want 0 (validate row before AppendZero)", n)
		}
	}()
	src.CopyRowTo(dst, 5)
}

func TestViewEmptyColumn(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	v := c.View[position]()
	if len(v) != 0 {
		t.Fatalf("len(View) of empty column = %d, want 0", len(v))
	}
}

func TestViewMatchesPtr(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10, 20, 30)

	v := c.View[position]()

	if len(v) != c.Len() {
		t.Fatalf("len(View) = %d, want Len() = %d", len(v), c.Len())
	}
	for i := range v {
		if want := *(*position)(c.Ptr(i)); v[i] != want {
			t.Errorf("View[%d] = %+v, want %+v", i, v[i], want)
		}
	}
}

// View is a window onto the column's memory, not a copy.
func TestViewWritesAreVisible(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10, 20)

	v := c.View[position]()
	for i := range v {
		v[i].X += 1
	}

	if got := (*position)(c.Ptr(0)).X; got != 11 {
		t.Errorf("row 0 X = %v after writing through View, want 11", got)
	}
	if got := (*position)(c.Ptr(1)).X; got != 21 {
		t.Errorf("row 1 X = %v after writing through View, want 21", got)
	}
}

func TestViewWithPointers(t *testing.T) {
	c := NewColumn(infoFor[named](t))
	for _, s := range []string{"a", "b", "c"} {
		*(*named)(c.Ptr(c.AppendZero())) = named{Name: s}
	}

	v := c.View[named]()
	v[1].Name = "changed" // typed write: the compiler adds the write barrier
	runtime.GC()

	got := []string{v[0].Name, (*named)(c.Ptr(1)).Name, v[2].Name}
	if s, want := fmt.Sprint(got), "[a changed c]"; s != want {
		t.Errorf("names = %s, want %s", s, want)
	}
}

// After the column grows, a fresh View must see every row.
func TestViewAfterGrow(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	const n = 100
	for i := 0; i < n; i++ {
		fillPositions(c, float64(i))
	}

	v := c.View[position]()
	if len(v) != n {
		t.Fatalf("len(View) = %d, want %d", len(v), n)
	}
	for i := range v {
		if v[i].X != float64(i) {
			t.Fatalf("View[%d].X = %v, want %v", i, v[i].X, float64(i))
		}
	}
}

func TestViewWrongTypePanics(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10)

	defer func() {
		if recover() == nil {
			t.Fatalf("View[named] on a position column did not panic")
		}
	}()
	c.View[named]()
}

// Same memory shape is still the wrong component.
func TestViewSameShapeDifferentTypePanics(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10)

	defer func() {
		if recover() == nil {
			t.Fatalf("View[speed] on a position column did not panic")
		}
	}()
	c.View[speed]()
}

// View's capacity must equal its length. A larger capacity would let
// append write past the rows in use, into memory the column does not own.
func TestViewCapEqualsLen(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	for _, n := range []int{1, 3, 8, 9, 100} {
		for c.Len() < n {
			fillPositions(c, 0)
		}
		v := c.View[position]()
		if len(v) != n || cap(v) != n {
			t.Errorf("with %d rows: len=%d cap=%d, want len=cap=%d", n, len(v), cap(v), n)
		}
	}
}

// Appending to a View must not change the column.
func TestViewAppendDoesNotTouchColumn(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	fillPositions(c, 10, 20, 30)

	v := c.View[position]()
	_ = append(v, position{99, 99})

	if n := c.Len(); n != 3 {
		t.Errorf("Len() = %d after appending to a View, want 3", n)
	}
	if s, want := fmt.Sprint(xs(c)), "[10 20 30]"; s != want {
		t.Errorf("column = %s after appending to a View, want %s", s, want)
	}
	// If the View's capacity were too large, the append above would have
	// written {99 99} into the column's next free slot.
	if got := *(*position)(c.Ptr(c.AppendZero())); got != (position{}) {
		t.Errorf("next AppendZero = %+v, want zero value (append to View wrote into the column)", got)
	}
}

// SetFrom copies a value from memory outside the column into a row.
func TestSetFromPlain(t *testing.T) {
	c := NewColumn(infoFor[position](t))
	row := c.AppendZero()
	src := position{7, 8}

	c.SetFrom(row, unsafe.Pointer(&src))

	if got := *(*position)(c.Ptr(row)); got != src {
		t.Errorf("row = %+v, want %+v", got, src)
	}
	src.X = 0 // the column must hold its own copy
	if got := (*position)(c.Ptr(row)).X; got != 7 {
		t.Errorf("row changed with the source: X = %v, want 7", got)
	}
}

func TestSetFromWithPointers(t *testing.T) {
	c := NewColumn(infoFor[named](t))
	row := c.AppendZero()
	src := named{Name: "hello"}

	c.SetFrom(row, unsafe.Pointer(&src))
	src = named{}
	runtime.GC()

	if got := (*named)(c.Ptr(row)).Name; got != "hello" {
		t.Errorf("row name = %q after GC, want %q", got, "hello")
	}
}
