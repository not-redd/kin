package kin_test

import (
	"runtime"
	"testing"
	"weak"

	"github.com/not-redd/kin"
)

// These tests use only the public kin API, the way a user outside the module would.

func TestSpawnedEntityIsAlive(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()

	if !w.IsAlive(e) {
		t.Fatalf("IsAlive(%#016x) = false right after Spawn", uint64(e))
	}
}

func TestSpawnReturnsUniqueEntities(t *testing.T) {
	w := kin.NewWorld()
	seen := make(map[kin.ID]bool)
	for range 1000 {
		e := w.Spawn()
		if seen[e] {
			t.Fatalf("Spawn returned %#016x twice", uint64(e))
		}
		seen[e] = true
	}
}

func TestDestroyedEntityIsNotAlive(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Destroy(e)

	if w.IsAlive(e) {
		t.Fatalf("IsAlive = true after Destroy")
	}
}

func TestDestroyOnlyAffectsTarget(t *testing.T) {
	w := kin.NewWorld()
	a := w.Spawn()
	b := w.Spawn()
	w.Destroy(a)

	if !w.IsAlive(b) {
		t.Fatalf("destroying a killed b")
	}
}

func TestStaleEntityStaysDeadAfterReuse(t *testing.T) {
	w := kin.NewWorld()
	old := w.Spawn()
	w.Destroy(old)
	reused := w.Spawn()

	if reused == old {
		t.Fatalf("Spawn after Destroy returned the destroyed id %#016x", uint64(old))
	}
	if w.IsAlive(old) {
		t.Errorf("stale entity reported alive")
	}
	if !w.IsAlive(reused) {
		t.Errorf("new entity reported dead")
	}

	w.Destroy(old) // stale: must not kill the new entity
	if !w.IsAlive(reused) {
		t.Errorf("destroying a stale entity killed the new one")
	}
}

func TestDestroyTwiceIsSafe(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Destroy(e)
	w.Destroy(e)

	a := w.Spawn()
	b := w.Spawn()
	if a == b {
		t.Fatalf("double Destroy let Spawn return the same entity twice")
	}
	if !w.IsAlive(a) || !w.IsAlive(b) {
		t.Fatalf("both new entities should be alive")
	}
}

func TestUnknownEntityInFreshWorld(t *testing.T) {
	w := kin.NewWorld()
	var zero kin.ID

	if w.IsAlive(zero) {
		t.Errorf("IsAlive(zero ID) = true in an empty world")
	}
	w.Destroy(zero) // must not panic
}

func TestWorldsAreIndependent(t *testing.T) {
	w1 := kin.NewWorld()
	w2 := kin.NewWorld()
	e1 := w1.Spawn()
	e2 := w2.Spawn()

	w1.Destroy(e1)

	if w1.IsAlive(e1) {
		t.Errorf("w1: entity still alive after Destroy")
	}
	if !w2.IsAlive(e2) {
		t.Errorf("w2: entity died when w1 destroyed one")
	}
}

// Spawn and destroy many entities in a mixed order, then check every handle.
func TestSpawnDestroyChurn(t *testing.T) {
	w := kin.NewWorld()

	var live, dead []kin.ID
	for i := 0; i < 100; i++ {
		live = append(live, w.Spawn())
	}

	// Destroy every other entity.
	var kept []kin.ID
	for i, e := range live {
		if i%2 == 0 {
			w.Destroy(e)
			dead = append(dead, e)
		} else {
			kept = append(kept, e)
		}
	}
	live = kept

	// Spawn more; these reuse the destroyed slots.
	for range 75 {
		live = append(live, w.Spawn())
	}

	seen := make(map[kin.ID]bool)
	for _, e := range live {
		if seen[e] {
			t.Fatalf("live entity %#016x appears twice", uint64(e))
		}
		seen[e] = true
		if !w.IsAlive(e) {
			t.Errorf("live entity %#016x reported dead", uint64(e))
		}
	}
	for _, e := range dead {
		if w.IsAlive(e) {
			t.Errorf("destroyed entity %#016x reported alive", uint64(e))
		}
	}
}

type position struct{ X, Y float64 }
type velocity struct{ X, Y float64 }
type enemy struct{} // tag

func TestComponentIDIsStable(t *testing.T) {
	w := kin.NewWorld()
	first := w.ComponentID[position]()
	second := w.ComponentID[position]()

	if first != second {
		t.Fatalf("ComponentID[position] = %#016x then %#016x, want the same id", uint64(first), uint64(second))
	}
}

func TestComponentIDDiffersPerType(t *testing.T) {
	w := kin.NewWorld()
	ids := map[kin.ID]string{}
	for name, c := range map[string]kin.ID{
		"position": w.ComponentID[position](),
		"velocity": w.ComponentID[velocity](),
		"enemy":    w.ComponentID[enemy](),
	} {
		if other, dup := ids[c]; dup {
			t.Fatalf("%s and %s share component id %#016x", name, other, uint64(c))
		}
		ids[c] = name
	}
}

func TestComponentIDIsLiveEntity(t *testing.T) {
	w := kin.NewWorld()
	c := w.ComponentID[position]()

	if c.IsPair() {
		t.Fatalf("component id is a pair: %#016x", uint64(c))
	}
	if !w.IsAlive(c) {
		t.Fatalf("component id %#016x is not a live entity", uint64(c))
	}
}

func TestComponentIDDoesNotCollideWithEntities(t *testing.T) {
	w := kin.NewWorld()
	e1 := w.Spawn()
	c := w.ComponentID[position]()
	e2 := w.Spawn()

	if c == e1 || c == e2 {
		t.Fatalf("component id %#016x collides with a spawned entity", uint64(c))
	}
	if !w.IsAlive(e1) || !w.IsAlive(e2) || !w.IsAlive(c) {
		t.Fatalf("all three should be alive")
	}
}

func TestComponentIDPerWorld(t *testing.T) {
	w1 := kin.NewWorld()
	w2 := kin.NewWorld()

	// Register in opposite orders so the two worlds hand out different ids.
	p1 := w1.ComponentID[position]()
	v1 := w1.ComponentID[velocity]()
	v2 := w2.ComponentID[velocity]()
	p2 := w2.ComponentID[position]()

	if p1 == p2 || v1 == v2 {
		t.Fatalf("worlds share component ids: position %#016x/%#016x, velocity %#016x/%#016x",
			uint64(p1), uint64(p2), uint64(v1), uint64(v2))
	}
	if w1.ComponentID[position]() != p1 || w2.ComponentID[position]() != p2 {
		t.Fatalf("each world must keep its own id for position")
	}
}

func TestZeroIDIsNeverAnEntity(t *testing.T) {
	w := kin.NewWorld()
	var zero kin.ID
	for i := 0; i < 10; i++ {
		if e := w.Spawn(); e == zero {
			t.Fatalf("Spawn returned the zero id")
		}
	}
	if c := w.ComponentID[position](); c == zero {
		t.Fatalf("ComponentID returned the zero id")
	}
	if w.IsAlive(zero) {
		t.Fatalf("IsAlive(zero id) = true")
	}
}

// --- components on entities ----------------------------------------------------

type name struct{ S string }

func TestSetThenGet(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()

	w.Set(e, position{1, 2})

	p := w.Get[position](e)
	if p == nil || *p != (position{1, 2}) {
		t.Fatalf("Get after Set = %v, want &{1 2}", p)
	}
}

// Each entity must get its own component, not the first row's.
func TestGetReturnsThatEntitysComponent(t *testing.T) {
	w := kin.NewWorld()
	a, b, c := w.Spawn(), w.Spawn(), w.Spawn()
	w.Set(a, position{1, 1})
	w.Set(b, position{2, 2})
	w.Set(c, position{3, 3})

	for e, want := range map[kin.ID]position{a: {1, 1}, b: {2, 2}, c: {3, 3}} {
		if got := w.Get[position](e); got == nil || *got != want {
			t.Errorf("Get(%#016x) = %v, want %v", uint64(e), got, want)
		}
	}
}

func TestSetExistingComponentUpdatesValue(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Set(e, position{1, 1})
	w.Set(e, position{5, 5})

	if got := w.Get[position](e); got == nil || *got != (position{5, 5}) {
		t.Fatalf("Get = %v, want &{5 5}", got)
	}
}

// Adding a second component moves the entity to a new table; the first
// component's value must come along.
func TestSetSecondComponentKeepsFirst(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Set(e, position{1, 2})
	w.Set(e, name{"hero"})

	if got := w.Get[position](e); got == nil || *got != (position{1, 2}) {
		t.Errorf("position = %v after adding name, want &{1 2}", got)
	}
	if got := w.Get[name](e); got == nil || got.S != "hero" {
		t.Errorf("name = %v, want &{hero}", got)
	}
}

func TestGetMissingComponentIsNil(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Set(e, position{1, 2})

	if got := w.Get[velocity](e); got != nil {
		t.Errorf("Get[velocity] = %v on an entity without it, want nil", got)
	}
}

func TestHas(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()

	if w.Has[position](e) {
		t.Errorf("Has[position] = true on a fresh entity")
	}
	w.Set(e, position{})
	w.Set(e, enemy{})
	if !w.Has[position](e) {
		t.Errorf("Has[position] = false after Set")
	}
	if !w.Has[enemy](e) {
		t.Errorf("Has[enemy] (tag) = false after Set")
	}
	if w.Has[velocity](e) {
		t.Errorf("Has[velocity] = true, entity never got it")
	}
}

func TestTagHasNoData(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Set(e, enemy{})

	if got := w.Get[enemy](e); got != nil {
		t.Errorf("Get[tag] = %v, want nil (tags carry no data)", got)
	}
}

func TestRemove(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Set(e, position{1, 2})
	w.Set(e, name{"hero"})

	w.Remove[position](e)

	if w.Has[position](e) {
		t.Fatalf("Has[position] = true after Remove")
	}
	if got := w.Get[name](e); got == nil || got.S != "hero" {
		t.Errorf("name = %v after removing position, want &{hero}", got)
	}
}

func TestRemoveMissingIsNoop(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Set(e, position{1, 2})

	w.Remove[velocity](e)

	if got := w.Get[position](e); got == nil || *got != (position{1, 2}) {
		t.Errorf("position = %v after removing a component it didn't have, want &{1 2}", got)
	}
}

// When an entity leaves a table, the last row is swapped into its place.
// That swapped entity's location must be updated, or its data is lost.
func TestSwappedEntityKeepsItsData(t *testing.T) {
	w := kin.NewWorld()
	a, b, c := w.Spawn(), w.Spawn(), w.Spawn()
	w.Set(a, position{1, 1})
	w.Set(b, position{2, 2})
	w.Set(c, position{3, 3}) // all three in table {position}; c is the last row

	w.Set(a, name{"a"}) // a leaves {position}; c is swapped into a's old row

	if got := w.Get[position](c); got == nil || *got != (position{3, 3}) {
		t.Errorf("c's position = %v after a moved out, want &{3 3}", got)
	}
	if got := w.Get[position](b); got == nil || *got != (position{2, 2}) {
		t.Errorf("b's position = %v, want &{2 2}", got)
	}
}

func TestDestroyKeepsOthersData(t *testing.T) {
	w := kin.NewWorld()
	a, b := w.Spawn(), w.Spawn()
	w.Set(a, position{1, 1})
	w.Set(b, position{2, 2})

	w.Destroy(a) // b is swapped into a's row

	if got := w.Get[position](b); got == nil || *got != (position{2, 2}) {
		t.Errorf("b's position = %v after destroying a, want &{2 2}", got)
	}
	if got := w.Get[position](a); got != nil {
		t.Errorf("Get on a destroyed entity = %v, want nil", got)
	}
}

func TestComponentEntityCannotBeDestroyed(t *testing.T) {
	w := kin.NewWorld()
	c := w.ComponentID[position]()

	if w.Destroy(c) {
		t.Errorf("Destroy(component) = true, want false")
	}
	if !w.IsAlive(c) {
		t.Errorf("component entity died")
	}
}

// Component ids are entities too. Asking about them must not crash.
func TestComponentEntityCanBeInspected(t *testing.T) {
	w := kin.NewWorld()
	c := w.ComponentID[position]()

	if w.Has[velocity](c) {
		t.Errorf("Has[velocity] on a component entity = true, want false")
	}
	if got := w.Get[velocity](c); got != nil {
		t.Errorf("Get[velocity] on a component entity = %v, want nil", got)
	}
}

func TestPointerComponentSurvivesMoves(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	w.Set(e, name{"hello"})
	w.Set(e, position{1, 2}) // moves e, copying name with the write barrier
	runtime.GC()

	if got := w.Get[name](e); got == nil || got.S != "hello" {
		t.Errorf("name = %v after a move and GC, want &{hello}", got)
	}
}

// --- bundle spawn --------------------------------------------------------------

func TestSpawnBundleSetsComponents(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		P position
		V velocity
	}{position{1, 2}, velocity{3, 4}})

	if !w.IsAlive(e) {
		t.Fatalf("bundle entity is not alive")
	}
	if got := w.Get[position](e); got == nil || *got != (position{1, 2}) {
		t.Errorf("position = %v, want &{1 2}", got)
	}
	if got := w.Get[velocity](e); got == nil || *got != (velocity{3, 4}) {
		t.Errorf("velocity = %v, want &{3 4}", got)
	}
}

func TestSpawnBundleEmbeddedFields(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		position
		velocity
	}{position{1, 2}, velocity{3, 4}})

	if got := w.Get[position](e); got == nil || *got != (position{1, 2}) {
		t.Errorf("position = %v, want &{1 2}", got)
	}
	if got := w.Get[velocity](e); got == nil || *got != (velocity{3, 4}) {
		t.Errorf("velocity = %v, want &{3 4}", got)
	}
}

type player struct {
	Pos   position
	Name  name
	Enemy enemy // tag field: zero size, no data
}

func TestSpawnBundleNamedTypeWithTag(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(player{Pos: position{1, 2}, Name: name{"hero"}})

	if !w.Has[enemy](e) {
		t.Errorf("Has[enemy] = false, the bundle had an enemy tag")
	}
	if got := w.Get[enemy](e); got != nil {
		t.Errorf("Get[tag] = %v, want nil", got)
	}
	if got := w.Get[name](e); got == nil || got.S != "hero" {
		t.Errorf("name = %v, want &{hero}", got)
	}
}

func TestSpawnBundlePointerFieldSurvivesGC(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct{ N name }{name{"hello"}})
	runtime.GC()

	if got := w.Get[name](e); got == nil || got.S != "hello" {
		t.Errorf("name = %v after GC, want &{hello}", got)
	}
}

// Many spawns of the same bundle: every entity must keep its own values.
func TestSpawnBundleManyEntities(t *testing.T) {
	w := kin.NewWorld()
	type pv struct {
		P position
		V velocity
	}
	es := make([]kin.ID, 100)
	for i := range es {
		es[i] = w.SpawnBundle(pv{position{float64(i), 0}, velocity{0, float64(-i)}})
	}
	for i, e := range es {
		p, v := w.Get[position](e), w.Get[velocity](e)
		if p == nil || v == nil || p.X != float64(i) || v.Y != float64(-i) {
			t.Fatalf("entity %d: position %v, velocity %v", i, p, v)
		}
	}
}

func TestSpawnBundleThenSetAndRemove(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct{ P position }{position{1, 2}})

	w.Set(e, velocity{3, 4})
	w.Remove[position](e)

	if w.Has[position](e) {
		t.Errorf("Has[position] = true after Remove")
	}
	if got := w.Get[velocity](e); got == nil || *got != (velocity{3, 4}) {
		t.Errorf("velocity = %v, want &{3 4}", got)
	}
}

func TestSpawnBundleDestroyKeepsOthers(t *testing.T) {
	w := kin.NewWorld()
	type pb struct{ P position }
	a := w.SpawnBundle(pb{position{1, 1}})
	b := w.SpawnBundle(pb{position{2, 2}})

	w.Destroy(a)

	if w.IsAlive(a) {
		t.Errorf("a still alive after Destroy")
	}
	if got := w.Get[position](b); got == nil || *got != (position{2, 2}) {
		t.Errorf("b's position = %v after destroying a, want &{2 2}", got)
	}
}

// A bundle entity and a Set-built entity with the same components must be
// indistinguishable from outside.
func TestSpawnBundleMatchesSet(t *testing.T) {
	w := kin.NewWorld()
	viaBundle := w.SpawnBundle(struct {
		P position
		V velocity
	}{position{1, 2}, velocity{3, 4}})
	viaSet := w.Spawn()
	w.Set(viaSet, position{1, 2})
	w.Set(viaSet, velocity{3, 4})

	if *w.Get[position](viaBundle) != *w.Get[position](viaSet) ||
		*w.Get[velocity](viaBundle) != *w.Get[velocity](viaSet) {
		t.Errorf("bundle and Set entities differ")
	}
}

func TestSpawnBundleDuplicateComponentPanics(t *testing.T) {
	w := kin.NewWorld()
	defer func() {
		if recover() == nil {
			t.Fatalf("bundle with the same component twice did not panic")
		}
	}()
	w.SpawnBundle(struct {
		A position
		B position
	}{})
}

func TestSpawnBundleNonStructPanics(t *testing.T) {
	w := kin.NewWorld()
	defer func() {
		if recover() == nil {
			t.Fatalf("SpawnBundle(int) did not panic")
		}
	}()
	w.SpawnBundle(42)
}

// --- query ---------------------------------------------------------------------

type move struct {
	Pos *position
	Vel *velocity
}

// collect runs Each and returns the visited entities as a set.
func collect[S any](q *kin.Query[S]) map[kin.ID]bool {
	seen := map[kin.ID]bool{}
	for e := range q.Each() {
		seen[e] = true
	}
	return seen
}

func sameSet(t *testing.T, got map[kin.ID]bool, want ...kin.ID) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("visited %d entities, want %d", len(got), len(want))
	}
	for _, e := range want {
		if !got[e] {
			t.Fatalf("entity %#016x was not visited", uint64(e))
		}
	}
}

func TestQueryEachVisitsAllMatching(t *testing.T) {
	w := kin.NewWorld()
	pv := w.SpawnBundle(struct {
		P position
		V velocity
	}{})
	pvn := w.SpawnBundle(struct { // a different table that also matches
		P position
		V velocity
		N name
	}{})
	w.SpawnBundle(struct{ P position }{}) // no velocity: must not match
	w.SpawnBundle(struct{ V velocity }{}) // no position: must not match
	w.Spawn()                             // nothing

	sameSet(t, collect(kin.NewQuery[move](w)), pv, pvn)
}

func TestQueryEachGivesThatEntitysComponents(t *testing.T) {
	w := kin.NewWorld()
	for i := 0; i < 20; i++ {
		w.SpawnBundle(struct {
			P position
			V velocity
		}{position{float64(i), 0}, velocity{float64(i * 10), 0}})
	}

	for e, m := range kin.NewQuery[move](w).Each() {
		if *m.Pos != *w.Get[position](e) || *m.Vel != *w.Get[velocity](e) {
			t.Fatalf("entity %#016x: query gave %v %v, Get gives %v %v",
				uint64(e), *m.Pos, *m.Vel, *w.Get[position](e), *w.Get[velocity](e))
		}
	}
}

func TestQueryEachWritesBack(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		P position
		V velocity
	}{position{1, 1}, velocity{2, 3}})

	for _, m := range kin.NewQuery[move](w).Each() {
		m.Pos.X += m.Vel.X
		m.Pos.Y += m.Vel.Y
	}

	if got := *w.Get[position](e); got != (position{3, 4}) {
		t.Errorf("position = %v after the query wrote to it, want {3 4}", got)
	}
}

func TestQuerySingleComponent(t *testing.T) {
	w := kin.NewWorld()
	a := w.SpawnBundle(struct{ P position }{})
	b := w.SpawnBundle(struct {
		P position
		V velocity
	}{})
	w.SpawnBundle(struct{ V velocity }{})

	sameSet(t, collect(kin.NewQuery[struct{ Pos *position }](w)), a, b)
}

// A tag field filters, but has no data: its pointer stays nil.
func TestQueryTagField(t *testing.T) {
	w := kin.NewWorld()
	bad := w.SpawnBundle(struct {
		P position
		E enemy
	}{})
	w.SpawnBundle(struct{ P position }{})

	type enemies struct {
		Pos   *position
		Enemy *enemy
	}
	q := kin.NewQuery[enemies](w)
	sameSet(t, collect(q), bad)
	for _, m := range q.Each() {
		if m.Enemy != nil {
			t.Errorf("tag field pointer = %p, want nil", m.Enemy)
		}
		if m.Pos == nil {
			t.Errorf("data field pointer is nil")
		}
	}
}

func TestQueryEachEmpty(t *testing.T) {
	w := kin.NewWorld()
	w.Spawn()
	for range kin.NewQuery[move](w).Each() {
		t.Fatalf("Each visited an entity in a world with no matches")
	}
}

func TestQuerySkipsDestroyed(t *testing.T) {
	w := kin.NewWorld()
	type pb struct {
		P position
		V velocity
	}
	a, b := w.SpawnBundle(pb{}), w.SpawnBundle(pb{})
	w.Destroy(a)

	sameSet(t, collect(kin.NewQuery[move](w)), b)
}

// Tables created after the query was built must still be found.
func TestQuerySeesTablesCreatedLater(t *testing.T) {
	w := kin.NewWorld()
	q := kin.NewQuery[move](w)

	e := w.SpawnBundle(struct {
		P position
		V velocity
		N name
	}{})

	sameSet(t, collect(q), e)
	if _, ok := q.Get(e); !ok {
		t.Errorf("Get on an entity in a table created after the query: ok = false")
	}
}

// Running Each twice must not visit anything twice.
func TestQueryEachTwice(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		P position
		V velocity
	}{})
	q := kin.NewQuery[move](w)

	for i := 0; i < 2; i++ {
		n := 0
		for range q.Each() {
			n++
		}
		if n != 1 {
			t.Fatalf("pass %d visited %d entities, want 1", i, n)
		}
	}
	_ = e
}

func TestQueryGet(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		P position
		V velocity
	}{position{1, 2}, velocity{3, 4}})
	q := kin.NewQuery[move](w)

	m, ok := q.Get(e)
	if !ok {
		t.Fatalf("Get: ok = false for a matching entity")
	}
	if *m.Pos != (position{1, 2}) || *m.Vel != (velocity{3, 4}) {
		t.Errorf("Get = %v %v, want {1 2} {3 4}", *m.Pos, *m.Vel)
	}

	m.Vel.Y = 10 // writes go straight to the entity
	if got := w.Get[velocity](e).Y; got != 10 {
		t.Errorf("velocity Y = %v after writing through Get, want 10", got)
	}
}

func TestQueryGetNotMatching(t *testing.T) {
	w := kin.NewWorld()
	tree := w.SpawnBundle(struct{ P position }{})

	m, ok := kin.NewQuery[move](w).Get(tree)
	if ok {
		t.Errorf("Get on an entity without velocity: ok = true")
	}
	if m.Pos != nil || m.Vel != nil {
		t.Errorf("Get returned non-nil pointers with ok = false")
	}
}

func TestQueryGetDead(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		P position
		V velocity
	}{})
	q := kin.NewQuery[move](w)
	w.Destroy(e)

	if _, ok := q.Get(e); ok {
		t.Errorf("Get on a destroyed entity: ok = true")
	}
}

// An entity that gains a component moves table; Get must follow it.
func TestQueryGetAfterEntityMoves(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct{ P position }{position{1, 2}})
	q := kin.NewQuery[move](w)

	if _, ok := q.Get(e); ok {
		t.Fatalf("matched before it had velocity")
	}
	w.Set(e, velocity{3, 4})

	m, ok := q.Get(e)
	if !ok || *m.Pos != (position{1, 2}) || *m.Vel != (velocity{3, 4}) {
		t.Fatalf("after Set: ok = %v", ok)
	}
}

func TestNewQueryBadSpecPanics(t *testing.T) {
	w := kin.NewWorld()
	cases := map[string]func(){
		"not a struct":      func() { kin.NewQuery[int](w) },
		"non-pointer field": func() { kin.NewQuery[struct{ Pos position }](w) },
		"component itself":  func() { kin.NewQuery[position](w) }, // fields are float64, not pointers
		"no fields":         func() { kin.NewQuery[struct{}](w) },
		"duplicate":         func() { kin.NewQuery[struct{ A, B *position }](w) },
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("NewQuery did not panic")
				}
			}()
			f()
		})
	}
}

// --- structural changes while iterating ----------------------------------------

func panics(f func()) (did bool) {
	defer func() { did = recover() != nil }()
	f()
	return false
}

func TestStructuralChangeDuringEachPanics(t *testing.T) {
	type pv struct {
		P position
		V velocity
	}
	cases := map[string]func(w *kin.World, e kin.ID){
		"Spawn":           func(w *kin.World, _ kin.ID) { w.Spawn() },
		"SpawnBundle":     func(w *kin.World, _ kin.ID) { w.SpawnBundle(pv{}) },
		"Destroy":         func(w *kin.World, e kin.ID) { w.Destroy(e) },
		"Set new":         func(w *kin.World, e kin.ID) { w.Set(e, name{"x"}) },
		"Remove existing": func(w *kin.World, e kin.ID) { w.Remove[velocity](e) },
	}
	for opName, op := range cases {
		t.Run(opName, func(t *testing.T) {
			w := kin.NewWorld()
			w.SpawnBundle(pv{})
			for e := range kin.NewQuery[move](w).Each() {
				if !panics(func() { op(w, e) }) {
					t.Errorf("%s during Each did not panic", opName)
				}
				break
			}
			// The lock must be released once the loop is over.
			if panics(func() { w.Spawn() }) {
				t.Errorf("Spawn after the loop panicked: iteration lock not released")
			}
		})
	}
}

// Changing a component the entity already has does not change structure.
func TestSetExistingDuringEachIsAllowed(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		P position
		V velocity
	}{})

	for ent := range kin.NewQuery[move](w).Each() {
		if panics(func() { w.Set(ent, position{7, 7}) }) {
			t.Fatalf("Set of an existing component during Each panicked")
		}
	}
	if got := *w.Get[position](e); got != (position{7, 7}) {
		t.Errorf("position = %v, want {7 7}", got)
	}
}

func TestBreakReleasesIterationLock(t *testing.T) {
	w := kin.NewWorld()
	type pv struct {
		P position
		V velocity
	}
	w.SpawnBundle(pv{})
	w.SpawnBundle(pv{})

	for range kin.NewQuery[move](w).Each() {
		break
	}
	if panics(func() { w.Spawn() }) {
		t.Fatalf("Spawn after break panicked: iteration lock not released")
	}
}

// A panic inside the loop body must also release the lock.
func TestPanicInLoopReleasesIterationLock(t *testing.T) {
	w := kin.NewWorld()
	w.SpawnBundle(struct {
		P position
		V velocity
	}{})

	panics(func() {
		for range kin.NewQuery[move](w).Each() {
			panic("boom")
		}
	})
	if panics(func() { w.Spawn() }) {
		t.Fatalf("Spawn after a panicking loop panicked: iteration lock not released")
	}
}

// Iterating one query inside another is fine; the lock is held until both end.
func TestNestedEach(t *testing.T) {
	w := kin.NewWorld()
	type pv struct {
		P position
		V velocity
	}
	w.SpawnBundle(pv{})
	w.SpawnBundle(pv{})
	outer, inner := kin.NewQuery[move](w), kin.NewQuery[struct{ Pos *position }](w)

	pairs := 0
	for range outer.Each() {
		for range inner.Each() {
			pairs++
		}
		if !panics(func() { w.Spawn() }) {
			t.Errorf("Spawn inside the outer loop (after the inner ended) did not panic")
		}
	}
	if pairs != 4 {
		t.Errorf("visited %d pairs, want 4", pairs)
	}
	if panics(func() { w.Spawn() }) {
		t.Errorf("Spawn after both loops panicked")
	}
}

// --- table query ---------------------------------------------------------------

type moveCols struct {
	Pos []position
	Vel []velocity
}

type pvBundle struct {
	P position
	V velocity
}

type pvnBundle struct {
	P position
	V velocity
	N name
}

// spawnMixed fills a world with matching entities spread over two tables
// ({position, velocity} and {position, velocity, name}) plus non-matching ones.
// Matching entities get position X = 0, 1, 2, ... in spawn order.
func spawnMixed(w *kin.World) (matching []kin.ID) {
	for range 3 {
		matching = append(matching, w.SpawnBundle(pvBundle{position{float64(len(matching)), 0}, velocity{1, 1}}))
	}
	for range 2 {
		matching = append(matching, w.SpawnBundle(pvnBundle{position{float64(len(matching)), 0}, velocity{1, 1}, name{"n"}}))
	}
	w.SpawnBundle(struct{ P position }{}) // no velocity
	w.SpawnBundle(struct{ V velocity }{}) // no position
	w.Spawn()
	return matching
}

func TestTableQueryVisitsMatchingTables(t *testing.T) {
	w := kin.NewWorld()
	matching := spawnMixed(w)

	tables, rows := 0, 0
	for c := range kin.NewTableQuery[moveCols](w).Tables() {
		tables++
		rows += len(c.Pos)
	}
	if tables != 2 {
		t.Errorf("visited %d tables, want 2", tables)
	}
	if rows != len(matching) {
		t.Errorf("visited %d rows, want %d", rows, len(matching))
	}
}

func TestTableQuerySlicesLineUp(t *testing.T) {
	w := kin.NewWorld()
	spawnMixed(w)

	for c := range kin.NewTableQuery[moveCols](w).Tables() {
		if len(c.Pos) == 0 {
			t.Errorf("got an empty chunk")
		}
		if len(c.Pos) != len(c.Vel) {
			t.Errorf("len(Pos) = %d, len(Vel) = %d: slices must line up", len(c.Pos), len(c.Vel))
		}
	}
}

func TestTableQueryValues(t *testing.T) {
	w := kin.NewWorld()
	matching := spawnMixed(w)

	seen := map[float64]bool{}
	for c := range kin.NewTableQuery[moveCols](w).Tables() {
		for i := range c.Pos {
			seen[c.Pos[i].X] = true
			if c.Vel[i] != (velocity{1, 1}) {
				t.Errorf("velocity = %v, want {1 1}", c.Vel[i])
			}
		}
	}
	for i := range matching {
		if !seen[float64(i)] {
			t.Errorf("position X = %d never appeared", i)
		}
	}
}

func TestTableQueryWritesBack(t *testing.T) {
	w := kin.NewWorld()
	matching := spawnMixed(w)

	for c := range kin.NewTableQuery[moveCols](w).Tables() {
		for i := range c.Pos {
			c.Pos[i].Y += c.Vel[i].Y
		}
	}

	for _, e := range matching {
		if got := w.Get[position](e).Y; got != 1 {
			t.Errorf("entity %#016x position Y = %v after writing through Tables, want 1", uint64(e), got)
		}
	}
}

// Same answer as Each: the two ways of iterating must agree.
func TestTableQueryAgreesWithEach(t *testing.T) {
	w := kin.NewWorld()
	spawnMixed(w)

	var viaTables, viaEach float64
	for c := range kin.NewTableQuery[moveCols](w).Tables() {
		for i := range c.Pos {
			viaTables += c.Pos[i].X
		}
	}
	for _, m := range kin.NewQuery[move](w).Each() {
		viaEach += m.Pos.X
	}
	if viaTables != viaEach {
		t.Errorf("sum via Tables = %v, via Each = %v", viaTables, viaEach)
	}
}

// cap must equal len, or append would write into the column's memory.
func TestTableQueryCapEqualsLen(t *testing.T) {
	w := kin.NewWorld()
	for i := 0; i < 5; i++ { // 5 rows in a column with capacity 8
		w.SpawnBundle(pvBundle{})
	}

	for c := range kin.NewTableQuery[moveCols](w).Tables() {
		if cap(c.Pos) != len(c.Pos) || cap(c.Vel) != len(c.Vel) {
			t.Errorf("Pos len %d cap %d, Vel len %d cap %d: cap must equal len",
				len(c.Pos), cap(c.Pos), len(c.Vel), cap(c.Vel))
		}
	}
}

func TestTableQuerySkipsEmptyTables(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(pvBundle{})
	w.Destroy(e) // the table still exists, but has no rows

	for c := range kin.NewTableQuery[moveCols](w).Tables() {
		t.Fatalf("got a chunk with %d rows from an empty table", len(c.Pos))
	}
}

func TestTableQueryTagField(t *testing.T) {
	w := kin.NewWorld()
	w.SpawnBundle(struct {
		P position
		E enemy
	}{})
	w.SpawnBundle(struct{ P position }{})

	type enemyCols struct {
		Pos   []position
		Enemy []enemy
	}
	rows := 0
	for c := range kin.NewTableQuery[enemyCols](w).Tables() {
		rows += len(c.Pos)
		if c.Enemy != nil {
			t.Errorf("tag slice = %v, want nil (tags carry no data)", c.Enemy)
		}
	}
	if rows != 1 {
		t.Errorf("visited %d rows, want 1 (only the enemy)", rows)
	}
}

func TestTableQuerySeesTablesCreatedLater(t *testing.T) {
	w := kin.NewWorld()
	q := kin.NewTableQuery[moveCols](w)

	w.SpawnBundle(pvnBundle{})

	rows := 0
	for c := range q.Tables() {
		rows += len(c.Pos)
	}
	if rows != 1 {
		t.Errorf("visited %d rows, want 1 (table created after the query)", rows)
	}
}

func TestNewTableQueryBadSpecPanics(t *testing.T) {
	w := kin.NewWorld()
	cases := map[string]func(){
		"not a struct":     func() { kin.NewTableQuery[int](w) },
		"pointer field":    func() { kin.NewTableQuery[move](w) }, // Each-style spec
		"value field":      func() { kin.NewTableQuery[struct{ Pos position }](w) },
		"component itself": func() { kin.NewTableQuery[position](w) },
		"no fields":        func() { kin.NewTableQuery[struct{}](w) },
		"duplicate":        func() { kin.NewTableQuery[struct{ A, B []position }](w) },
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			if !panics(f) {
				t.Errorf("NewTableQuery did not panic")
			}
		})
	}
}

func TestStructuralChangeDuringTablesPanics(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(pvBundle{})

	for range kin.NewTableQuery[moveCols](w).Tables() {
		if !panics(func() { w.Spawn() }) {
			t.Errorf("Spawn during Tables did not panic")
		}
		if !panics(func() { w.Destroy(e) }) {
			t.Errorf("Destroy during Tables did not panic")
		}
		if !panics(func() { w.Set(e, name{"x"}) }) {
			t.Errorf("Set of a new component during Tables did not panic")
		}
		if panics(func() { w.Set(e, position{7, 7}) }) {
			t.Errorf("Set of an existing component during Tables panicked")
		}
	}
	if panics(func() { w.Spawn() }) {
		t.Errorf("Spawn after the loop panicked: iteration lock not released")
	}
}

func TestTablesBreakAndPanicReleaseLock(t *testing.T) {
	w := kin.NewWorld()
	w.SpawnBundle(pvBundle{})
	w.SpawnBundle(pvnBundle{})
	q := kin.NewTableQuery[moveCols](w)

	for range q.Tables() {
		break
	}
	if panics(func() { w.Spawn() }) {
		t.Errorf("Spawn after break panicked")
	}

	panics(func() {
		for range q.Tables() {
			panic("boom")
		}
	})
	if panics(func() { w.Spawn() }) {
		t.Errorf("Spawn after a panicking loop panicked")
	}
}

// --- commands ------------------------------------------------------------------

func TestCommandsWaitForApply(t *testing.T) {
	w := kin.NewWorld()
	a, b := w.Spawn(), w.Spawn()
	cmds := w.Commands()

	cmds.Destroy(a)
	cmds.Set(b, position{1, 2})

	if !w.IsAlive(a) {
		t.Errorf("Destroy took effect before Apply")
	}
	if w.Has[position](b) {
		t.Errorf("Set took effect before Apply")
	}

	cmds.Apply()

	if w.IsAlive(a) {
		t.Errorf("a still alive after Apply")
	}
	if got := w.Get[position](b); got == nil || *got != (position{1, 2}) {
		t.Errorf("b's position = %v after Apply, want &{1 2}", got)
	}
}

// The main use: structural changes recorded inside a query loop.
func TestCommandsDuringEach(t *testing.T) {
	w := kin.NewWorld()
	type hp struct{ HP int }
	type withHP struct{ H *hp }
	dead1 := w.SpawnBundle(struct{ H hp }{hp{0}})
	alive := w.SpawnBundle(struct{ H hp }{hp{5}})
	dead2 := w.SpawnBundle(struct{ H hp }{hp{-3}})

	cmds := w.Commands()
	for e, m := range kin.NewQuery[withHP](w).Each() {
		if m.H.HP <= 0 {
			if panics(func() { cmds.Destroy(e) }) {
				t.Fatalf("recording Destroy during Each panicked")
			}
		}
	}
	cmds.Apply()

	if w.IsAlive(dead1) || w.IsAlive(dead2) {
		t.Errorf("dead entities survived Apply")
	}
	if !w.IsAlive(alive) {
		t.Errorf("the healthy entity was destroyed")
	}
}

func TestCommandsRunInOrder(t *testing.T) {
	w := kin.NewWorld()
	a, b, c := w.Spawn(), w.Spawn(), w.Spawn()
	cmds := w.Commands()

	cmds.Set(a, position{1, 1})
	cmds.Set(a, position{2, 2}) // last write wins

	cmds.Set(b, position{1, 1})
	cmds.Remove[position](b) // set, then removed

	cmds.Remove[position](c) // removing what isn't there yet: no-op
	cmds.Set(c, position{3, 3})

	cmds.Apply()

	if got := w.Get[position](a); got == nil || *got != (position{2, 2}) {
		t.Errorf("a: position = %v, want &{2 2}", got)
	}
	if w.Has[position](b) {
		t.Errorf("b: still has position after Set then Remove")
	}
	if got := w.Get[position](c); got == nil || *got != (position{3, 3}) {
		t.Errorf("c: position = %v, want &{3 3}", got)
	}
}

// A command for an entity that is dead by the time it runs is skipped.
func TestCommandsSkipDeadEntities(t *testing.T) {
	w := kin.NewWorld()
	a, b := w.Spawn(), w.Spawn()
	cmds := w.Commands()

	cmds.Destroy(a)
	cmds.Set(a, position{1, 1}) // a is gone by now
	cmds.Remove[position](a)

	cmds.Set(b, position{2, 2})
	w.Destroy(b) // destroyed directly, before Apply

	if panics(cmds.Apply) {
		t.Fatalf("Apply panicked on commands for dead entities")
	}
	if w.IsAlive(a) || w.IsAlive(b) {
		t.Errorf("a or b came back to life")
	}
}

func TestCommandsSpawnDuringEach(t *testing.T) {
	w := kin.NewWorld()
	w.SpawnBundle(struct {
		P position
		V velocity
	}{})
	cmds := w.Commands()

	var spawned kin.ID
	for range kin.NewQuery[move](w).Each() {
		if panics(func() { spawned = cmds.Spawn() }) {
			t.Fatalf("cmds.Spawn during Each panicked")
		}
		cmds.Set(spawned, name{"child"})
	}

	if !w.IsAlive(spawned) {
		t.Errorf("entity from cmds.Spawn is not alive right away")
	}
	cmds.Apply()
	if got := w.Get[name](spawned); got == nil || got.S != "child" {
		t.Errorf("spawned entity's name = %v after Apply, want &{child}", got)
	}
}

func TestCommandsSpawnIDsAreUnique(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()
	seen := map[kin.ID]bool{w.Spawn(): true}
	for i := 0; i < 50; i++ {
		e := cmds.Spawn()
		if seen[e] {
			t.Fatalf("cmds.Spawn returned %#016x twice", uint64(e))
		}
		seen[e] = true
	}
}

func TestCommandsLenAndReuse(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	cmds := w.Commands()

	if cmds.Len() != 0 {
		t.Fatalf("new buffer has Len %d", cmds.Len())
	}
	cmds.Set(e, position{1, 1})
	cmds.Set(e, velocity{1, 1})
	if cmds.Len() != 2 {
		t.Errorf("Len = %d after recording 2 commands, want 2", cmds.Len())
	}

	cmds.Apply()
	if cmds.Len() != 0 {
		t.Errorf("Len = %d after Apply, want 0", cmds.Len())
	}

	// The buffer is reusable, and already-applied commands don't run again.
	cmds.Remove[velocity](e)
	cmds.Apply()
	if w.Has[velocity](e) {
		t.Errorf("second round: velocity not removed")
	}
	if !w.Has[position](e) {
		t.Errorf("second round: position lost (first round ran again?)")
	}
}

func TestCommandsApplyEmpty(t *testing.T) {
	w := kin.NewWorld()
	if panics(w.Commands().Apply) {
		t.Errorf("Apply on an empty buffer panicked")
	}
}

func TestCommandsApplyDuringEachPanics(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		P position
		V velocity
	}{})
	cmds := w.Commands()

	for range kin.NewQuery[move](w).Each() {
		cmds.Destroy(e)
		if !panics(cmds.Apply) {
			t.Errorf("Apply during Each did not panic")
		}
	}
	cmds.Apply() // fine after the loop
	if w.IsAlive(e) {
		t.Errorf("e alive after the post-loop Apply")
	}
}

// Recording a command must not lift the rule for direct changes.
func TestDirectDestroyDuringEachStillPanics(t *testing.T) {
	w := kin.NewWorld()
	e := w.SpawnBundle(struct {
		P position
		V velocity
	}{})
	_ = w.Commands()

	for range kin.NewQuery[move](w).Each() {
		if !panics(func() { w.Destroy(e) }) {
			t.Errorf("w.Destroy during Each did not panic")
		}
	}
}

type heavy struct{ P *[64]byte }

// After Apply, the buffer must not keep recorded values alive.
func TestCommandsApplyReleasesValues(t *testing.T) {
	w := kin.NewWorld()
	e := w.Spawn()
	cmds := w.Commands()

	obj := new([64]byte)
	wp := weak.Make(obj)
	cmds.Set(e, heavy{P: obj})
	obj = nil
	w.Destroy(e) // the Set will be skipped: only the buffer still holds obj

	cmds.Apply()
	runtime.GC()

	if wp.Value() != nil {
		t.Errorf("value from an applied command is still alive (buffer kept the closure)")
	}
	runtime.KeepAlive(cmds)
}

// --- commands: SpawnBundle -----------------------------------------------------

func TestCommandsSpawnBundleWaitsForApply(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()

	e := cmds.SpawnBundle(pvBundle{position{1, 2}, velocity{3, 4}})

	if !w.IsAlive(e) {
		t.Fatalf("entity from cmds.SpawnBundle is not alive right away")
	}
	if w.Has[position](e) || w.Has[velocity](e) {
		t.Errorf("components were added before Apply")
	}

	cmds.Apply()

	if got := w.Get[position](e); got == nil || *got != (position{1, 2}) {
		t.Errorf("position = %v after Apply, want &{1 2}", got)
	}
	if got := w.Get[velocity](e); got == nil || *got != (velocity{3, 4}) {
		t.Errorf("velocity = %v after Apply, want &{3 4}", got)
	}
}

// Spawning into the very table being iterated must be deferred: the loop must
// neither crash nor see the new entities.
func TestCommandsSpawnBundleDuringEachOfSameTable(t *testing.T) {
	w := kin.NewWorld()
	for i := 0; i < 3; i++ {
		w.SpawnBundle(pvBundle{})
	}
	q := kin.NewQuery[move](w)
	cmds := w.Commands()

	visits := 0
	for range q.Each() {
		visits++
		if panics(func() { cmds.SpawnBundle(pvBundle{position{9, 9}, velocity{}}) }) {
			t.Fatalf("cmds.SpawnBundle during Each panicked")
		}
	}
	if visits != 3 {
		t.Errorf("loop visited %d entities, want 3 (new ones must not appear mid-loop)", visits)
	}

	cmds.Apply()
	total := 0
	for range q.Each() {
		total++
	}
	if total != 6 {
		t.Errorf("%d matching entities after Apply, want 6", total)
	}
}

func TestCommandsSpawnBundleDuringTables(t *testing.T) {
	w := kin.NewWorld()
	w.SpawnBundle(pvBundle{})
	cmds := w.Commands()

	for range kin.NewTableQuery[moveCols](w).Tables() {
		if panics(func() { cmds.SpawnBundle(pvBundle{}) }) {
			t.Fatalf("cmds.SpawnBundle during Tables panicked")
		}
	}
	cmds.Apply()
}

// The bundle is copied when recorded.
func TestCommandsSpawnBundleCopiesValue(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()

	b := pvBundle{position{1, 1}, velocity{}}
	e := cmds.SpawnBundle(b)
	b.P = position{99, 99}

	cmds.Apply()
	if got := w.Get[position](e); got == nil || *got != (position{1, 1}) {
		t.Errorf("position = %v, want &{1 1} (the value at record time)", got)
	}
}

func TestCommandsSpawnBundlePointerFieldSurvivesGC(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()

	e := cmds.SpawnBundle(struct{ N name }{name{"hello"}})
	runtime.GC() // the value only lives in the buffer now
	cmds.Apply()
	runtime.GC()

	if got := w.Get[name](e); got == nil || got.S != "hello" {
		t.Errorf("name = %v, want &{hello}", got)
	}
}

func TestCommandsSpawnBundleWithTag(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()

	e := cmds.SpawnBundle(player{Pos: position{1, 2}, Name: name{"hero"}})
	cmds.Apply()

	if !w.Has[enemy](e) {
		t.Errorf("tag from the bundle is missing")
	}
	if got := w.Get[name](e); got == nil || got.S != "hero" {
		t.Errorf("name = %v, want &{hero}", got)
	}
}

func TestCommandsSpawnBundleDestroyedBeforeApply(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()

	e := cmds.SpawnBundle(pvBundle{})
	w.Destroy(e)

	if panics(cmds.Apply) {
		t.Fatalf("Apply panicked for a bundle whose entity was destroyed")
	}
	if w.IsAlive(e) {
		t.Errorf("destroyed entity came back")
	}
}

// If the entity gained other components before Apply, the bundle is added on
// top: it ends up with both.
func TestCommandsSpawnBundleKeepsComponentsAddedBeforeApply(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()

	e := cmds.SpawnBundle(pvBundle{position{1, 2}, velocity{3, 4}})
	w.Set(e, name{"early"}) // directly, before Apply

	cmds.Apply()

	if got := w.Get[name](e); got == nil || got.S != "early" {
		t.Errorf("name = %v, want &{early} (component added before Apply was lost)", got)
	}
	if got := w.Get[position](e); got == nil || *got != (position{1, 2}) {
		t.Errorf("position = %v, want &{1 2}", got)
	}
	if got := w.Get[velocity](e); got == nil || *got != (velocity{3, 4}) {
		t.Errorf("velocity = %v, want &{3 4}", got)
	}
}

// Commands recorded after SpawnBundle see the bundle's components.
func TestCommandsSpawnBundleThenSet(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()

	e := cmds.SpawnBundle(pvBundle{position{1, 1}, velocity{}})
	cmds.Set(e, position{5, 5}) // overwrites the bundle's position
	cmds.Remove[velocity](e)    // removes the bundle's velocity

	cmds.Apply()

	if got := w.Get[position](e); got == nil || *got != (position{5, 5}) {
		t.Errorf("position = %v, want &{5 5}", got)
	}
	if w.Has[velocity](e) {
		t.Errorf("velocity still there after Remove")
	}
}

// A bad bundle is reported when recorded, not later inside Apply.
func TestCommandsSpawnBundleBadBundlePanicsNow(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()

	if !panics(func() {
		cmds.SpawnBundle(struct{ A, B position }{})
	}) {
		t.Errorf("recording a bundle with a duplicate component did not panic")
	}
	if !panics(func() { cmds.SpawnBundle(42) }) {
		t.Errorf("recording a non-struct bundle did not panic")
	}
	if cmds.Len() != 0 {
		t.Errorf("Len = %d after the panics, want 0 (nothing should be recorded)", cmds.Len())
	}
}

func TestCommandsSpawnBundleCountsAsOneCommand(t *testing.T) {
	w := kin.NewWorld()
	cmds := w.Commands()
	cmds.SpawnBundle(pvBundle{})
	cmds.SpawnBundle(pvBundle{})
	if cmds.Len() != 2 {
		t.Errorf("Len = %d after two SpawnBundle, want 2", cmds.Len())
	}
}
