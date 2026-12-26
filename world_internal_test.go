package kin

import "testing"

// These tests need to look at World internals (which table an entity is in),
// so they live in package kin instead of kin_test.

type ipos struct{ X, Y float64 }

// The empty table must be the one registered in tables / tableByKey, so that
// removing an entity's last component brings it back to that same table.
func TestRemovingLastComponentReturnsToEmptyTable(t *testing.T) {
	w := NewWorld()
	e := w.Spawn()
	w.Set(e, ipos{1, 2})
	w.Remove[ipos](e)

	table, _, ok := w.index.Location(e)
	if !ok {
		t.Fatalf("entity not alive")
	}
	if table != w.empty {
		t.Fatalf("entity with no components is in table %p, want w.empty %p (two empty tables exist?)", table, w.empty)
	}
}

func TestEmptyTableIsRegistered(t *testing.T) {
	w := NewWorld()
	if got := w.tableFor(nil); got != w.empty {
		t.Fatalf("tableFor(nil) = %p, want w.empty %p", got, w.empty)
	}
	found := false
	for _, tb := range w.tables {
		if tb == w.empty {
			found = true
		}
	}
	if !found {
		t.Fatalf("w.empty is not in w.tables (queries would never see it)")
	}
}

func TestComponentEntityLivesInATable(t *testing.T) {
	w := NewWorld()
	c := w.ComponentID[ipos]()
	if table, _, ok := w.index.Location(c); !ok || table == nil {
		t.Fatalf("component entity location = (%p, ok=%v), want a table", table, ok)
	}
}
