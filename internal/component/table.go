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

	for i := 1; i < len(ids); i++ {
		if ids[i-1] >= ids[i] {
			panic("ids must be sorted in ascending order")
		}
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
	_, ok := slices.BinarySearch(t.ids, id)
	return ok
}

func (t *Table) Column(id id.ID) *Column {
	if idx, ok := t.colIndex[id]; ok {
		return &t.columns[idx]
	}
	return nil
}

func (t *Table) AppendRow(id id.ID) int {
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

// move data to another table
func (t *Table) MoveRowTo(dst *Table, row int) (dstRow int, movedEntity id.ID, moved bool) {
	if t == dst {
		panic("you shouldn't move to yourself, this is meaningless")
	}

	e := t.entities[row]
	dstRow = len(dst.entities)

	for i := range dst.columns {
		dstCol := &dst.columns[i]
		srcCol := t.Column(dstCol.id)
		if srcCol != nil {
			srcCol.CopyRowTo(dstCol, row)
		} else {
			dstCol.AppendZero()
		}
	}

	dst.entities = append(dst.entities, e)

	movedEntity, moved = t.RemoveRow(row)

	return dstRow, movedEntity, moved
}

func (t *Table) RemoveRow(row int) (id.ID, bool) {
	if row < 0 || row >= len(t.entities) {
		panic("index out of range")
	}

	for i := range t.columns {
		t.columns[i].SwapRemove(row)
	}

	// Swap Remove but for entities
	last := len(t.entities) - 1

	if row != last {
		t.entities[row] = t.entities[last]
	}

	t.entities = t.entities[:last]

	if row != last {
		return t.entities[row], true
	}

	return 0, false
}

func (t *Table) Entities() []id.ID {
	return t.entities
}
