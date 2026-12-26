package kin

import (
	"github.com/not-redd/kin/internal/component"
	"github.com/not-redd/kin/internal/entity"
	"github.com/not-redd/kin/internal/id"
)

// make internal ID public
type ID = id.ID

type World struct {
	index    *entity.Index
	registry *component.Registry
}

func NewWorld() *World {
	return &World{
		index:    entity.NewIndex(),
		registry: component.NewRegistry(),
	}
}

// Spawn creates a new entity in the world.
func (w *World) Spawn() id.ID {
	return w.index.Create()
}

// Destroy removes an entity from the world.
func (w *World) Destroy(entity ID) bool {
	return w.index.Destroy(entity)
}

// IsAlive returns true if the entity exists and is alive.
func (w *World) IsAlive(entity ID) bool {
	return w.index.IsAlive(entity)
}

func (w *World) ComponentByID(id ID) (component.Info, bool) {
	return w.registry.LookupByID(id)
}
