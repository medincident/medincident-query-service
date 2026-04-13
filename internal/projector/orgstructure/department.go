package orgstructure

import (
	"context"
	"time"

	"github.com/samber/oops"
	"gorm.io/gorm/clause"

	departmentv1 "github.com/medincident/medincident-query-service/gen/medincident/event/department/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by the Department projector methods.
const (
	ErrCodeDepartmentAggregateIDInvalid = "department_aggregate_id_invalid"
	ErrCodeDepartmentClinicIDInvalid    = "department_clinic_id_invalid"
	ErrCodeDepartmentProjectionFailed   = "department_projection_failed"
)

// ApplyDepartmentCreated upserts a fresh department projection.
// DoNothing on conflict preserves any subsequent updates that may
// have arrived earlier under out-of-order delivery.
func (p *Projector) ApplyDepartmentCreated(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	event *departmentv1.DepartmentCreated,
) error {
	id, err := parseAggregateID(aggregateID, ErrCodeDepartmentAggregateIDInvalid, "department")
	if err != nil {
		return err
	}
	clinicID, err := parseAggregateID(event.GetClinicId(), ErrCodeDepartmentClinicIDInvalid, "department.clinic")
	if err != nil {
		return err
	}

	row := model.Department{
		ID:          id,
		ClinicID:    clinicID,
		Name:        event.GetName(),
		Description: nullStringFromProto(event.Description),
		CreatedAt:   occurredAt.UTC(),
		UpdatedAt:   occurredAt.UTC(),
	}

	res := p.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&row)
	if res.Error != nil {
		return oops.In("projector.orgstructure.department").
			Code(ErrCodeDepartmentProjectionFailed).
			With("department_id", id).
			Wrap(res.Error)
	}
	return nil
}

// ApplyDepartmentDetailsChanged rewrites name+description. No-op when
// the row is absent (out-of-order delivery).
func (p *Projector) ApplyDepartmentDetailsChanged(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	event *departmentv1.DepartmentDetailsChanged,
) error {
	id, err := parseAggregateID(aggregateID, ErrCodeDepartmentAggregateIDInvalid, "department")
	if err != nil {
		return err
	}
	res := p.db.WithContext(ctx).
		Model(&model.Department{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"name":        event.GetName(),
			"description": nullStringFromProto(event.Description),
			"updated_at":  occurredAt.UTC(),
		})
	if res.Error != nil {
		return oops.In("projector.orgstructure.department").
			Code(ErrCodeDepartmentProjectionFailed).
			With("department_id", id).
			Wrap(res.Error)
	}
	if res.RowsAffected == 0 {
		p.logger.Debug().
			Str("department_id", id.String()).
			Msg("department details_changed before created; skipped")
	}
	return nil
}
