package kin

import (
	"reflect"
	"testing"
)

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

type ivel struct{ X, Y float64 }

// Field order changes the Go type, but not the table the entity ends up in.
func TestBundleFieldOrderSameTable(t *testing.T) {
	w := NewWorld()
	a := w.SpawnBundle(struct {
		P ipos
		V ivel
	}{})
	b := w.SpawnBundle(struct {
		V ivel
		P ipos
	}{})

	ta, _, _ := w.index.Location(a)
	tb, _, _ := w.index.Location(b)
	if ta != tb {
		t.Fatalf("different field order put the entities in different tables")
	}
}

// A bundle goes straight to its final table: no intermediate tables like Set
// would create ({ipos} on the way to {ipos, ivel}).
func TestBundleCreatesNoIntermediateTables(t *testing.T) {
	w := NewWorld()
	before := len(w.tables) // the empty table

	w.SpawnBundle(struct {
		P ipos
		V ivel
	}{})

	if got := len(w.tables) - before; got != 1 {
		t.Fatalf("SpawnBundle created %d tables, want exactly 1 (the final one)", got)
	}
}

// The plan for a bundle type is built once and reused.
func TestBundlePlanIsCached(t *testing.T) {
	w := NewWorld()
	type b struct{ P ipos }
	w.SpawnBundle(b{})
	w.SpawnBundle(b{})

	if n := len(w.plans); n != 1 {
		t.Errorf("len(plans) = %d after two spawns of the same bundle, want 1", n)
	}
	bt := reflect.TypeFor[b]()
	if w.planFor(bt) != w.planFor(bt) {
		t.Errorf("planFor returned a different plan on the second call")
	}
}

// refresh only adds tables it hasn't seen, so repeated Each/Get calls never
// duplicate matches.
func TestQueryRefreshDoesNotDuplicate(t *testing.T) {
	w := NewWorld()
	type spec struct{ P *ipos }
	w.SpawnBundle(struct{ P ipos }{})
	q := NewQuery[spec](w)

	for range q.Each() {
	}
	for range q.Each() {
	}
	if n := len(q.matches); n != 1 {
		t.Fatalf("len(matches) = %d after two Each calls, want 1", n)
	}
	if q.seen != len(w.tables) {
		t.Errorf("seen = %d, len(w.tables) = %d", q.seen, len(w.tables))
	}

	w.SpawnBundle(struct {
		P ipos
		V ivel
	}{}) // a second matching table
	for range q.Each() {
	}
	if n := len(q.matches); n != 2 {
		t.Errorf("len(matches) = %d after a new matching table, want 2", n)
	}
}
