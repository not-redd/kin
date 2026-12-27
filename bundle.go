package kin

import (
	"github.com/not-redd/kin/internal/component"
	"github.com/not-redd/kin/internal/id"
)

// fieldPlan says where one bundle field goes.
type fieldPlan struct {
	offset uintptr           // where the field starts inside the bundle struct
	col    *component.Column // the column it is copied into (tags have no field plan)
	id     id.ID             // the component ID
}

// bundlePlan is everything Spawn needs for one bundle type, computed once.
type bundlePlan struct {
	table  *component.Table // the table every entity of this bundle goes into
	ids    []id.ID          // it should be sorted
	fields []fieldPlan      // one per data field (tags skipped)
}
