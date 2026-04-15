package model

import (
	"time"

	"github.com/google/uuid"
)

// OrganizationCounters is a single-row projection per organization of
// the counts the reader surface exposes inline. Vacation counts are
// NOT in here — they are computed at read time from employee_vacations.
type OrganizationCounters struct {
	OrganizationID   uuid.UUID `gorm:"primaryKey"`
	EmployeesTotal   int
	ClinicsTotal     int
	DepartmentsTotal int
	UpdatedAt        time.Time
}

func (OrganizationCounters) TableName() string { return "projections.organization_counters" }

type ClinicCounters struct {
	ClinicID         uuid.UUID `gorm:"primaryKey"`
	OrganizationID   uuid.UUID
	EmployeesTotal   int
	DepartmentsTotal int
	UpdatedAt        time.Time
}

func (ClinicCounters) TableName() string { return "projections.clinic_counters" }

type DepartmentCounters struct {
	DepartmentID   uuid.UUID `gorm:"primaryKey"`
	ClinicID       *uuid.UUID
	OrganizationID uuid.UUID
	EmployeesTotal int
	UpdatedAt      time.Time
}

func (DepartmentCounters) TableName() string { return "projections.department_counters" }
