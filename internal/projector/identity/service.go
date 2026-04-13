// Package identity contains the projector for Zitadel passthrough
// events: user lifecycle (UserHumanAdded, UserHumanProfileChanged,
// UserHumanEmailChanged, UserHumanEmailVerified) and session lifecycle
// (SessionAdded, SessionUserChecked). The aggregate ids here are
// opaque Zitadel strings, so every primary key in the projection
// schema is TEXT — see internal/model/user.go and session.go.
package identity

import (
	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

// Projector applies zitadel.users and zitadel.sessions events to the
// read-model tables under the projections schema.
type Projector struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewProjector returns a Projector bound to the given gorm DB.
func NewProjector(db *gorm.DB, logger *zerolog.Logger) *Projector {
	return &Projector{db: db, logger: logger}
}
