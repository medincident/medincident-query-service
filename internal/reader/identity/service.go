// Package identity exposes read methods against the Zitadel passthrough
// projections (users and sessions).
package identity

import (
	"github.com/rs/zerolog"
	"github.com/samber/oops"
	"gorm.io/gorm"
)

// Bounds applied to List pagination. Readers reject inputs outside
// these ranges with a domain error.
const (
	listMinLimit     = 1
	listMaxLimit     = 500
	listDefaultLimit = 50
)

// Error codes emitted by pagination validators.
const (
	ErrCodeListLimitOutOfRange  = "list_limit_out_of_range"
	ErrCodeListOffsetOutOfRange = "list_offset_out_of_range"
)

// ListQuery is the input shared by every List method. Zero Limit maps
// to listDefaultLimit.
type ListQuery struct {
	Limit  int
	Offset int
}

// normalize validates and normalizes the pagination fields in place.
func (q *ListQuery) normalize() error {
	if q.Offset < 0 {
		return oops.In("reader.identity").
			Code(ErrCodeListOffsetOutOfRange).
			Public("List offset must be non-negative.").
			With("field", "offset").
			With("actual_value", q.Offset).
			Errorf("offset out of range")
	}
	if q.Limit == 0 {
		q.Limit = listDefaultLimit
		return nil
	}
	if q.Limit < listMinLimit || q.Limit > listMaxLimit {
		return oops.In("reader.identity").
			Code(ErrCodeListLimitOutOfRange).
			Public("List limit is out of range.").
			With("field", "limit").
			With("actual_value", q.Limit).
			With("min_value", listMinLimit).
			With("max_value", listMaxLimit).
			Errorf("limit out of range")
	}
	return nil
}

// UserReader exposes read methods for the User projection.
type UserReader struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewUserReader returns a UserReader bound to the given gorm DB.
func NewUserReader(db *gorm.DB, logger *zerolog.Logger) *UserReader {
	return &UserReader{db: db, logger: logger}
}

// SessionReader exposes read methods for the Session projection.
type SessionReader struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewSessionReader returns a SessionReader bound to the given gorm DB.
func NewSessionReader(db *gorm.DB, logger *zerolog.Logger) *SessionReader {
	return &SessionReader{db: db, logger: logger}
}
