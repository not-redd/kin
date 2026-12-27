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
	switch t.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Complex64, reflect.Complex128:
		return false

	case reflect.String, reflect.Pointer, reflect.UnsafePointer,
		reflect.Slice, reflect.Map, reflect.Chan, reflect.Func, reflect.Interface:
		return true

	case reflect.Array:
		// if it is fixed-size, check element type
		if t.Len() > 0 && CheckNeedGCScan(t.Elem()) {
			return true
		}
		return false

	case reflect.Struct:
		for field := range t.Fields() {
			if CheckNeedGCScan(field.Type) {
				return true
			}
		}
		return false

	default:
		// we mark it as needing GC scan since it is an unknown kind, we do it for safety
		return true
	}
}

// AddType registers t as component c. Returns false if t or c is already registered.
func (r *Registry) AddType(t reflect.Type, id id.ID) bool {

	if _, ok := r.byID[id]; ok {
		return false
	}
	if _, ok := r.byType[t]; ok {
		return false
	}

	info := Info{
		ID:         id,
		Type:       t,
		Size:       uintptr(t.Size()),
		Align:      uintptr(t.Align()),
		NeedGCScan: CheckNeedGCScan(t),
	}
	r.byType[t] = info
	r.byID[id] = info
	return true
}

// Add registers T as component c.
func (r *Registry) Add[T any](c id.ID) bool {
	return r.AddType(reflect.TypeFor[T](), c) // 變成一行，交給 AddType
}
