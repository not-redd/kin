package kin

import (
	"encoding/binary"
	"reflect"
	"slices"
	"unsafe"

	"github.com/not-redd/kin/internal/component"
	"github.com/not-redd/kin/internal/entity"
	"github.com/not-redd/kin/internal/id"
)

// make internal ID public
type ID = id.ID

type World struct {
	index      *entity.Index
	registry   *component.Registry
	empty      *component.Table
	tables     []*component.Table
	tableByKey map[string]*component.Table
	plans      map[reflect.Type]*bundlePlan
	iterating  int

	commands *Command
}

func NewWorld() *World {
	w := &World{
		index:    entity.NewIndex(),
		registry: component.NewRegistry(),
		plans:    make(map[reflect.Type]*bundlePlan),
	}
	w.empty = w.tableFor(nil)
	w.commands = NewCommand(w)
	return w
}

// the internal spawn function creates a new entity without checking iteration state.
func (w *World) spawn() id.ID {
	e := w.index.Create()
	row := w.empty.AppendRow(e)
	w.index.SetLocation(e, w.empty, row)
	return e
}

// Spawn creates a new entity in the world.
func (w *World) Spawn() id.ID {
	w.CheckNotIterating()
	return w.spawn()
}

func (w *World) destroyNow(e ID) bool {
	table, row, ok := w.index.Location(e)
	if !ok {
		return false
	}
	_, isComponent := w.registry.LookupByID(e)
	if isComponent {
		return false
	}
	movedE, moved := table.RemoveRow(row)
	if moved {
		w.index.SetLocation(movedE, table, row)
	}
	return w.index.Destroy(e)
}

// Destroy removes an entity from the world.
func (w *World) Destroy(entity ID) {
	w.commands.Destroy(entity)
}

func (w *World) setNow[T any](e ID, v T) {

	table, row, ok := w.index.Location(e)
	if !ok {
		return
	}

	if !w.index.IsAlive(e) {
		return
	}

	c := w.ComponentID[T]()

	if !table.Has(c) {
		w.CheckNotIterating()
		ids := slices.Clone(table.IDs())
		ids = append(ids, c)
		slices.Sort(ids)

		dst := w.tableFor(ids)
		dstRow, movedE, moved := table.MoveRowTo(dst, row)
		w.index.SetLocation(e, dst, dstRow)
		if moved {
			w.index.SetLocation(movedE, table, row)
		}
		table, row = dst, dstRow
	}

	col := table.Column(c)
	// it is a tag
	if col == nil {
		return
	}

	*(*T)(col.Ptr(row)) = v
}

func (w *World) Set[T any](e ID, v T) {
	w.commands.Set(e, v)
}

// Get returns a pointer to e's T component, or nil if e doesn't have it.
// The pointer is valid until the next structural change (Set/Remove/Spawn/Destroy).
func (w *World) Get[T any](e ID) *T {
	c := w.ComponentID[T]()
	table, row, ok := w.index.Location(e)
	if !ok || !table.Has(c) {
		return nil
	}
	col := table.Column(c)
	if col == nil {
		return nil
	}
	return (*T)(col.Ptr(row))
}

// Has reports whether e has component T (tags included).
func (w *World) Has[T any](e ID) bool {
	c := w.ComponentID[T]()
	table, _, ok := w.index.Location(e)
	if !ok {
		return false
	}
	return table.Has(c)
}

func (w *World) removeNow[T any](e ID) {

	c := w.ComponentID[T]()
	table, row, ok := w.index.Location(e)

	if !ok {
		return
	}

	// setLocation need to guarantee entity is alive
	if !w.index.IsAlive(e) {
		return
	}

	if table.Has(c) {
		ids := slices.Clone(table.IDs())
		ids = slices.DeleteFunc(ids, func(id id.ID) bool { return id == c })
		slices.Sort(ids)

		dst := w.tableFor(ids)
		dstRow, movedE, moved := table.MoveRowTo(dst, row)
		w.index.SetLocation(e, dst, dstRow)
		if moved {
			w.index.SetLocation(movedE, table, row)
		}
	}
}

// Remove takes component T away from e. Does nothing if e doesn't have it.
func (w *World) Remove[T any](e ID) {
	w.commands.Remove[T](e)
}

// IsAlive returns true if the entity exists and is alive.
func (w *World) IsAlive(entity ID) bool {
	return w.index.IsAlive(entity)
}

// convert ids into string
func tableKey(ids []id.ID) []byte {
	b := make([]byte, 0, len(ids)*8)
	for _, id := range ids {
		b = binary.LittleEndian.AppendUint64(b, uint64(id))
	}
	return b
}

func (w *World) tableFor(ids []id.ID) *component.Table {

	key := tableKey(ids)
	if table, ok := w.tableByKey[string(key)]; ok {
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
	w.tableByKey[string(key)] = table
	return table
}

// componentIDOf returns the component id for t, registering it on first use.
func (w *World) componentIDOf(t reflect.Type) ID {

	i, ok := w.registry.LookupByType(t)
	if !ok {
		c := w.index.Create()
		row := w.empty.AppendRow(c)
		w.index.SetLocation(c, w.empty, row)
		ok := w.registry.AddType(t, c)
		if !ok {
			panic("failed to register a new component")
		}
		return c
	}

	return i.ID
}

func (w *World) ComponentID[T any]() ID {
	return w.componentIDOf(reflect.TypeFor[T]()) // 變成一行
}

// planFor returns the plan for bundle type bt, building it the first time.
func (w *World) planFor(bt reflect.Type) *bundlePlan {
	value, ok := w.plans[bt]
	if ok {
		return value
	}

	if bt.Kind() != reflect.Struct {
		panic("bundle struct must be a struct")
	}

	data := make([]struct {
		offset    uintptr
		id        ID
		fieldName string
		fieldType reflect.Type
	},
		0,
		bt.NumField(),
	)

	ids := make([]id.ID, 0, len(data))

	for field := range bt.Fields() {
		offset := field.Offset
		c := w.componentIDOf(field.Type)
		data = append(data, struct {
			offset    uintptr
			id        ID
			fieldName string
			fieldType reflect.Type
		}{
			offset:    offset,
			id:        c,
			fieldName: field.Name,
			fieldType: field.Type,
		})
		ids = append(ids, c)
	}

	// check id has duplicate or not.
	seen := make(map[id.ID]struct {
		fieldName string
		fieldType reflect.Type
	}, len(data))

	for _, v := range data {
		if existing, ok := seen[v.id]; ok {
			panic("kin: duplicate component ID in bundle: " + v.fieldName + " and " + existing.fieldName + " with type " + v.fieldType.String() + " in " + bt.Name())
		}
		seen[v.id] = struct {
			fieldName string
			fieldType reflect.Type
		}{
			fieldName: v.fieldName,
			fieldType: v.fieldType,
		}
	}

	// this will ensure struct { A, B, C } will treat same as struct { C, B, A }
	slices.Sort(ids)

	table := w.tableFor(ids)
	fields := make([]fieldPlan, 0, len(data))

	for _, data := range data {
		col := table.Column(data.id)
		// it is tag so we skip
		if col == nil {
			continue
		}
		fields = append(fields, fieldPlan{data.offset, col, data.id})
	}

	fieldPlan := &bundlePlan{
		table:  table,
		fields: fields,
		ids:    ids,
	}
	w.plans[bt] = fieldPlan

	return fieldPlan
}

func (w *World) SpawnBundle[T any](b T) ID {
	w.CheckNotIterating()
	plans := w.planFor(reflect.TypeFor[T]())
	e := w.index.Create()
	row := plans.table.AppendRow(e)

	w.index.SetLocation(e, plans.table, row)
	base := unsafe.Pointer(&b)
	for _, fieldPlan := range plans.fields {
		fieldPlan.col.SetFrom(row, unsafe.Add(base, fieldPlan.offset))
	}
	return e
}

func (w *World) CheckNotIterating() {
	if w.iterating > 0 {
		panic("cannot modify world while iterating")
	}
}

// addBundle gives the existing entity e every component of the bundle at src.
// src points to a value of the plan's bundle type. Does nothing if e is dead.
// Components e already has keep their table column and are overwritten.
func (w *World) addBundle(e ID, plan *bundlePlan, src unsafe.Pointer) {
	table, row, ok := w.index.Location(e)
	if !ok {
		return
	}

	var dst *component.Table
	if table == w.empty {
		dst = plan.table
	} else {
		mergedIDs := append(table.IDs(), plan.ids...)
		slices.Sort(mergedIDs)
		mergedIDs = slices.Compact(mergedIDs)
		dst = w.tableFor(mergedIDs)
	}

	if dst != table {
		dstRow, movedE, moved := table.MoveRowTo(dst, row)
		w.index.SetLocation(e, dst, dstRow)
		if moved {
			w.index.SetLocation(movedE, table, row)
		}
		row = dstRow
	}

	for _, f := range plan.fields {
		var col *component.Column
		if dst == plan.table {
			col = f.col
		} else {
			col = dst.Column(f.id)
		}
		if col == nil {
			continue
		}
		col.SetFrom(row, unsafe.Add(src, f.offset))
	}
}

func (w *World) Commands() *Command {
	return w.commands
}
