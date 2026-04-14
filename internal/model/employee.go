package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/guregu/null/v6"
)

// Employee is the base projection row for a hired worker. Termination
// is a soft delete via terminated_at; the row stays queryable.
// ClinicID is nullable because an EmployeeHired event carries only
// organization_id and department_id; the clinic is back-filled when a
// later DepartmentCreated event materialises the parent row.
type Employee struct {
	ID             uuid.UUID `gorm:"primaryKey"`
	ZitadelUserID  string
	OrganizationID uuid.UUID
	ClinicID       *uuid.UUID
	DepartmentID   uuid.UUID
	Position       null.String
	HiredAt        time.Time
	TerminatedAt   null.Time
	EventSequence  int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (Employee) TableName() string { return "projections.employees" }

// EmployeeVacation tracks a single vacation period in its lifecycle
// state. The command side enforces non-overlap; this projection just
// records whatever the events say.
type EmployeeVacation struct {
	ID            uuid.UUID `gorm:"primaryKey"`
	EmployeeID    uuid.UUID
	State         string
	StartsAt      time.Time
	EndsAt        null.Time
	EventSequence int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (EmployeeVacation) TableName() string { return "projections.employee_vacations" }

// Vacation state constants used by the projector and drift detector.
const (
	VacationStateScheduled = "scheduled"
	VacationStateActive    = "active"
	VacationStateEnded     = "ended"
	VacationStateCancelled = "cancelled"
)
