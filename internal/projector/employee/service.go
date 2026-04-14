// Package employee provides the projector for all events in the
// medincident.event.employee.v1 proto package. It owns:
//
//   - projections.employees                 (base row per worker)
//   - projections.employee_vacations        (one row per vacation)
//   - projections.employee_cards            (denormalized read model)
//   - counter deltas on organization_counters / clinic_counters /
//     department_counters for employee-related events
//
// All handlers are idempotent under the event_sequence monotonic
// guard plumbed through consumer.ParseMedincidentSeq.
package employee

import (
	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

// Projector is the single entry point for every employee-domain
// handler. Constructors take it by pointer; the consumer wires one
// Projector instance per process.
type Projector struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewProjector returns a new employee Projector wrapping the given
// GORM database and logger.
func NewProjector(db *gorm.DB, logger *zerolog.Logger) *Projector {
	return &Projector{db: db, logger: logger}
}

// Error codes emitted by handlers in this package.
const (
	ErrCodeEmployeeAggregateIDInvalid = "employee_aggregate_id_invalid"
	ErrCodeEmployeeProjectionFailed   = "employee_projection_failed"
	ErrCodeVacationProjectionFailed   = "vacation_projection_failed"
)
