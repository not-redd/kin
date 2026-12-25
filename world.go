package kin

import (
	"github.com/not-redd/kin/internal/id"
)


type World struct {}

func NewWorld() *World {
	return &World{}
}

// Spawn creates a new entity in the world.
func (w *World) Spawn() id.ID {
	return id.NewEntity()
}

func (w *World) Destroy(entity id.ID) {
}