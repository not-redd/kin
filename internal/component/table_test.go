package component

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/not-redd/kin/internal/id"
)

// Component ids used by the table tests. Sorted: posID < nameID < tagID.
var (
	posID  = id.NewEntity(0, 1)
	nameID = id.NewEntity(0, 2)
	tagID  = id.NewEntity(0, 3)
	velID  = id.NewEntity(0, 4) // registered, but not part of the default table
)

// tableInfos registers position, named, tag and speed under the ids above and
// returns the Info for each requested id, in the same order.
func tableInfos(t *testing.T, ids ...id.ID) []Info {
	t.Helper()
	r := NewRegistry()
	r.Add[position](posID)
	r.Add[named](nameID)
	r.Add[tag](tagID)
	r.Add[speed](velID)

	infos := make([]Info, len(ids))
	for i, c := range ids {
		info, ok := r.LookupByID(c)
		if !ok {
			t.Fatalf("setup: no component registered for %#016x", uint64(c))
		}
		infos[i] = info
	}
	return infos
}

// newTestTable builds the default table {position, named, tag}.
func newTestTable(t *testing.T) *Table {
	t.Helper()
	ids := []id.ID{posID, nameID, tagID}
	return NewTable(ids, tableInfos(t, ids...))
}

func mustPanic(t *testing.T, what string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s did not panic", what)
		}
	}()
	f()
}

// --- group 1: NewTable, IDs, Len, Has, Column -------------------------------

func TestNewTableIsEmpty(t *testing.T) {
	tb := newTestTable(t)

	if n := tb.Len(); n != 0 {
		t.Errorf("Len() = %d, want 0", n)
	}
	if got, want := tb.IDs(), []id.ID{posID, nameID, tagID}; !reflect.DeepEqual(got, want) {
		t.Errorf("IDs() = %v, want %v", got, want)
	}
}

// The table must keep its own copy: the caller may reuse its slice.
func TestNewTableCopiesIDs(t *testing.T) {
	ids := []id.ID{posID, nameID, tagID}
	tb := NewTable(ids, tableInfos(t, ids...))

	ids[0] = velID

	if got := tb.IDs()[0]; got != posID {
		t.Errorf("IDs()[0] = %#016x after the caller changed its slice, want %#016x", uint64(got), uint64(posID))
	}
}

func TestNewTablePanicsOnBadInput(t *testing.T) {
	mustPanic(t, "ids and infos of different length", func() {
		NewTable([]id.ID{posID, nameID}, tableInfos(t, posID))
	})
	mustPanic(t, "unsorted ids", func() {
		ids := []id.ID{nameID, posID}
		NewTable(ids, tableInfos(t, ids...))
	})
	mustPanic(t, "duplicate ids", func() {
		ids := []id.ID{posID, posID}
		NewTable(ids, tableInfos(t, ids...))
	})
}

// The first entity a World creates is index 0, generation 0, i.e. id 0.
// A component registered first gets that id, so id 0 must be accepted.
func TestNewTableAcceptsIDZero(t *testing.T) {
	r := NewRegistry()
	zero, one := id.NewEntity(0, 0), id.NewEntity(0, 1)
	r.Add[position](zero)
	r.Add[named](one)
	p, _ := r.LookupByID(zero)
	n, _ := r.LookupByID(one)

	tb := NewTable([]id.ID{zero, one}, []Info{p, n})

	if !tb.Has(zero) || tb.Column(zero) == nil {
		t.Errorf("component with id 0 is missing from the table")
	}
}

func TestHas(t *testing.T) {
	tb := newTestTable(t)

	for _, c := range []id.ID{posID, nameID, tagID} {
		if !tb.Has(c) {
			t.Errorf("Has(%#016x) = false, want true", uint64(c))
		}
	}
	if tb.Has(velID) {
		t.Errorf("Has(velID) = true for a component not in the table")
	}
}

func TestColumnForDataComponents(t *testing.T) {
	tb := newTestTable(t)

	for _, c := range []id.ID{posID, nameID} {
		col := tb.Column(c)
		if col == nil {
			t.Fatalf("Column(%#016x) = nil, want a column", uint64(c))
		}
		if col.id != c {
			t.Errorf("Column(%#016x) returned the column of %#016x", uint64(c), uint64(col.id))
		}
	}
}

func TestColumnNilForTagAndMissing(t *testing.T) {
	tb := newTestTable(t)

	if col := tb.Column(tagID); col != nil {
		t.Errorf("Column(tag) = %p, want nil (tags have no column)", col)
	}
	if col := tb.Column(velID); col != nil {
		t.Errorf("Column(missing) = %p, want nil", col)
	}
}

// Column must return a pointer into the table, not a pointer to a copy:
// a column fetched before AppendRow must see the new row.
func TestColumnIsNotACopy(t *testing.T) {
	tb := newTestTable(t)
	col := tb.Column(posID)

	tb.AppendRow(id.NewEntity(0, 100))

	if n := col.Len(); n != 1 {
		t.Fatalf("column fetched before AppendRow has Len %d, want 1 (Column returned a copy?)", n)
	}
	if tb.Column(posID) != col {
		t.Errorf("Column(pos) returned different pointers on two calls")
	}
}

// --- group 2: AppendRow, Entity ----------------------------------------------

func TestAppendRowReturnsNextRow(t *testing.T) {
	tb := newTestTable(t)
	for want := 0; want < 3; want++ {
		if got := tb.AppendRow(id.NewEntity(0, uint32(100+want))); got != want {
			t.Fatalf("AppendRow = %d, want %d", got, want)
		}
	}
	if n := tb.Len(); n != 3 {
		t.Errorf("Len() = %d, want 3", n)
	}
}

func TestAppendRowKeepsColumnsInStep(t *testing.T) {
	tb := newTestTable(t)
	for i := 0; i < 20; i++ { // past the first column grow
		tb.AppendRow(id.NewEntity(0, uint32(100+i)))
	}

	for _, c := range []id.ID{posID, nameID} {
		if n := tb.Column(c).Len(); n != tb.Len() {
			t.Errorf("column %#016x has Len %d, table has %d", uint64(c), n, tb.Len())
		}
	}
}

func TestAppendRowZeroesComponents(t *testing.T) {
	tb := newTestTable(t)
	row := tb.AppendRow(id.NewEntity(0, 100))

	if got := *(*position)(tb.Column(posID).Ptr(row)); got != (position{}) {
		t.Errorf("position = %+v, want zero value", got)
	}
	if got := *(*named)(tb.Column(nameID).Ptr(row)); got != (named{}) {
		t.Errorf("named = %+v, want zero value", got)
	}
}

func TestEntity(t *testing.T) {
	tb := newTestTable(t)
	es := []id.ID{id.NewEntity(0, 100), id.NewEntity(3, 200), id.NewEntity(0, 300)}
	for _, e := range es {
		tb.AppendRow(e)
	}

	for row, want := range es {
		if got := tb.Entity(row); got != want {
			t.Errorf("Entity(%d) = %#016x, want %#016x", row, uint64(got), uint64(want))
		}
	}
	mustPanic(t, "Entity(-1)", func() { tb.Entity(-1) })
	mustPanic(t, "Entity(Len)", func() { tb.Entity(len(es)) })
}

// The empty archetype (no components) is where Spawn() puts new entities.
func TestTableWithNoComponents(t *testing.T) {
	tb := NewTable(nil, nil)
	e := id.NewEntity(0, 100)

	if row := tb.AppendRow(e); row != 0 {
		t.Fatalf("AppendRow = %d, want 0", row)
	}
	if tb.Len() != 1 || tb.Entity(0) != e {
		t.Errorf("Len = %d, Entity(0) = %#016x; want 1, %#016x", tb.Len(), uint64(tb.Entity(0)), uint64(e))
	}
}

func TestTableWithOnlyTags(t *testing.T) {
	ids := []id.ID{tagID}
	tb := NewTable(ids, tableInfos(t, ids...))
	tb.AppendRow(id.NewEntity(0, 100))

	if !tb.Has(tagID) {
		t.Errorf("Has(tag) = false, want true")
	}
	if tb.Column(tagID) != nil {
		t.Errorf("Column(tag) != nil")
	}
	if tb.Len() != 1 {
		t.Errorf("Len() = %d, want 1", tb.Len())
	}
}

// --- group 3: RemoveRow --------------------------------------------------------

// newTableOf builds a table for the given (sorted) component ids.
func newTableOf(t *testing.T, ids ...id.ID) *Table {
	t.Helper()
	return NewTable(ids, tableInfos(t, ids...))
}

func ent(i uint32) id.ID { return id.NewEntity(0, i) }

// addRow appends e and, if the table has them, sets position {v, v} and named{s}.
func addRow(tb *Table, e id.ID, v float64, s string) int {
	row := tb.AppendRow(e)
	if c := tb.Column(posID); c != nil {
		*(*position)(c.Ptr(row)) = position{v, v}
	}
	if c := tb.Column(nameID); c != nil {
		*(*named)(c.Ptr(row)) = named{Name: s}
	}
	return row
}

func entitiesOf(tb *Table) []id.ID {
	out := make([]id.ID, tb.Len())
	for i := range out {
		out[i] = tb.Entity(i)
	}
	return out
}

func checkInStep(t *testing.T, tb *Table) {
	t.Helper()
	for _, c := range tb.IDs() {
		if col := tb.Column(c); col != nil && col.Len() != tb.Len() {
			t.Errorf("column %#016x has Len %d, table has %d", uint64(c), col.Len(), tb.Len())
		}
	}
}

func TestRemoveRowMiddle(t *testing.T) {
	tb := newTestTable(t)
	addRow(tb, ent(1), 10, "a")
	addRow(tb, ent(2), 20, "b")
	addRow(tb, ent(3), 30, "c")
	addRow(tb, ent(4), 40, "d")

	moved, ok := tb.RemoveRow(1) // remove ent(2); ent(4) moves into row 1

	if !ok || moved != ent(4) {
		t.Errorf("RemoveRow(1) = (%#016x, %v), want (%#016x, true)", uint64(moved), ok, uint64(ent(4)))
	}
	if got, want := entitiesOf(tb), []id.ID{ent(1), ent(4), ent(3)}; !reflect.DeepEqual(got, want) {
		t.Errorf("entities = %v, want %v", got, want)
	}
	if got := (*position)(tb.Column(posID).Ptr(1)).X; got != 40 {
		t.Errorf("row 1 position X = %v, want 40 (column not moved with the entity)", got)
	}
	if got := (*named)(tb.Column(nameID).Ptr(1)).Name; got != "d" {
		t.Errorf("row 1 name = %q, want %q", got, "d")
	}
	checkInStep(t, tb)
}

func TestRemoveRowLast(t *testing.T) {
	tb := newTestTable(t)
	addRow(tb, ent(1), 10, "a")
	addRow(tb, ent(2), 20, "b")

	moved, ok := tb.RemoveRow(1)

	if ok {
		t.Errorf("RemoveRow(last) reported %#016x as moved, want nothing moved", uint64(moved))
	}
	if got, want := entitiesOf(tb), []id.ID{ent(1)}; !reflect.DeepEqual(got, want) {
		t.Errorf("entities = %v, want %v", got, want)
	}
	checkInStep(t, tb)
}

func TestRemoveRowOnlyRow(t *testing.T) {
	tb := newTestTable(t)
	addRow(tb, ent(1), 10, "a")

	if _, ok := tb.RemoveRow(0); ok {
		t.Errorf("RemoveRow(only row) reported a move")
	}
	if tb.Len() != 0 {
		t.Errorf("Len() = %d, want 0", tb.Len())
	}
	checkInStep(t, tb)
}

func TestRemoveRowOnTableWithoutColumns(t *testing.T) {
	tb := newTableOf(t, tagID)
	tb.AppendRow(ent(1))
	tb.AppendRow(ent(2))

	moved, ok := tb.RemoveRow(0)

	if !ok || moved != ent(2) {
		t.Errorf("RemoveRow(0) = (%#016x, %v), want (%#016x, true)", uint64(moved), ok, uint64(ent(2)))
	}
	if tb.Len() != 1 || tb.Entity(0) != ent(2) {
		t.Errorf("after RemoveRow: Len %d, Entity(0) %#016x", tb.Len(), uint64(tb.Entity(0)))
	}
}

func TestRemoveRowOutOfRangePanics(t *testing.T) {
	tb := newTestTable(t)
	addRow(tb, ent(1), 10, "a")
	mustPanic(t, "RemoveRow(-1)", func() { tb.RemoveRow(-1) })
	mustPanic(t, "RemoveRow(1)", func() { tb.RemoveRow(1) })
	if tb.Len() != 1 {
		t.Errorf("Len() = %d after the panics, want 1 (nothing should change)", tb.Len())
	}
	checkInStep(t, tb)
}

// --- group 4: MoveRowTo --------------------------------------------------------

// Adding a component: {pos} → {pos, name}. pos is copied, name starts at zero.
func TestMoveRowToAddsComponent(t *testing.T) {
	src := newTableOf(t, posID)
	dst := newTableOf(t, posID, nameID)
	addRow(src, ent(1), 10, "")
	addRow(src, ent(2), 20, "")

	dstRow, moved, ok := src.MoveRowTo(dst, 0)

	if dst.Len() != 1 || dst.Entity(dstRow) != ent(1) {
		t.Fatalf("dst: Len %d, Entity(%d) = %#016x; want 1, ent(1)", dst.Len(), dstRow, uint64(dst.Entity(dstRow)))
	}
	if got := (*position)(dst.Column(posID).Ptr(dstRow)).X; got != 10 {
		t.Errorf("dst position X = %v, want 10 (shared component not copied)", got)
	}
	if got := *(*named)(dst.Column(nameID).Ptr(dstRow)); got != (named{}) {
		t.Errorf("dst name = %+v, want zero value (new component)", got)
	}
	if !ok || moved != ent(2) {
		t.Errorf("moved = (%#016x, %v), want (%#016x, true)", uint64(moved), ok, uint64(ent(2)))
	}
	if src.Len() != 1 || src.Entity(0) != ent(2) {
		t.Errorf("src: Len %d, Entity(0) %#016x; want 1, ent(2)", src.Len(), uint64(src.Entity(0)))
	}
	checkInStep(t, src)
	checkInStep(t, dst)
}

// Removing a component: {pos, name, tag} → {pos}. name is dropped.
func TestMoveRowToRemovesComponent(t *testing.T) {
	src := newTestTable(t)
	dst := newTableOf(t, posID)
	addRow(src, ent(1), 10, "a")

	dstRow, _, ok := src.MoveRowTo(dst, 0)

	if ok {
		t.Errorf("moving the only row reported a move inside src")
	}
	if got := (*position)(dst.Column(posID).Ptr(dstRow)).X; got != 10 {
		t.Errorf("dst position X = %v, want 10", got)
	}
	if src.Len() != 0 || dst.Len() != 1 {
		t.Errorf("Len: src %d, dst %d; want 0, 1", src.Len(), dst.Len())
	}
	checkInStep(t, src)
	checkInStep(t, dst)
}

// Swapping components: {pos, name} → {pos, speed}. pos copied, speed zero, name dropped.
func TestMoveRowToMixed(t *testing.T) {
	src := newTableOf(t, posID, nameID)
	dst := newTableOf(t, posID, velID)
	addRow(dst, ent(9), 90, "") // dst already has a row
	addRow(src, ent(1), 10, "a")

	dstRow, _, _ := src.MoveRowTo(dst, 0)

	if dstRow != 1 {
		t.Errorf("dstRow = %d, want 1 (appended after the existing row)", dstRow)
	}
	if got := (*position)(dst.Column(posID).Ptr(dstRow)).X; got != 10 {
		t.Errorf("dst position X = %v, want 10", got)
	}
	if got := *(*speed)(dst.Column(velID).Ptr(dstRow)); got != (speed{}) {
		t.Errorf("dst speed = %+v, want zero value", got)
	}
	if got := (*position)(dst.Column(posID).Ptr(0)).X; got != 90 {
		t.Errorf("existing dst row changed: position X = %v, want 90", got)
	}
	checkInStep(t, dst)
}

// Pointer-holding components must survive the move (copied with the write barrier).
func TestMoveRowToWithPointers(t *testing.T) {
	src := newTableOf(t, posID, nameID)
	dst := newTableOf(t, nameID)
	addRow(src, ent(1), 10, "hello")

	dstRow, _, _ := src.MoveRowTo(dst, 0)
	runtime.GC()

	if got := (*named)(dst.Column(nameID).Ptr(dstRow)).Name; got != "hello" {
		t.Errorf("dst name = %q, want %q", got, "hello")
	}
}

func TestMoveRowToSameTablePanics(t *testing.T) {
	tb := newTestTable(t)
	addRow(tb, ent(1), 10, "a")
	mustPanic(t, "MoveRowTo(self)", func() { tb.MoveRowTo(tb, 0) })
	if tb.Len() != 1 {
		t.Errorf("Len() = %d after the panic, want 1", tb.Len())
	}
}

// A bad row must panic before anything is added to dst.
func TestMoveRowToBadRowLeavesDstUntouched(t *testing.T) {
	src := newTableOf(t, posID)
	dst := newTableOf(t, posID, nameID)
	addRow(src, ent(1), 10, "")

	mustPanic(t, "MoveRowTo(dst, 5)", func() { src.MoveRowTo(dst, 5) })

	if dst.Len() != 0 {
		t.Errorf("dst.Len() = %d after the panic, want 0", dst.Len())
	}
	checkInStep(t, dst)
	if src.Len() != 1 {
		t.Errorf("src.Len() = %d after the panic, want 1", src.Len())
	}
}
