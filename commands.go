package kin

import (
	"slices"

	"github.com/not-redd/kin/internal/id"
)

type Command struct {
	ops   []func(w *World)
	world *World
}

func NewCommand(world *World) *Command {
	return &Command{
		ops:   make([]func(w *World), 0),
		world: world,
	}
}

func (c *Command) add(op func(w *World)) {
	c.ops = append(c.ops, op)
}

func (c *Command) Clear() {
	c.ops = make([]func(w *World), 0)
}

func (c *Command) Apply() {
	c.world.CheckNotIterating()
	for _, op := range c.ops {
		op(c.world)
	}
	c.Clear()
}

func (c *Command) Len() int {
	return len(c.ops)
}

func (c *Command) Remove[T any](e ID) {
	c.add(func(w *World) {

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
	})

}

func (c *Command) Set[T any](e ID, v T) {
	c.add(func(w *World) {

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
	})
}

func (c *Command) Destroy(entity ID) {
	c.add(func(w *World) {
		table, row, ok := w.index.Location(entity)
		if !ok {
			return
		}
		_, isComponent := w.registry.LookupByID(entity)
		if isComponent {
			return
		}
		movedE, moved := table.RemoveRow(row)
		if moved {
			w.index.SetLocation(movedE, table, row)
		}
		w.index.Destroy(entity)
	})
}
