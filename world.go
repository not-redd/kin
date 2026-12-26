package kin

import (
	"encoding/binary"
	"reflect"

	"github.com/not-redd/kin/internal/component"
	"github.com/not-redd/kin/internal/entity"
	"github.com/not-redd/kin/internal/id"
)

// make internal ID public
type ID = id.ID

type World struct {
	index      *entity.Index
	registry   *component.Registry
	tables     []*component.Table
	tableByKey map[string]*component.Table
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

// convert ids into string
func tableKey(ids []id.ID) string {
	b := make([]byte, 0, len(ids)*8)
	for _, id := range ids {
		b = binary.LittleEndian.AppendUint64(b, uint64(id))
	}
	return string(b)
}

func (w *World) tableFor(ids []id.ID) *component.Table {

	key := tableKey(ids)
	if table, ok := w.tableByKey[key]; ok {
		return table
	}

	infos := make([]component.Info, 0, len(ids))

	for _, id := range ids {
		if info, ok := w.registry.LookupByID(id); !ok {
			panic("component not registered, every id in a table must be a registered component")
		} else {
			infos = append(infos, info)
		}
	}

	table := component.NewTable(ids, infos)
	w.tables = append(w.tables, table)
	if w.tableByKey == nil {
		w.tableByKey = make(map[string]*component.Table)
	}
	w.tableByKey[key] = table
	return table
}
