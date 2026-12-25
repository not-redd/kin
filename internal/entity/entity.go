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

