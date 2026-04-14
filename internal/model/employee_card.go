package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/guregu/null/v6"
)

// EmployeeCard is the denormalized read-model row powering single-look
// employee profile queries and list directory results. It duplicates
// the parent organization/clinic/department names so a reader never
// needs a JOIN for the common case.
type EmployeeCard struct {
	EmployeeID            uuid.UUID `gorm:"primaryKey"`
	ZitadelUserID         string
	FirstName             null.String
	LastName              null.String
	DisplayName           null.String
	Email                 null.String
	OrganizationID        uuid.UUID
	OrganizationName      null.String
	ClinicID              *uuid.UUID
	ClinicName            null.String
	DepartmentID          uuid.UUID
	DepartmentName        null.String
	Position              null.String
	TerminatedAt          null.Time
	CurrentVacationID     *uuid.UUID
	CurrentVacationEndsAt null.Time
	NextVacationID        *uuid.UUID
	NextVacationStartsAt  null.Time
	EventSequence         int64
	UpdatedAt             time.Time
}

func (EmployeeCard) TableName() string { return "projections.employee_cards" }
