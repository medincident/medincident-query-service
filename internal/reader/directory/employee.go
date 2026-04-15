// Package directory exposes read methods against the denormalized
// projections.employee_cards row. This is the surface powering the
// employee directory list and the single-employee profile view.
package directory

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/samber/oops"
	"gorm.io/gorm"

	"github.com/medincident/medincident-query-service/internal/model"
)

// Bounds applied to List pagination. Readers reject inputs outside
// these ranges with a domain error.
const (
	listMinLimit     = 1
	listMaxLimit     = 500
	listDefaultLimit = 50
)

// Error codes emitted by EmployeeReader methods.
const (
	ErrCodeCardNotFound         = "employee_card_not_found"
	ErrCodeCardLoadFailed       = "employee_card_load_failed"
	ErrCodeCardCountFailed      = "employee_card_count_failed"
	ErrCodeListLimitOutOfRange  = "list_limit_out_of_range"
	ErrCodeListOffsetOutOfRange = "list_offset_out_of_range"
)

// EmployeeCardFilter is the shared filter struct for ListCards and
// CountCards. All pointer fields are optional; a nil pointer means
// "no constraint on this dimension".
type EmployeeCardFilter struct {
	OrganizationID *uuid.UUID
	ClinicID       *uuid.UUID
	DepartmentID   *uuid.UUID
	OnVacationNow  *bool
	Terminated     *bool
	Search         string
}

// ListEmployeeCardsQuery is the input to ListCards. Limit zero maps
// to listDefaultLimit; any other value is clamped to
// [listMinLimit, listMaxLimit]. Offset must be non-negative.
type ListEmployeeCardsQuery struct {
	Filter EmployeeCardFilter
	Limit  int
	Offset int
}

// normalize validates and normalizes the pagination fields in place.
func (q *ListEmployeeCardsQuery) normalize() error {
	if q.Offset < 0 {
		return oops.In("reader.directory.employee").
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
		return oops.In("reader.directory.employee").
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

// EmployeeReader exposes read methods for the EmployeeCard projection.
type EmployeeReader struct {
	db     *gorm.DB
	logger *zerolog.Logger
}

// NewEmployeeReader returns an EmployeeReader bound to the given
// gorm DB.
func NewEmployeeReader(db *gorm.DB, logger *zerolog.Logger) *EmployeeReader {
	return &EmployeeReader{db: db, logger: logger}
}

// GetCard returns the denormalized card row for a single employee.
// Returns an oops error with code employee_card_not_found when the
// row is absent.
func (r *EmployeeReader) GetCard(
	ctx context.Context,
	employeeID uuid.UUID,
) (*model.EmployeeCard, error) {
	var row model.EmployeeCard
	if err := r.db.WithContext(ctx).First(&row, "employee_id = ?", employeeID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, oops.In("reader.directory.employee").
				Code(ErrCodeCardNotFound).
				Public("Employee card not found.").
				With("employee_id", employeeID).
				Errorf("not found")
		}
		return nil, oops.In("reader.directory.employee").
			Code(ErrCodeCardLoadFailed).
			With("employee_id", employeeID).
			Wrap(err)
	}
	return &row, nil
}

// ListCards returns up to q.Limit employee cards matching the filter,
// ordered by updated_at DESC, employee_id DESC for stable pagination.
func (r *EmployeeReader) ListCards(
	ctx context.Context,
	q ListEmployeeCardsQuery,
) ([]*model.EmployeeCard, error) {
	if err := q.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.EmployeeCard
	tx := applyFilter(r.db.WithContext(ctx).Model(&model.EmployeeCard{}), q.Filter).
		Order("updated_at DESC, employee_id DESC").
		Limit(q.Limit).
		Offset(q.Offset)
	if err := tx.Find(&rows).Error; err != nil {
		return nil, oops.In("reader.directory.employee").
			Code(ErrCodeCardLoadFailed).
			Wrap(err)
	}
	return rows, nil
}

// CountCards returns the total number of employee cards matching the
// filter. Callers use it to render pagination controls.
func (r *EmployeeReader) CountCards(
	ctx context.Context,
	f EmployeeCardFilter,
) (int64, error) {
	var total int64
	tx := applyFilter(r.db.WithContext(ctx).Model(&model.EmployeeCard{}), f)
	if err := tx.Count(&total).Error; err != nil {
		return 0, oops.In("reader.directory.employee").
			Code(ErrCodeCardCountFailed).
			Wrap(err)
	}
	return total, nil
}

// applyFilter returns tx with every non-nil dimension of f added as
// a WHERE clause.
func applyFilter(tx *gorm.DB, f EmployeeCardFilter) *gorm.DB {
	if f.OrganizationID != nil {
		tx = tx.Where("organization_id = ?", *f.OrganizationID)
	}
	if f.ClinicID != nil {
		tx = tx.Where("clinic_id = ?", *f.ClinicID)
	}
	if f.DepartmentID != nil {
		tx = tx.Where("department_id = ?", *f.DepartmentID)
	}
	if f.OnVacationNow != nil {
		if *f.OnVacationNow {
			tx = tx.Where("current_vacation_id IS NOT NULL")
		} else {
			tx = tx.Where("current_vacation_id IS NULL")
		}
	}
	if f.Terminated != nil {
		if *f.Terminated {
			tx = tx.Where("terminated_at IS NOT NULL")
		} else {
			tx = tx.Where("terminated_at IS NULL")
		}
	}
	if pattern := strings.TrimSpace(f.Search); pattern != "" {
		like := "%" + pattern + "%"
		tx = tx.Where("display_name ILIKE ? OR email ILIKE ?", like, like)
	}
	return tx
}
