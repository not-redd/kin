package kin

import (
	"github.com/not-redd/kin/internal/entity"
	"github.com/not-redd/kin/internal/id"
)

// make internal ID public
type ID = id.ID

type World struct {
	index *entity.Index
}

func NewWorld() *World {
	return &World{
		index: entity.NewIndex(),
	}
}

// Spawn creates a new entity in the world.
func (w *World) Spawn() id.ID {
	return w.index.Create()
}

func (w *World) Destroy(entity id.ID) {
	w.index.Destroy(entity)
}

func (w *World) IsAlive(entity id.ID) bool {
	return w.index.IsAlive(entity)
}