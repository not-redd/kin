package entity

import (
	"github.com/not-redd/kin/internal/id"
)

const (
	LargestEntities   = 1<<id.IndexBits - 1
	LargestGeneration = 1<<id.GenerationBits - 1
)

type record struct {
	generation uint32
	alive      bool
}

type Index struct {
	records []record
	free    []uint32
}

func NewIndex() *Index {
	return &Index{
		records: make([]record, 0),
		free:    make([]uint32, 0),
	}
}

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

	if newIdx > LargestEntities {
		panic("max entities reached")
	}

	idx.records = append(idx.records, record{
		generation: 0,
		alive:      true,
	})

	return id.NewEntity(0, newIdx)
}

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
	return true
}

func (idx *Index) IsAlive(e id.ID) bool {
	if e.Index() >= uint32(len(idx.records)) || e.IsPair() {
		return false
	}

	r := &idx.records[e.Index()]

	return e.Generation() == r.generation && r.alive
}

func (idx *Index) Get(e id.ID) (record, bool) {
	if e.Index() >= uint32(len(idx.records)) {
		return record{}, false
	}

	r := idx.records[e.Index()]
	if e.Generation() != r.generation || !r.alive {
		return record{}, false
	}

	return r, true
}

// return how many entities are currently alive
//
// note: this is not representative of the total capacity
func (idx *Index) Len() int {
	return len(idx.records) - len(idx.free)
}
