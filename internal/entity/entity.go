package entity

import (
	"github.com/not-redd/kin/internal/component"
	"github.com/not-redd/kin/internal/id"
)

const (
	LargestIndex      = 1<<id.IndexBits - 1
	LargestGeneration = 1<<id.GenerationBits - 1
	reservedCount     = 1
)

// record represents an entity record containing generation and alive status.
type record struct {
	generation uint32
	alive      bool
	table      *component.Table
	row        int
}

// Index represents an entity index that manages entity records.
type Index struct {
	records []record
	free    []uint32
}

// NewIndex creates a new entity index.
func NewIndex() *Index {
	return &Index{
		// well, this is intentional, we reserve index 0 of the records,
		// so first index will be ReservedIndex.
		//
		// and this can help us to test the table easily.
		records: make([]record, reservedCount),
		free:    make([]uint32, 0),
	}
}

// Create creates a new entity and returns its ID.
func (idx *Index) Create() id.ID {
	if len(idx.free) > 0 {
		// Reuse a free index from the pool
		newIdx := idx.free[len(idx.free)-1]
		idx.free = idx.free[:len(idx.free)-1]

		r := &idx.records[newIdx]
		r.alive = true
		// we already incremented this on destroy
		return id.NewEntity(r.generation, newIdx)
	}

	newIdx := uint32(len(idx.records))

	if newIdx > LargestIndex {
		// and this should be rare or even can't happen.
		panic("max entities reached")
	}

	idx.records = append(idx.records, record{
		generation: 0,
		alive:      true,
	})

	return id.NewEntity(0, newIdx)
}

// Destroy removes an entity from the index, marking it as dead.
// It returns false if the entity is already dead or invalid.
func (idx *Index) Destroy(e id.ID) bool {
	if !idx.IsAlive(e) {
		return false
	}

	r := &idx.records[e.Index()]
	r.alive = false
	r.generation++
	if r.generation > LargestGeneration {
		r.generation = 0
	}
	idx.free = append(idx.free, e.Index())
	r.table = nil
	return true
}

// IsAlive checks if an entity is currently alive.
// It returns false if the entity is invalid or has been destroyed.
func (idx *Index) IsAlive(e id.ID) bool {
	if e.IsPair() || e.Index() >= uint32(len(idx.records)) {
		return false
	}

	r := &idx.records[e.Index()]

	return e.Generation() == r.generation && r.alive
}

// Get retrieves a record by its entity ID.
// It returns the record and true if the entity is alive, or false if invalid.
func (idx *Index) Get(e id.ID) (record, bool) {
	if !idx.IsAlive(e) {
		return record{}, false
	}

	r := idx.records[e.Index()]
	return r, true
}

// Len returns how many entities are currently alive
//
// note: this is not representative of the total capacity
func (idx *Index) Len() int {
	return len(idx.records) - len(idx.free) - reservedCount
}

// Location returns where e is stored. ok is false if e is not alive.
func (idx *Index) Location(e id.ID) (table *component.Table, row int, ok bool) {
	if !idx.IsAlive(e) {
		return nil, 0, false
	}
	r := idx.records[e.Index()]
	return r.table, r.row, true
}

// SetLocation records where e is stored. Panics if e is not alive.
func (idx *Index) SetLocation(e id.ID, table *component.Table, row int) {
	if !idx.IsAlive(e) {
		panic("entity is not alive")
	}

	r := &idx.records[e.Index()]
	r.table = table
	r.row = row
}
