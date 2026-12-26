package kin_test

import (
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
	for range 1000{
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
	for i := 0; i < 75; i++ {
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
