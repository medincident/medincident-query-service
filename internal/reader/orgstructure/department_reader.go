package orgstructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/samber/oops"
	"gorm.io/gorm"

	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by DepartmentReader methods.
const (
	ErrCodeDepartmentNotFound    = "department_not_found"
	ErrCodeDepartmentLoadFailed  = "department_load_failed"
	ErrCodeDepartmentCountFailed = "department_count_failed"
)

// Get returns the Department projection row for the given id.
func (r *DepartmentReader) Get(
	ctx context.Context,
	id uuid.UUID,
) (*model.Department, error) {
	var row model.Department
	if err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, oops.In("reader.orgstructure.department").
				Code(ErrCodeDepartmentNotFound).
				Public("Department not found.").
				With("department_id", id).
				Errorf("not found")
		}
		return nil, oops.In("reader.orgstructure.department").
			Code(ErrCodeDepartmentLoadFailed).
			With("department_id", id).
			Wrap(err)
	}
	return &row, nil
}

// List returns up to query.Limit departments, ordered by created_at
// descending.
func (r *DepartmentReader) List(
	ctx context.Context,
	query ListQuery,
) ([]*model.Department, error) {
	if err := query.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.Department
	err := r.db.WithContext(ctx).
		Order("created_at DESC, id DESC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&rows).Error
	if err != nil {
		return nil, oops.In("reader.orgstructure.department").
			Code(ErrCodeDepartmentLoadFailed).
			Wrap(err)
	}
	return rows, nil
}

// ListByClinic returns up to query.Limit departments that belong to
// the given clinic, ordered by created_at DESC.
func (r *DepartmentReader) ListByClinic(
	ctx context.Context,
	clinicID uuid.UUID,
	query ListQuery,
) ([]*model.Department, error) {
	if err := query.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.Department
	err := r.db.WithContext(ctx).
		Where("clinic_id = ?", clinicID).
		Order("created_at DESC, id DESC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&rows).Error
	if err != nil {
		return nil, oops.In("reader.orgstructure.department").
			Code(ErrCodeDepartmentLoadFailed).
			With("clinic_id", clinicID).
			Wrap(err)
	}
	return rows, nil
}

// Count returns the total number of projected departments.
func (r *DepartmentReader) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).
		Model(&model.Department{}).
		Count(&total).Error; err != nil {
		return 0, oops.In("reader.orgstructure.department").
			Code(ErrCodeDepartmentCountFailed).
			Wrap(err)
	}
	return total, nil
}

// CountByClinic returns the number of departments projected for a
// given clinic.
func (r *DepartmentReader) CountByClinic(
	ctx context.Context,
	clinicID uuid.UUID,
) (int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).
		Model(&model.Department{}).
		Where("clinic_id = ?", clinicID).
		Count(&total).Error; err != nil {
		return 0, oops.In("reader.orgstructure.department").
			Code(ErrCodeDepartmentCountFailed).
			With("clinic_id", clinicID).
			Wrap(err)
	}
	return total, nil
}
