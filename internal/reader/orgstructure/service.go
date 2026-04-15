// Package orgstructure exposes read methods against the organizational
// structure projections. Transport (gRPC/HTTP) is plugged in at a
// higher layer; readers take plain Go inputs and return read-model
// structs directly.
package orgstructure

import (
	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

// Bounds applied to List pagination. Readers reject inputs outside
// these ranges with a domain error.
const (
	listMinLimit     = 1
	listMaxLimit     = 500
	listDefaultLimit = 50
)

// OrganizationReader exposes read methods for the Organization
// projection.
type OrganizationReader struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewOrganizationReader returns an OrganizationReader bound to the
// given gorm DB.
func NewOrganizationReader(db *gorm.DB, logger *zerolog.Logger) *OrganizationReader {
	return &OrganizationReader{db: db, logger: logger}
}

// ClinicReader exposes read methods for the Clinic projection.
type ClinicReader struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewClinicReader returns a ClinicReader bound to the given gorm DB.
func NewClinicReader(db *gorm.DB, logger *zerolog.Logger) *ClinicReader {
	return &ClinicReader{db: db, logger: logger}
}

// DepartmentReader exposes read methods for the Department projection.
type DepartmentReader struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewDepartmentReader returns a DepartmentReader bound to the given
// gorm DB.
func NewDepartmentReader(db *gorm.DB, logger *zerolog.Logger) *DepartmentReader {
	return &DepartmentReader{db: db, logger: logger}
}
