package kin

import (
	"reflect"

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

func (w *World) ComponentID[T any]() ID {
	t := reflect.TypeFor[T]()
	i, ok := w.registry.LookupByType(t)
	if !ok {
		c := w.index.Create()
		ok := w.registry.Add[T](c)
		if !ok {
			panic("failed to register a new component")
		}
		return c
	}

	return i.ID
}
