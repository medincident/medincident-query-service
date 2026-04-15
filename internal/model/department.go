package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/guregu/null/v6"
)

// Department is the read-model projection of the Department aggregate.
// ClinicID is carried in DepartmentCreated and is immutable.
type Department struct {
	ID          uuid.UUID   `gorm:"primaryKey;<-:create"`
	ClinicID    uuid.UUID   `gorm:"<-:create"`
	Name        string      `gorm:"<-"`
	Description null.String `gorm:"<-"`
	CreatedAt   time.Time   `gorm:"<-:create"`
	UpdatedAt   time.Time   `gorm:"<-"`
}

func (Department) TableName() string { return "projections.departments" }
