package id

import "testing"

// maxField is the largest value that fits a 30-bit field
// (generation/relationship in bits 59..30, index/target in bits 29..0).
const maxField = 1<<30 - 1

func TestIdFields(t *testing.T) {
	tests := []struct {
		name   string
		id     ID
		isPair bool
		low    uint32 // index (entity) or target (pair)
		high   uint32 // generation (entity) or relationship (pair)
	}{
		{"entity", 0x0000_0000_8000_0007, false, 7, 2},
		{"pair", 0x8000_004B_0000_0007, true, 7, 300},
		{"entity max fields", 0x0FFF_FFFF_FFFF_FFFF, false, maxField, maxField},
		{"pair max relationship", 0x8FFF_FFFF_C000_0001, true, 1, maxField},
		{"zero", 0, false, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.id.IsPair(); got != tt.isPair {
				t.Errorf("IsPair() = %v, want %v", got, tt.isPair)
			}
			if got := tt.id.IndexOrTarget(); got != tt.low {
				t.Errorf("IndexOrTarget() = %d, want %d", got, tt.low)
			}
			if got := tt.id.GenerationOrRelationship(); got != tt.high {
				t.Errorf("GenerationOrRelationship() = %d, want %d", got, tt.high)
			}
		})
	}
}

func TestNewEntityRoundTrip(t *testing.T) {
	tests := []struct {
		name       string
		generation uint32
		index      uint32
		want       ID
	}{
		{"zero", 0, 0, 0},
		{"generation 1 starts at bit 30", 1, 0, 0x0000_0000_4000_0000},
		{"small", 2, 7, 0x0000_0000_8000_0007},
		{"max index", 0, maxField, 0x0000_0000_3FFF_FFFF},
		{"max generation", maxField, 0, 0x0FFF_FFFF_C000_0000},
		{"max both", maxField, maxField, 0x0FFF_FFFF_FFFF_FFFF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEntity(tt.generation, tt.index)
			if e != tt.want {
				t.Errorf("NewEntity(%d, %d) = %#016x, want %#016x", tt.generation, tt.index, uint64(e), uint64(tt.want))
			}
			if e.IsPair() {
				t.Errorf("NewEntity(%d, %d).IsPair() = true, want false", tt.generation, tt.index)
			}
			if got := e.IndexOrTarget(); got != tt.index {
				t.Errorf("index = %d, want %d", got, tt.index)
			}
			if got := e.GenerationOrRelationship(); got != tt.generation {
				t.Errorf("generation = %d, want %d", got, tt.generation)
			}
		})
	}
}

func TestNewPairRoundTrip(t *testing.T) {
	tests := []struct {
		name         string
		relationship uint32
		target       uint32
		want         ID
	}{
		{"zero", 0, 0, 0x8000_0000_0000_0000},
		{"relationship 1 starts at bit 30", 1, 0, 0x8000_0000_4000_0000},
		{"small", 300, 7, 0x8000_004B_0000_0007},
		{"max target", 1, maxField, 0x8000_0000_7FFF_FFFF},
		{"max relationship", maxField, 1, 0x8FFF_FFFF_C000_0001},
		{"max both", maxField, maxField, 0x8FFF_FFFF_FFFF_FFFF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewPair(tt.relationship, tt.target)
			if p != tt.want {
				t.Errorf("NewPair(%d, %d) = %#016x, want %#016x", tt.relationship, tt.target, uint64(p), uint64(tt.want))
			}
			if !p.IsPair() {
				t.Errorf("NewPair(%d, %d).IsPair() = false, want true", tt.relationship, tt.target)
			}
			if got := p.IndexOrTarget(); got != tt.target {
				t.Errorf("target = %d, want %d", got, tt.target)
			}
			if got := p.GenerationOrRelationship(); got != tt.relationship {
				t.Errorf("relationship = %d, want %d", got, tt.relationship)
			}
		})
	}
}

// Reserved flag bits 62..60 must stay zero for every valid input.
func TestConstructorsLeaveReservedBitsZero(t *testing.T) {
	const reserved ID = 0x7 << 60
	ids := map[string]ID{
		"entity max": NewEntity(maxField, maxField),
		"pair max":   NewPair(maxField, maxField),
	}
	for name, v := range ids {
		if v&reserved != 0 {
			t.Errorf("%s: reserved bits set in %#016x", name, uint64(v))
		}
	}
}
