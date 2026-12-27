package kin_test

import (
	"runtime"
	"testing"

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
