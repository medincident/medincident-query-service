package model

import "github.com/guregu/null/v6"

// Point is an optional geographic coordinate pair on a projection row.
// Both fields must be Valid together or both Invalid — the projector
// enforces this when it writes from the event; readers treat one-sided
// data as absent and return nil.
//
// Point is embedded flat into Address so the owning table's columns are
// named <prefix>_longitude and <prefix>_latitude.
type Point struct {
	Longitude null.Float `gorm:"<-"`
	Latitude  null.Float `gorm:"<-"`
}
