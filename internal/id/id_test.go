package id

import "testing"

func TestIdFields(t *testing.T) {
	tests := []struct {
		name   string
		id     ID
		isPair bool
		low    uint32 // index (entity) or target (pair)
		high   uint32 // generation (entity) or relationship (pair)
	}{
		{"entity", 0x0000_0002_0000_0007, false, 7, 2},
		{"pair", 0x8000_012C_0000_0007, true, 7, 300},
		{"entity max fields", 0x0FFF_FFFF_FFFF_FFFF, false, 0xFFFF_FFFF, 0x0FFF_FFFF},
		{"pair max relationship", 0x8FFF_FFFF_0000_0001, true, 1, 0x0FFF_FFFF},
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
