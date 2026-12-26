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

// Destroy removes an entity from the world.
func (w *World) Destroy(entity id.ID) bool {
	return w.index.Destroy(entity)
}

// IsAlive returns true if the entity exists and is alive.
func (w *World) IsAlive(entity id.ID) bool {
	return w.index.IsAlive(entity)
}
