package orgstructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/samber/oops"
	"gorm.io/gorm"

	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by ClinicReader methods.
const (
	ErrCodeClinicNotFound    = "clinic_not_found"
	ErrCodeClinicLoadFailed  = "clinic_load_failed"
	ErrCodeClinicCountFailed = "clinic_count_failed"
)

// Get returns the Clinic projection row for the given id.
func (r *ClinicReader) Get(
	ctx context.Context,
	id uuid.UUID,
) (*model.Clinic, error) {
	var row model.Clinic
	if err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, oops.In("reader.orgstructure.clinic").
				Code(ErrCodeClinicNotFound).
				Public("Clinic not found.").
				With("clinic_id", id).
				Errorf("not found")
		}
		return nil, oops.In("reader.orgstructure.clinic").
			Code(ErrCodeClinicLoadFailed).
			With("clinic_id", id).
			Wrap(err)
	}
	return &row, nil
}

// List returns up to query.Limit clinics, ordered by created_at DESC.
func (r *ClinicReader) List(
	ctx context.Context,
	query ListQuery,
) ([]*model.Clinic, error) {
	if err := query.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.Clinic
	err := r.db.WithContext(ctx).
		Order("created_at DESC, id DESC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&rows).Error
	if err != nil {
		return nil, oops.In("reader.orgstructure.clinic").
			Code(ErrCodeClinicLoadFailed).
			Wrap(err)
	}
	return rows, nil
}

// ListByOrganization returns up to query.Limit clinics that belong to
// the given organization, ordered by created_at DESC.
func (r *ClinicReader) ListByOrganization(
	ctx context.Context,
	organizationID uuid.UUID,
	query ListQuery,
) ([]*model.Clinic, error) {
	if err := query.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.Clinic
	err := r.db.WithContext(ctx).
		Where("organization_id = ?", organizationID).
		Order("created_at DESC, id DESC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&rows).Error
	if err != nil {
		return nil, oops.In("reader.orgstructure.clinic").
			Code(ErrCodeClinicLoadFailed).
			With("organization_id", organizationID).
			Wrap(err)
	}
	return rows, nil
}

// Count returns the total number of projected clinics.
func (r *ClinicReader) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).
		Model(&model.Clinic{}).
		Count(&total).Error; err != nil {
		return 0, oops.In("reader.orgstructure.clinic").
			Code(ErrCodeClinicCountFailed).
			Wrap(err)
	}
	return total, nil
}

// CountByOrganization returns the number of clinics projected for a
// given organization.
func (r *ClinicReader) CountByOrganization(
	ctx context.Context,
	organizationID uuid.UUID,
) (int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).
		Model(&model.Clinic{}).
		Where("organization_id = ?", organizationID).
		Count(&total).Error; err != nil {
		return 0, oops.In("reader.orgstructure.clinic").
			Code(ErrCodeClinicCountFailed).
			With("organization_id", organizationID).
			Wrap(err)
	}
	return total, nil
}
