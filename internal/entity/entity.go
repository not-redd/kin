package entity

import (
	"github.com/not-redd/kin/internal/id"
)

const MaxEntities = 1<<id.IndexBits - 1
const MaxGeneration = 1<<id.GenerationBits - 1

type record struct {
	generation uint32
	alive      bool
}

type Index struct {
	records []record
	free    []uint32
}

func NewIndex() *Index {
	panic("TODO")
}

func (*Index) Create() id.ID {
	panic("TODO")
}

func (*Index) Destroy(id.ID) {
	panic("TODO")
}

func (*Index) Alive(id.ID) bool {
	panic("TODO")
}

func (*Index) Get(id.ID) (record, bool) {
	panic("TODO")
}

func (*Index) IsAlive(id.ID) bool {
	panic("TODO")
}

func (*Index) Len() int {
	panic("TODO")
}
