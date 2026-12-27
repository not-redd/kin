package component

import (
	"reflect"
	"testing"
	"unsafe"

	"github.com/not-redd/kin/internal/id"
)

type position struct{ X, Y float64 }
type tag struct{}
type named struct{ Name string }
type nested struct {
	A int
	B struct{ Items []int }
}

func TestCheckNeedGCScan(t *testing.T) {
	tests := []struct {
		name string
		typ  reflect.Type
		want bool
	}{
		// no pointers
		{"int", reflect.TypeFor[int](), false},
		{"float64", reflect.TypeFor[float64](), false},
		{"bool", reflect.TypeFor[bool](), false},
		{"uintptr", reflect.TypeFor[uintptr](), false},
		{"complex128", reflect.TypeFor[complex128](), false},
		{"[4]int", reflect.TypeFor[[4]int](), false},
		{"struct of floats", reflect.TypeFor[position](), false},
		{"empty struct", reflect.TypeFor[tag](), false},
		{"zero-length array of pointers", reflect.TypeFor[[0]*int](), false},
		{"zero-length array of ints", reflect.TypeFor[[0]int](), false},
		{"struct with zero-length func array", reflect.TypeFor[struct {
			X int
			_ [0]func()
		}](), false},

		// pointers
		{"string", reflect.TypeFor[string](), true},
		{"pointer", reflect.TypeFor[*int](), true},
		{"unsafe.Pointer", reflect.TypeFor[unsafe.Pointer](), true},
		{"slice", reflect.TypeFor[[]int](), true},
		{"map", reflect.TypeFor[map[int]int](), true},
		{"chan", reflect.TypeFor[chan int](), true},
		{"func", reflect.TypeFor[func()](), true},
		{"interface", reflect.TypeFor[any](), true},
		{"struct with string", reflect.TypeFor[named](), true},
		{"array of strings", reflect.TypeFor[[2]string](), true},
		{"nested struct with slice", reflect.TypeFor[nested](), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckNeedGCScan(tt.typ); got != tt.want {
				t.Errorf("CheckNeedGCScan(%v) = %v, want %v", tt.typ, got, tt.want)
			}
		})
	}
}

func TestAddComputesInfo(t *testing.T) {
	r := NewRegistry()
	r.Add[position](id.NewEntity(0, 1))
	r.Add[tag](id.NewEntity(0, 2))
	r.Add[named](id.NewEntity(0, 3))

	tests := []struct {
		name       string
		typ        reflect.Type
		size       uintptr
		align      uintptr
		needGCScan bool
		isTag      bool
	}{
		{"position", reflect.TypeFor[position](), 16, 8, false, false},
		{"tag", reflect.TypeFor[tag](), 0, 1, false, true},
		{"named", reflect.TypeFor[named](), 16, 8, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, ok := r.LookupByType(tt.typ)
			if !ok {
				t.Fatalf("LookupByType(%v) not found", tt.typ)
			}
			if info.Type != tt.typ {
				t.Errorf("Type = %v, want %v", info.Type, tt.typ)
			}
			if info.Size != tt.size {
				t.Errorf("Size = %d, want %d", info.Size, tt.size)
			}
			if info.Align != tt.align {
				t.Errorf("Align = %d, want %d", info.Align, tt.align)
			}
			if info.NeedGCScan != tt.needGCScan {
				t.Errorf("NeedGCScan = %v, want %v", info.NeedGCScan, tt.needGCScan)
			}
			if info.IsTag() != tt.isTag {
				t.Errorf("IsTag() = %v, want %v", info.IsTag(), tt.isTag)
			}
		})
	}
}

func TestLookupByTypeAndIDAgree(t *testing.T) {
	r := NewRegistry()
	c := id.NewEntity(0, 7)
	if !r.Add[position](c) {
		t.Fatalf("Add returned false for a new type")
	}

	byType, ok := r.LookupByType(reflect.TypeFor[position]())
	if !ok {
		t.Fatalf("LookupByType: not found")
	}
	byID, ok := r.LookupByID(c)
	if !ok {
		t.Fatalf("LookupByID: not found")
	}
	if byType != byID {
		t.Errorf("lookups disagree: byType %+v, byID %+v", byType, byID)
	}
	if byType.ID != c {
		t.Errorf("ID = %#016x, want %#016x", uint64(byType.ID), uint64(c))
	}
}

func TestLookupUnknown(t *testing.T) {
	r := NewRegistry()
	if _, ok := r.LookupByType(reflect.TypeFor[position]()); ok {
		t.Errorf("LookupByType found an unregistered type")
	}
	if _, ok := r.LookupByID(id.NewEntity(0, 1)); ok {
		t.Errorf("LookupByID found an unregistered id")
	}
}

func TestAddRejectsDuplicates(t *testing.T) {
	r := NewRegistry()
	first := id.NewEntity(0, 1)
	r.Add[position](first)

	if r.Add[position](id.NewEntity(0, 2)) {
		t.Errorf("Add accepted the same type twice")
	}
	if r.Add[named](first) {
		t.Errorf("Add accepted the same id for a second type")
	}

	// The original registration must be untouched.
	info, _ := r.LookupByType(reflect.TypeFor[position]())
	if info.ID != first {
		t.Errorf("position now maps to %#016x, want %#016x", uint64(info.ID), uint64(first))
	}
	if _, ok := r.LookupByID(id.NewEntity(0, 2)); ok {
		t.Errorf("rejected Add still stored its id")
	}
	if info, _ := r.LookupByID(first); info.Type != reflect.TypeFor[position]() {
		t.Errorf("id now maps to %v, want position", info.Type)
	}
}

// AddType is the reflect.Type version of Add[T]: both must record the same Info.
func TestAddTypeMatchesAdd(t *testing.T) {
	a, b := NewRegistry(), NewRegistry()
	c := id.NewEntity(0, 1)

	if !a.Add[named](c) {
		t.Fatalf("Add[named] returned false")
	}
	if !b.AddType(reflect.TypeFor[named](), c) {
		t.Fatalf("AddType(named) returned false")
	}

	ia, _ := a.LookupByType(reflect.TypeFor[named]())
	ib, _ := b.LookupByType(reflect.TypeFor[named]())
	if ia != ib {
		t.Errorf("Add[T] recorded %+v, AddType recorded %+v", ia, ib)
	}
}

func TestAddTypeRejectsDuplicates(t *testing.T) {
	r := NewRegistry()
	r.AddType(reflect.TypeFor[position](), id.NewEntity(0, 1))

	if r.AddType(reflect.TypeFor[position](), id.NewEntity(0, 2)) {
		t.Errorf("AddType accepted the same type twice")
	}
	if r.AddType(reflect.TypeFor[named](), id.NewEntity(0, 1)) {
		t.Errorf("AddType accepted the same id twice")
	}
}
