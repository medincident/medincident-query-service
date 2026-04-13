package model

import (
	"time"

	"github.com/guregu/null/v6"
	"gorm.io/datatypes"
)

// Session is the read-model projection of a Zitadel session.
//
// Zitadel session lifecycle is:
//   - SessionAdded   — row inserted with user_agent (UserID empty until a user check)
//   - UserChecked    — user_id, user_resource_owner, checked_at set/updated
//
// UserAgent is stored as JSONB: the wire type is a nested message with
// maps and optional fields, and readers currently only need to round-trip
// it rather than query inside it. Keeping it opaque also means future
// UserAgent proto evolutions do not touch the schema.
type Session struct {
	ID                string         `gorm:"column:id;primaryKey;<-:create"`
	UserID            null.String    `gorm:"column:user_id;<-"`
	UserResourceOwner null.String    `gorm:"column:user_resource_owner;<-"`
	PreferredLanguage null.String    `gorm:"column:preferred_language;<-"`
	CheckedAt         null.Time      `gorm:"column:checked_at;<-"`
	UserAgent         datatypes.JSON `gorm:"column:user_agent;<-"`
	CreatedAt         time.Time      `gorm:"column:created_at;<-:create"`
	UpdatedAt         time.Time      `gorm:"column:updated_at;<-"`
}

func (Session) TableName() string { return "projections.sessions" }
