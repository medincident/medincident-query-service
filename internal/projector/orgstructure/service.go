// Package orgstructure contains the projector for the organizational
// structure aggregates (Organization / Clinic / Department). One
// projector type handles all three because they share a single gorm
// connection and every method is dispatched from the same consumer
// routing layer.
package orgstructure

import (
	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

// Projector applies medincident.event.organization/clinic/department
// events to the read-model tables under the projections schema.
type Projector struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewProjector returns a Projector bound to the given gorm DB.
func NewProjector(db *gorm.DB, logger *zerolog.Logger) *Projector {
	return &Projector{db: db, logger: logger}
}
