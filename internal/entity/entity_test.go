package entity

import (
	"testing"

	"github.com/not-redd/kin/internal/component"
	"github.com/not-redd/kin/internal/id"
)

func TestCreateReturnsLiveEntity(t *testing.T) {
	x := NewIndex()
	e := x.Create()

	if e.IsPair() {
		t.Fatalf("Create() returned a pair: %#016x", uint64(e))
	}
	if !x.IsAlive(e) {
		t.Fatalf("IsAlive(%#016x) = false right after Create", uint64(e))
	}
}

func TestCreateReturnsUniqueIDs(t *testing.T) {
	x := NewIndex()
	seen := make(map[id.ID]bool)
	for i := 0; i < 1000; i++ {
		e := x.Create()
		if seen[e] {
			t.Fatalf("Create() returned %#016x twice", uint64(e))
		}
		seen[e] = true
	}
}

func TestDestroyKillsEntity(t *testing.T) {
	x := NewIndex()
	e := x.Create()
	x.Destroy(e)

	if x.IsAlive(e) {
		t.Fatalf("IsAlive = true after Destroy")
	}
}

func TestDestroyDoesNotAffectOthers(t *testing.T) {
	x := NewIndex()
	a := x.Create()
	b := x.Create()
	x.Destroy(a)

	if !x.IsAlive(b) {
		t.Fatalf("destroying a killed b")
	}
}

func TestRecycleReusesIndexWithNewGeneration(t *testing.T) {
	x := NewIndex()
	old := x.Create()
	x.Destroy(old)
	reused := x.Create()

	if reused.IndexOrTarget() != old.IndexOrTarget() {
		t.Fatalf("index = %d, want recycled index %d", reused.IndexOrTarget(), old.IndexOrTarget())
	}
	if reused.GenerationOrRelationship() == old.GenerationOrRelationship() {
		t.Fatalf("recycled entity kept generation %d", old.GenerationOrRelationship())
	}
	if reused == old {
		t.Fatalf("recycled entity has the same id as the destroyed one")
	}
}

func TestStaleHandleIsNotAlive(t *testing.T) {
	x := NewIndex()
	old := x.Create()
	x.Destroy(old)
	reused := x.Create() // takes old's slot

	if x.IsAlive(old) {
		t.Errorf("stale handle reported alive after its slot was reused")
	}
	if !x.IsAlive(reused) {
		t.Errorf("new handle in recycled slot reported dead")
	}
}

// Destroying the same entity twice must not put its index on the free list twice,
// otherwise two later Creates would hand out the same slot.
func TestDoubleDestroyIsNoop(t *testing.T) {
	x := NewIndex()
	e := x.Create()
	x.Destroy(e)
	x.Destroy(e)

	a := x.Create()
	b := x.Create()
	if a.IndexOrTarget() == b.IndexOrTarget() {
		t.Fatalf("double Destroy let two live entities share index %d", a.IndexOrTarget())
	}
	if !x.IsAlive(a) || !x.IsAlive(b) {
		t.Fatalf("both entities should be alive")
	}
}

// Destroying a stale handle must not kill the entity that now lives in that slot.
func TestDestroyStaleHandleIsNoop(t *testing.T) {
	x := NewIndex()
	old := x.Create()
	x.Destroy(old)
	reused := x.Create()

	x.Destroy(old)

	if !x.IsAlive(reused) {
		t.Fatalf("destroying a stale handle killed the current entity")
	}
}

func TestIsAliveRejectsUnknownAndPairs(t *testing.T) {
	x := NewIndex()
	e := x.Create()

	tests := map[string]id.ID{
		"index never created":   id.NewEntity(0, 12345),
		"wrong generation":      id.NewEntity(e.GenerationOrRelationship()+1, e.IndexOrTarget()),
		"pair with live fields": id.NewPair(e.GenerationOrRelationship(), e.IndexOrTarget()),
	}
	for name, v := range tests {
		if x.IsAlive(v) {
			t.Errorf("%s: IsAlive(%#016x) = true, want false", name, uint64(v))
		}
	}
}

func TestDestroyUnknownDoesNotPanic(t *testing.T) {
	x := NewIndex()
	x.Destroy(id.NewEntity(0, 12345)) // index never created
	x.Destroy(id.NewPair(0, 0))       // not an entity
}

func TestGenerationWrapsToZero(t *testing.T) {
	x := NewIndex()
	e := x.Create()
	i := e.IndexOrTarget()

	// Fast-forward this slot to the last generation instead of recycling it 2^30 times.
	x.records[i].generation = LargestGeneration
	last := id.NewEntity(LargestGeneration, i)
	if !x.IsAlive(last) {
		t.Fatalf("setup: entity at MaxGeneration should be alive")
	}

	x.Destroy(last)
	next := x.Create()

	if next.IndexOrTarget() != i {
		t.Fatalf("index = %d, want recycled index %d", next.IndexOrTarget(), i)
	}
	if g := next.GenerationOrRelationship(); g != 0 {
		t.Fatalf("generation after MaxGeneration = %d, want 0", g)
	}
	// The getter masks the generation, so a missing wrap can still read back as 0.
	// Compare the whole ID to catch overflow into the flag bits.
	if want := id.NewEntity(0, i); next != want {
		t.Fatalf("id after wrap = %#016x, want %#016x (generation overflowed into the flag bits)", uint64(next), uint64(want))
	}
	if !x.IsAlive(next) {
		t.Fatalf("entity created after generation wrap is not alive")
	}
}

func TestLen(t *testing.T) {
	x := NewIndex()
	if n := x.Len(); n != 0 {
		t.Fatalf("Len() of new index = %d, want 0", n)
	}

	a := x.Create()
	x.Create()
	x.Create()
	if n := x.Len(); n != 3 {
		t.Fatalf("Len() after 3 Creates = %d, want 3", n)
	}

	x.Destroy(a)
	x.Destroy(a) // no-op
	if n := x.Len(); n != 2 {
		t.Fatalf("Len() after Destroy = %d, want 2", n)
	}

	x.Create() // recycles a's slot
	if n := x.Len(); n != 3 {
		t.Fatalf("Len() after recycle = %d, want 3", n)
	}
}

func TestGetReturnsRecordForLiveEntity(t *testing.T) {
	x := NewIndex()
	e := x.Create()

	r, ok := x.Get(e)
	if !ok {
		t.Fatalf("Get(live entity) ok = false, want true")
	}
	if !r.alive || r.generation != e.Generation() {
		t.Fatalf("Get returned record %+v, want alive with generation %d", r, e.Generation())
	}
}

func TestGetRejectsDeadUnknownAndPairs(t *testing.T) {
	x := NewIndex()
	dead := x.Create()
	x.Destroy(dead)

	tests := map[string]id.ID{
		"destroyed":           dead,
		"index never created": id.NewEntity(0, 12345),
		"pair":                id.NewPair(0, 0),
	}
	for name, v := range tests {
		t.Run(name, func(t *testing.T) {
			if _, ok := x.Get(v); ok {
				t.Errorf("Get(%#016x) ok = true, want false", uint64(v))
			}
		})
	}
}

// Index 0 is reserved: the zero id.ID means "no entity".

func TestCreateNeverReturnsIndexZero(t *testing.T) {
	x := NewIndex()
	for i := 0; i < 100; i++ {
		if e := x.Create(); e.IndexOrTarget() == 0 {
			t.Fatalf("Create() #%d returned index 0 (%#016x), which is reserved", i, uint64(e))
		}
	}
}

func TestFirstEntityIsIndexOne(t *testing.T) {
	x := NewIndex()
	if got := x.Create().IndexOrTarget(); got != 1 {
		t.Fatalf("first entity has index %d, want 1", got)
	}
}

func TestZeroIDIsNeverAlive(t *testing.T) {
	x := NewIndex()
	var zero id.ID

	if x.IsAlive(zero) {
		t.Fatalf("IsAlive(0) = true in an empty index")
	}
	for i := 0; i < 10; i++ {
		x.Create()
	}
	if x.IsAlive(zero) {
		t.Fatalf("IsAlive(0) = true after creating entities")
	}
}

func TestDestroyZeroIsNoop(t *testing.T) {
	x := NewIndex()
	e := x.Create()

	if x.Destroy(id.ID(0)) {
		t.Errorf("Destroy(0) = true, want false")
	}
	if !x.IsAlive(e) {
		t.Errorf("Destroy(0) killed entity %#016x", uint64(e))
	}
	if n := x.Len(); n != 1 {
		t.Errorf("Len() = %d after Destroy(0), want 1", n)
	}
}

// Recycling must never hand out the reserved slot either.
func TestRecycleNeverReturnsIndexZero(t *testing.T) {
	x := NewIndex()
	var live []id.ID
	for i := 0; i < 50; i++ {
		live = append(live, x.Create())
	}
	for _, e := range live {
		x.Destroy(e)
	}
	for i := 0; i < 100; i++ {
		if e := x.Create(); e.IndexOrTarget() == 0 {
			t.Fatalf("recycled Create() returned index 0")
		}
	}
}

func TestLocationRoundTrip(t *testing.T) {
	x := NewIndex()
	e := x.Create()
	tb := component.NewTable(nil, nil)

	x.SetLocation(e, tb, 7)

	gotTable, gotRow, ok := x.Location(e)
	if !ok || gotTable != tb || gotRow != 7 {
		t.Fatalf("Location = (%p, %d, %v), want (%p, 7, true)", gotTable, gotRow, ok, tb)
	}
}

func TestNewEntityHasNoTable(t *testing.T) {
	x := NewIndex()
	e := x.Create()

	if tb, _, ok := x.Location(e); !ok || tb != nil {
		t.Fatalf("Location of a new entity = (%p, ok=%v), want (nil, true)", tb, ok)
	}
}

func TestLocationOfDeadEntity(t *testing.T) {
	x := NewIndex()
	e := x.Create()
	x.SetLocation(e, component.NewTable(nil, nil), 0)
	x.Destroy(e)

	if _, _, ok := x.Location(e); ok {
		t.Errorf("Location(dead entity) ok = true, want false")
	}
	mustPanic(t, "SetLocation(dead entity)", func() {
		x.SetLocation(e, component.NewTable(nil, nil), 0)
	})
}

// A recycled slot must not inherit the dead entity's table.
func TestRecycledEntityHasNoTable(t *testing.T) {
	x := NewIndex()
	old := x.Create()
	x.SetLocation(old, component.NewTable(nil, nil), 3)
	x.Destroy(old)

	reused := x.Create()
	if reused.IndexOrTarget() != old.IndexOrTarget() {
		t.Fatalf("setup: slot was not recycled")
	}
	if tb, _, _ := x.Location(reused); tb != nil {
		t.Fatalf("recycled entity starts in the dead entity's table %p, want nil", tb)
	}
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
