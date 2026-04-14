package orgstructure

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/samber/oops"
	"gorm.io/gorm"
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
// have arrived earlier under out-of-order delivery. The call also
// initialises the department_counters row and bumps the parent
// clinic+organization counters, then back-fills clinic_id on any
// employees that were hired into this department before it existed
// (out-of-order delivery across aggregates).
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
	now := occurredAt.UTC()

	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return oops.In("projector.orgstructure.department").
				Code(ErrCodeDepartmentProjectionFailed).
				With("department_id", id).
				Wrap(err)
		}

		// Counter upserts (Task 16). The parent clinic row may not yet
		// exist under out-of-order delivery — we read organization_id
		// from projections.clinics; on miss we skip counter bumps and
		// rely on the back-fill/lazy-insert paths to recover.
		var clinicOrgID uuid.UUID
		if err := tx.Raw(
			`SELECT organization_id FROM projections.clinics WHERE id = ?`,
			clinicID,
		).Row().Scan(&clinicOrgID); err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				return oops.In("projector.orgstructure.department").
					Code(ErrCodeDepartmentProjectionFailed).
					With("clinic_id", clinicID).
					Wrap(err)
			}
			p.logger.Debug().
				Str("clinic_id", clinicID.String()).
				Str("department_id", id.String()).
				Msg("department_created: parent clinic not yet projected; deferring counter upserts")
		} else {
			if err := tx.Exec(`
INSERT INTO projections.department_counters
    (department_id, clinic_id, organization_id, employees_total, updated_at)
VALUES (?, ?, ?, 0, ?)
ON CONFLICT (department_id) DO NOTHING`,
				id, clinicID, clinicOrgID, now).Error; err != nil {
				return oops.In("projector.orgstructure.department").
					Code(ErrCodeDepartmentProjectionFailed).
					With("department_id", id).
					Wrap(err)
			}
			if err := tx.Exec(`
INSERT INTO projections.clinic_counters (clinic_id, organization_id, departments_total, updated_at)
VALUES (?, ?, 1, ?)
ON CONFLICT (clinic_id) DO UPDATE
SET departments_total = projections.clinic_counters.departments_total + 1,
    updated_at        = EXCLUDED.updated_at`,
				clinicID, clinicOrgID, now).Error; err != nil {
				return oops.In("projector.orgstructure.department").
					Code(ErrCodeDepartmentProjectionFailed).
					With("clinic_id", clinicID).
					Wrap(err)
			}
			if err := tx.Exec(`
INSERT INTO projections.organization_counters (organization_id, departments_total, updated_at)
VALUES (?, 1, ?)
ON CONFLICT (organization_id) DO UPDATE
SET departments_total = projections.organization_counters.departments_total + 1,
    updated_at        = EXCLUDED.updated_at`,
				clinicOrgID, now).Error; err != nil {
				return oops.In("projector.orgstructure.department").
					Code(ErrCodeDepartmentProjectionFailed).
					With("organization_id", clinicOrgID).
					Wrap(err)
			}
		}

		// Back-fill clinic_id on any employees hired before this
		// department existed (out-of-order event delivery across
		// aggregates). Task 15.
		type backfillRow struct {
			ID             uuid.UUID `gorm:"column:id"`
			OrganizationID uuid.UUID `gorm:"column:organization_id"`
		}
		var affected []backfillRow
		if err := tx.Raw(`
UPDATE projections.employees
   SET clinic_id = ?, updated_at = now()
 WHERE department_id = ? AND clinic_id IS NULL
RETURNING id, organization_id`,
			clinicID, id).Scan(&affected).Error; err != nil {
			return oops.In("projector.orgstructure.department").
				Code(ErrCodeDepartmentProjectionFailed).
				With("department_id", id).
				Wrap(err)
		}

		for _, r := range affected {
			if err := tx.Exec(`
INSERT INTO projections.clinic_counters (clinic_id, organization_id, employees_total, updated_at)
VALUES (?, ?, 1, ?)
ON CONFLICT (clinic_id) DO UPDATE
SET employees_total = projections.clinic_counters.employees_total + 1,
    updated_at      = EXCLUDED.updated_at`,
				clinicID, r.OrganizationID, now).Error; err != nil {
				return oops.In("projector.orgstructure.department").
					Code(ErrCodeDepartmentProjectionFailed).
					With("clinic_id", clinicID).
					Wrap(err)
			}
			if err := tx.Exec(`
UPDATE projections.employee_cards
   SET clinic_id   = ?,
       clinic_name = (SELECT name FROM projections.clinics WHERE id = ?),
       updated_at  = now()
 WHERE employee_id = ?`,
				clinicID, clinicID, r.ID).Error; err != nil {
				return oops.In("projector.orgstructure.department").
					Code(ErrCodeDepartmentProjectionFailed).
					With("employee_id", r.ID).
					Wrap(err)
			}
		}
		return nil
	})
}

// ApplyDepartmentDetailsChanged rewrites name+description. No-op when
// the row is absent (out-of-order delivery). Also back-fills the
// denormalised department_name column on any employee_cards pointing
// at this department.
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
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Department{}).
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
		if err := tx.Exec(`
UPDATE projections.employee_cards
   SET department_name = ?, updated_at = now()
 WHERE department_id = ?`,
			event.GetName(), id).Error; err != nil {
			return oops.In("projector.orgstructure.department").
				Code(ErrCodeDepartmentProjectionFailed).
				With("department_id", id).
				Wrap(err)
		}
		return nil
	})
}
