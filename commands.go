package kin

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
		w.removeNow[T](e)
	})
}

func (c *Command) Set[T any](e ID, v T) {
	c.add(func(w *World) {
		w.setNow(e, v)
	})
}

func (c *Command) Destroy(entity ID) {
	c.add(func(w *World) {
		w.destroyNow(entity)
	})
}
