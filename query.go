package kin

import (
	"iter"
	"reflect"
	"slices"
	"unsafe"

	"github.com/not-redd/kin/internal/component"
)

// queryField describes one field of the query struct S.
type queryField struct {
	offset uintptr // where the pointer field sits inside S
	id     ID      // the component it points to
}

// queryMatch is one table that has every component of the query.
type queryMatch struct {
	table *component.Table
	cols  []*component.Column // cols[i] is the column for fields[i]; nil for tags
}

// fieldKind says what every field of a query struct must be.
type fieldKind int

const (
	pointerFields fieldKind = iota // Query:      struct{ Pos *Position }
	sliceFields                    // TableQuery: struct{ Pos []Position }
)

// queryCore is everything both query kinds share: which components,
// and which tables match.
type queryCore struct {
	w       *World
	fields  []queryField
	ids     []ID
	matches []queryMatch
	byTable map[*component.Table]int
	seen    int
}

// newQueryCore reads the fields of st and finds the matching tables.
// Every field must be of the given kind (pointer or slice).
func newQueryCore(w *World, st reflect.Type, kind fieldKind) queryCore {
	if st.Kind() != reflect.Struct {
		panic("kin: query type must be a struct")
	}
	if st.NumField() == 0 {
		panic("kin: query struct must have at least one field")
	}

	fields := make([]queryField, 0, st.NumField())
	for f := range st.Fields() {
		if kind == pointerFields && f.Type.Kind() != reflect.Pointer {
			panic("kin: query field " + f.Name + " must be a pointer (*" + f.Type.Name() + ")")
		}
		if kind == sliceFields && f.Type.Kind() != reflect.Slice {
			panic("kin: query field " + f.Name + " must be a slice ([]" + f.Type.Name() + ")")
		}
		id := w.componentIDOf(f.Type.Elem())
		fields = append(fields, queryField{f.Offset, id})
	}

	ids := make([]ID, 0, len(fields))
	for _, f := range fields {
		ids = append(ids, f.id)
	}
	slices.Sort(ids)
	for i := 1; i < len(ids); i++ {
		if ids[i] == ids[i-1] {
			panic("kin: duplicate component in query")
		}
	}

	q := queryCore{
		w:       w,
		fields:  fields,
		ids:     ids,
		matches: []queryMatch{},
		byTable: make(map[*component.Table]int),
		seen:    0,
	}
	q.refresh()
	return q
}

// refresh adds tables created since the last call.
func (c *queryCore) refresh() {
	for i := c.seen; i < len(c.w.tables); i++ {
		t := c.w.tables[i]
		hasAll := true
		for _, id := range c.ids {
			if !t.Has(id) {
				hasAll = false
				break
			}
		}
		if !hasAll {
			continue
		}
		cols := make([]*component.Column, len(c.fields))
		for i, f := range c.fields {
			cols[i] = t.Column(f.id)
		}
		c.byTable[t] = len(c.matches)
		c.matches = append(c.matches, queryMatch{t, cols})
	}
	c.seen = len(c.w.tables)
}

// Query finds every entity that has all components named by the fields of S.
// Every field of S must be a pointer to a component type, e.g.
//
//	struct{ Pos *Position; Vel *Velocity }
//
// Build it once with NewQuery and reuse it.
type Query[S any] struct {
	queryCore
}

// NewQuery builds a query for the components named by the fields of S.
func NewQuery[S any](w *World) *Query[S] {
	st := reflect.TypeFor[S]()
	return &Query[S]{
		queryCore: newQueryCore(w, st, pointerFields),
	}
}

// fill builds an S whose pointer fields point at row of m's columns.
func (q *Query[S]) fill(m *queryMatch, row int) S {
	var s S
	base := unsafe.Pointer(&s)
	for i, col := range m.cols {
		if col == nil {
			continue
		}
		*(*unsafe.Pointer)(unsafe.Add(base, q.fields[i].offset)) = col.Ptr(row)
	}
	return s
}

// Get returns the query's components of entity e.
// ok is false if e is dead or doesn't have every component of the query.
// The pointers are valid until the next structural change.
func (q *Query[S]) Get(e ID) (s S, ok bool) {
	table, row, alive := q.w.index.Location(e)
	if !alive {
		return s, false
	}
	i, found := q.byTable[table]
	if !found {
		q.refresh()
		i, found = q.byTable[table]
		if !found {
			return s, false
		}
	}
	return q.fill(&q.matches[i], row), true
}

// Each iterates over every entity that matches the query:
//
//	for e, m := range q.Each() { ... }
//
// Structural changes (Spawn, Destroy, adding or removing components) panic
// while iterating.
func (q *Query[S]) Each() iter.Seq2[ID, S] {
	return func(yield func(ID, S) bool) {
		q.refresh()
		q.w.iterating++
		defer func() { q.w.iterating-- }()

		type cursor struct {
			slot unsafe.Pointer
			size uintptr
		}

		cursors := make([]cursor, 0, len(q.fields))

		var s S
		base := unsafe.Pointer(&s)

		for i := range q.matches {
			m := &q.matches[i]

			ents := m.table.Entities()
			if len(ents) == 0 {
				continue
			}

			cursors = cursors[:0]
			for f, col := range m.cols {
				if col == nil {
					continue
				}
				slot := unsafe.Add(base, q.fields[f].offset)
				*(*unsafe.Pointer)(slot) = col.Base()
				cursors = append(cursors, cursor{slot, col.Size()})
			}

			for _, e := range ents {
				if !yield(e, s) {
					return
				}
				for _, c := range cursors {
					p := (*unsafe.Pointer)(c.slot)
					*p = unsafe.Add(*p, c.size)
				}
			}
		}
	}
}

type TableQuery[c any] struct {
	queryCore
}

// NewTableQuery builds a table query for the components named by the fields of C.
func NewTableQuery[C any](w *World) *TableQuery[C] {
	t := reflect.TypeFor[C]()
	return &TableQuery[C]{
		queryCore: newQueryCore(w, t, sliceFields),
	}
}

type sliceHeader struct {
	data unsafe.Pointer
	len  int
	cap  int
}

func (q *TableQuery[C]) fillTable(m *queryMatch) C {
	var c C
	base := unsafe.Pointer(&c)
	n := m.table.Len()

	for i := range m.cols {
		if m.cols[i] == nil {
			continue
		}

		h := (*sliceHeader)(unsafe.Add(base, q.fields[i].offset))
		h.data = m.cols[i].Ptr(0)
		h.len = n
		h.cap = n
	}
	return c
}

// Tables iterates over the matching tables:
//
//	for c := range q.Tables() { ... }
//
// Empty tables are skipped. Structural changes panic while iterating.
func (q *TableQuery[C]) Tables() iter.Seq[C] {
	return func(yield func(C) bool) {
		q.refresh()
		q.w.iterating++
		defer func() { q.w.iterating-- }()
		for i := range q.matches {
			m := &q.matches[i]
			if m.table.Len() == 0 {
				continue
			}
			if !yield(q.fillTable(m)) {
				return
			}
		}
	}
}
