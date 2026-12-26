package component

import (
	"slices"

	"github.com/not-redd/kin/internal/id"
)

type Table struct {
	ids      []id.ID
	columns  []Column
	colIndex map[id.ID]int
	entities []id.ID
}

func NewTable(ids []id.ID, infos []Info) *Table {

	if len(ids) != len(infos) {
		panic("ids and info must have the same length")
	}

	// checked id is sorted

	pre := id.ID(0)
	for _, id := range ids {
		if pre >= id {
			panic("ids must be sorted in ascending order")
		}
		pre = id
	}

	t := Table{
		ids:      slices.Clone(ids),
		columns:  make([]Column, 0, len(infos)),
		colIndex: make(map[id.ID]int),
		entities: make([]id.ID, 0),
	}

	for _, info := range infos {
		if info.IsTag() {
			continue
		}
		t.columns = append(t.columns,
			*NewColumn(info),
		)

		t.colIndex[info.ID] = len(t.columns) - 1
	}

	return &t

}

func (t *Table) IDs() []id.ID {
	return t.ids
}

func (t *Table) Len() int {
	return len(t.entities)
}

func (t *Table) Has(id id.ID) bool {
	_, ok := t.colIndex[id]
	return ok
}

func (t *Table) Column(id id.ID) *Column {
	if idx, ok := t.colIndex[id]; ok {
		return &t.columns[idx]
	}
	return nil
}

func (t *Table) AppendRow(id id.ID) int{
	row := len(t.entities)

	t.entities = append(t.entities, id)

	// don't use _, col here, this is common trap that will cause col being copy.
	for i := range t.columns {
		t.columns[i].AppendZero()
	}

	return row
}

func (t *Table) Entity(i int) id.ID {
	return t.entities[i]
}
