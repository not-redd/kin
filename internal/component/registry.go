package component

import (
	"reflect"

	"github.com/not-redd/kin/internal/id"
)

type Info struct {
	ID         id.ID
	Type       reflect.Type
	Size       uintptr
	Align      uintptr
	NeedGCScan bool
}

func (i Info) IsTag() bool {
	return i.Size == 0
}

type Registry struct {
	byType map[reflect.Type]Info
	byID   map[id.ID]Info
}

func NewRegistry() *Registry {
	return &Registry{
		byType: make(map[reflect.Type]Info),
		byID:   make(map[id.ID]Info),
	}
}

func (r *Registry) LookupByType(t reflect.Type) (Info, bool) {
	i, ok := r.byType[t]
	return i, ok
}

func (r *Registry) LookupByID(id id.ID) (Info, bool) {
	i, ok := r.byID[id]
	return i, ok
}

func CheckNeedGCScan(t reflect.Type) bool {
	return t.Kind() != reflect.Struct || t.NumField() > 0
}

func (r *Registry) Add[T any](id id.ID) bool {

	if _, ok := r.byID[id]; ok {
		return false
	}
	if _, ok := r.byType[reflect.TypeFor[T]()]; ok {
		return false
	}

	t := reflect.TypeFor[T]()
	info := Info{
		ID:         id,
		Type:       t,
		Size:       uintptr(reflect.TypeOf(t).Size()),
		Align:      uintptr(reflect.TypeOf(t).Align()),
		NeedGCScan: CheckNeedGCScan(t),
	}
	r.byType[t] = info
	r.byID[id] = info
	return true
}
