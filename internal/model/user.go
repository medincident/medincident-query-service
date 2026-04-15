package model

import (
	"time"

	"github.com/guregu/null/v6"
)

// User is the read-model projection of a Zitadel human user. Zitadel
// user ids are opaque strings (snowflake-like), so ID is TEXT rather
// than UUID. Gender is stored as int to preserve the proto enum value
// without locking the read model to proto-generated types.
type User struct {
	ID                string      `gorm:"column:id;primaryKey;<-:create"`
	UserName          string      `gorm:"column:user_name;<-"`
	FirstName         string      `gorm:"column:first_name;<-"`
	LastName          string      `gorm:"column:last_name;<-"`
	DisplayName       string      `gorm:"column:display_name;<-"`
	NickName          null.String `gorm:"column:nick_name;<-"`
	Email             string      `gorm:"column:email;<-"`
	EmailVerified     bool        `gorm:"column:email_verified;<-"`
	PreferredLanguage string      `gorm:"column:preferred_language;<-"`
	Gender            int32       `gorm:"column:gender;<-"`
	CreatedAt         time.Time   `gorm:"column:created_at;<-:create"`
	UpdatedAt         time.Time   `gorm:"column:updated_at;<-"`
}

func (User) TableName() string { return "projections.users" }
