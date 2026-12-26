package component

import (
	"reflect"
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
