package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/guregu/null/v6"
)

// Organization is the read-model projection of the Organization
// aggregate. ID and CreatedAt are set once by the OrganizationCreated
// event; every other field is rewritten on subsequent events.
type Organization struct {
	ID           uuid.UUID   `gorm:"primaryKey;<-:create"`
	Name         string      `gorm:"<-"`
	Description  null.String `gorm:"<-"`
	LegalAddress Address     `gorm:"embedded;embeddedPrefix:legal_address_;<-"`
	CreatedAt    time.Time   `gorm:"<-:create"`
	UpdatedAt    time.Time   `gorm:"<-"`
}

// TableName pins the gorm mapping to the projections schema.
func (Organization) TableName() string { return "projections.organizations" }
