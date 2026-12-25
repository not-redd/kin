package id

// An ID is a 64-bit value that identifies something which can be added to an entity: either
// a single entity (used as an entity, component, or tag), or a pair of two entities (Relationship, Target).
//
// Bit layout (bit 63 is the most significant bit, bit 0 the least):
//
//	 63    60 59                                                       0
//	┌───────┬──────────────────────────────────────────────────────────┐
//	│ flags │                        data                              │
//	│ 4 bit │                       60 bit                             │
//	└───────┴──────────────────────────────────────────────────────────┘
//
// Flags:
//
//	bit 63  PAIR      0 = single entity (entity/component/tag)
//	                  1 = pair (Relationship, Target)
//	bit 62  reserved
//	bit 61  reserved
//	bit 60  reserved
//
// Entity layout:
//
//	 63    60 59                         32 31                              0
//	┌────────┬─────────────────────────────┬────────────────────────────────┐
//	│ flags  │         generation          │             index              │
//	│ 4 bit  │           30 bit            │             30 bit             │
//	└────────┴─────────────────────────────┴────────────────────────────────┘
//
//	flags       bits 63..60  PAIR (bit 63) = 0; bits 62..60 reserved, must be 0.
//	generation  bits 59..30  incremented each time the index is recycled;
//	                         a handle whose generation does not match is stale.
//	index       bits 29..0   slot in the entity index; identifies the entity.
//
// Pair layout:
//
//	 63    60 59                         32 31                              0
//	┌────────┬─────────────────────────────┬────────────────────────────────┐
//	│ flags  │        relationship         │             target             │
//	│ 4 bit  │           30 bit            │             30 bit             │
//	└────────┴─────────────────────────────┴────────────────────────────────┘
//
//	flags         bits 63..60  PAIR (bit 63) = 1; bits 62..60 reserved, must be 0.
//	relationship  bits 59..30  index of the relationship entity (generation dropped).
//	target        bits 29..0   index of the target entity (generation dropped).
type ID uint64

const (
	pairBit        ID = 63
	GenerationBits ID = 30
	IndexBits      ID = 30

	pairFlag                     ID = 1 << pairBit
	generationOrRelationshipMask ID = ((1 << GenerationBits) - 1)
	indexMask                    ID = (1 << IndexBits) - 1
)

func NewEntity(generation, index uint32) ID {
	return ID((uint64(generation) << uint64(GenerationBits)) | uint64(index))
}

func NewPair(relationship, target uint32) ID {
	return ID(uint64(pairFlag) | (uint64(relationship) << uint64(GenerationBits)) | uint64(target))
}

func (id ID) IsPair() bool {
	return id&pairFlag != 0
}

func (id ID) IndexOrTarget() uint32 {
	return uint32(id & indexMask)
}

func (id ID) Index() uint32 {
	return uint32(id & indexMask)
}

func (id ID) GenerationOrRelationship() uint32 {
	return uint32((id >> GenerationBits) & generationOrRelationshipMask)
}

func (id ID) Generation() uint32 {
	return uint32((id >> GenerationBits) & generationOrRelationshipMask)
}
