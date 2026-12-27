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

// Query finds every entity that has all components named by the fields of S.
// Every field of S must be a pointer to a component type, e.g.
//
//	struct{ Pos *Position; Vel *Velocity }
//
// Build it once with NewQuery and reuse it.
type Query[S any] struct {
	w       *World
	fields  []queryField
	ids     []ID                     // the query's component ids, sorted (for matching)
	matches []queryMatch             // matching tables, in the order Each visits them
	byTable map[*component.Table]int // table → index into matches, for Get
	seen    int                      // how many of w.tables have been checked so far
}

// NewQuery builds a query for the components named by the fields of S.
func NewQuery[S any](w *World) *Query[S] {
	// 1. st := reflect.TypeFor[S]()
	//    st.Kind() != reflect.Struct → panic（要包成 struct）
	//    st.NumField() == 0 → panic（至少要有一個 component）
	st := reflect.TypeFor[S]()
	if st.Kind() != reflect.Struct {
		panic("kin: query type must be a struct")
	}
	if st.NumField() == 0 {
		panic("kin: query struct must have at least one field")
	}

	// 2. 每個欄位 f：
	//      f.Type.Kind() != reflect.Pointer
	//        → panic，訊息說明要寫成 *T，例如 "kin: query field Pos must be a pointer (*Position)"
	//      c := w.componentIDOf(f.Type.Elem())   ← Elem()：*Position → Position
	//      fields = append(fields, queryField{f.Offset, c})

	fields := make([]queryField, 0, st.NumField())
	for f := range st.Fields() {
		f := f
		if f.Type.Kind() != reflect.Pointer {
			panic("kin: query field " + f.Name + " must be a pointer (*" + f.Type.Elem().Name() + ")")
		}
		id := w.componentIDOf(f.Type.Elem())
		fields = append(fields, queryField{f.Offset, id})
	}

	// 3. ids := 所有 c，排序；相鄰重複 → panic（同一個 component 寫兩次）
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

	// 4. 建立 Query：w、fields、ids、byTable（記得 make）
	q := &Query[S]{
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

// refresh checks tables created since the last refresh and adds the matching ones.
func (q *Query[S]) refresh() {
	// for i := q.seen; i < len(q.w.tables); i++：
	//     t := q.w.tables[i]
	//     t 有 q.ids 裡的每一個嗎？（每個都 t.Has(id)）
	//       沒有 → 跳過
	//       有   → cols := 對每個 field：t.Column(field.id)（tag 會是 nil，沒關係）
	//              q.byTable[t] = len(q.matches)
	//              q.matches = append(q.matches, queryMatch{t, cols})
	// q.seen = len(q.w.tables)

	for i := q.seen; i < len(q.w.tables); i++ {
		t := q.w.tables[i]
		hasAll := true
		for _, id := range q.ids {
			if !t.Has(id) {
				hasAll = false
				break
			}
		}
		if !hasAll {
			continue
		}
		cols := make([]*component.Column, len(q.fields))
		for i, f := range q.fields {
			cols[i] = t.Column(f.id)
		}
		q.byTable[t] = len(q.matches)
		q.matches = append(q.matches, queryMatch{t, cols})
	}
	q.seen = len(q.w.tables)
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
		for i := range q.matches {
			m := q.matches[i]
			n := m.table.Len()
			for row := range n {
				if !yield(m.table.Entity(row), q.fill(&m, row)) {
					return
				}
			}
		}
	}
}
