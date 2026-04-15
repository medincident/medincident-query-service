package orgstructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/samber/oops"
	"gorm.io/gorm"

	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by OrganizationReader methods.
const (
	ErrCodeOrganizationNotFound    = "organization_not_found"
	ErrCodeOrganizationLoadFailed  = "organization_load_failed"
	ErrCodeOrganizationCountFailed = "organization_count_failed"
)

// Get returns the Organization projection row for the given id.
// Returns an oops error with code organization_not_found when the row
// is absent.
func (r *OrganizationReader) Get(
	ctx context.Context,
	id uuid.UUID,
) (*model.Organization, error) {
	var row model.Organization
	if err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, oops.In("reader.orgstructure.organization").
				Code(ErrCodeOrganizationNotFound).
				Public("Organization not found.").
				With("organization_id", id).
				Errorf("not found")
		}
		return nil, oops.In("reader.orgstructure.organization").
			Code(ErrCodeOrganizationLoadFailed).
			With("organization_id", id).
			Wrap(err)
	}
	return &row, nil
}

// List returns up to query.Limit organizations, ordered by created_at
// descending so the most recently created projections come first.
// Pagination inputs are validated before the query runs.
func (r *OrganizationReader) List(
	ctx context.Context,
	query ListQuery,
) ([]*model.Organization, error) {
	if err := query.normalize(); err != nil {
		return nil, err
	}
	var rows []*model.Organization
	err := r.db.WithContext(ctx).
		Order("created_at DESC, id DESC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&rows).Error
	if err != nil {
		return nil, oops.In("reader.orgstructure.organization").
			Code(ErrCodeOrganizationLoadFailed).
			Wrap(err)
	}
	return rows, nil
}

// Count returns the total number of projected organizations. Useful
// for rendering pagination controls without paging through every row.
func (r *OrganizationReader) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).
		Model(&model.Organization{}).
		Count(&total).Error; err != nil {
		return 0, oops.In("reader.orgstructure.organization").
			Code(ErrCodeOrganizationCountFailed).
			Wrap(err)
	}
	return total, nil
}
