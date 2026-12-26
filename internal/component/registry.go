package component

import (
	"reflect"

	"github.com/not-redd/kin/internal/id"
)

type Info struct {
	ID   	id.ID
	Type 	reflect.Type
	Size 	uintptr
	Align 	uintptr	
}

func (i Info) IsTag() bool {
	return i.Size == 0
}

type Registry struct {
	byYupe map[reflect.Type]Info
	byID   map[id.ID]Info
}

func NewRegistry() *Registry {
	return &Registry{
		byYupe: make(map[reflect.Type]Info),
		byID:   make(map[id.ID]Info),
	}
}

func (r *Registry) LookupByType(t reflect.Type) (Info, bool) {
	i, ok := r.byYupe[t]
	return i, ok
}

func (r *Registry) LookupByID(id id.ID) (Info, bool) {
	i, ok := r.byID[id]
	return i, ok
}

func (r *Registry) Register(info Info) {
	r.byYupe[info.Type] = info
	r.byID[info.ID] = info
}

