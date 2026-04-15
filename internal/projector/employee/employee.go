package employee

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/samber/oops"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	employeev1 "github.com/medincident/medincident-query-service/gen/medincident/event/employee/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

// ApplyEmployeeHired inserts an employees row and applies the
// employees_total +1 delta on org/department counters. The clinic
// counter is deferred when the employee's clinic is unknown at hire
// time — a later DepartmentCreated event back-fills it.
func (p *Projector) ApplyEmployeeHired(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	ev *employeev1.EmployeeHired,
) error {
	empID, err := uuid.Parse(aggregateID)
	if err != nil {
		return oops.In("projector.employee.employee").
			Code(ErrCodeEmployeeAggregateIDInvalid).
			With("aggregate_id", aggregateID).
			Wrap(err)
	}
	orgID, err := uuid.Parse(ev.GetOrganizationId())
	if err != nil {
		return oops.In("projector.employee.employee").
			Code(ErrCodeEmployeeProjectionFailed).
			With("employee_id", empID).
			Wrap(err)
	}
	deptID, err := uuid.Parse(ev.GetDepartmentId())
	if err != nil {
		return oops.In("projector.employee.employee").
			Code(ErrCodeEmployeeProjectionFailed).
			With("employee_id", empID).
			Wrap(err)
	}

	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := model.Employee{
			ID:             empID,
			ZitadelUserID:  ev.GetZitadelUserId(),
			OrganizationID: orgID,
			ClinicID:       lookupClinicID(ctx, tx, deptID),
			DepartmentID:   deptID,
			Position:       nullStringFromProtoPtr(ev.Position),
			HiredAt:        occurredAt.UTC(),
			EventSequence:  int64(seq), //nolint:gosec // JetStream stream sequence fits in int64
			CreatedAt:      occurredAt.UTC(),
			UpdatedAt:      occurredAt.UTC(),
		}
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		if res.Error != nil {
			return oops.In("projector.employee.employee").
				Code(ErrCodeEmployeeProjectionFailed).
				With("employee_id", empID).
				Wrap(res.Error)
		}
		if res.RowsAffected == 0 {
			// Redelivery: row already exists. Idempotent no-op.
			return nil
		}
		now := occurredAt.UTC()
		if err := addOrgEmployees(ctx, tx, orgID, +1, now); err != nil {
			return err
		}
		if row.ClinicID != nil {
			if err := addClinicEmployees(ctx, tx, *row.ClinicID, orgID, +1, now); err != nil {
				return err
			}
		}
		if err := addDepartmentEmployees(ctx, tx, deptID, row.ClinicID, orgID, +1, now); err != nil {
			return err
		}
		return upsertCardOnHire(ctx, tx, &row, now)
	})
}

// ApplyEmployeePositionChanged rewrites the employee's position
// column, guarded by event_sequence. No counter delta.
func (p *Projector) ApplyEmployeePositionChanged(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	ev *employeev1.EmployeePositionChanged,
) error {
	empID, err := uuid.Parse(aggregateID)
	if err != nil {
		return oops.In("projector.employee.employee").
			Code(ErrCodeEmployeeAggregateIDInvalid).
			With("aggregate_id", aggregateID).
			Wrap(err)
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Employee{}).
			Where("id = ? AND event_sequence < ?", empID, int64(seq)). //nolint:gosec // JetStream stream sequence fits in int64
			Updates(map[string]any{
				"position":       nullStringFromProtoPtr(ev.Position),
				"event_sequence": int64(seq), //nolint:gosec // JetStream stream sequence fits in int64
				"updated_at":     occurredAt.UTC(),
			})
		if res.Error != nil {
			return oops.In("projector.employee.employee").
				Code(ErrCodeEmployeeProjectionFailed).
				With("employee_id", empID).
				Wrap(res.Error)
		}
		if res.RowsAffected == 0 {
			p.logger.Debug().
				Str("employee_id", empID.String()).
				Uint64("event_sequence", seq).
				Msg("position_changed guard blocked (redelivery or row missing)")
			return nil
		}
		return cardUpdatePosition(ctx, tx, empID, ev.Position, occurredAt.UTC())
	})
}

// ApplyEmployeeDepartmentChanged moves the employee between
// departments (and possibly clinics). Counter deltas move with the
// employee. When the new department's clinic is unknown, the new-side
// clinic delta is deferred and back-filled by DepartmentCreated later.
func (p *Projector) ApplyEmployeeDepartmentChanged(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	ev *employeev1.EmployeeDepartmentChanged,
) error {
	empID, err := uuid.Parse(aggregateID)
	if err != nil {
		return oops.In("projector.employee.employee").
			Code(ErrCodeEmployeeAggregateIDInvalid).
			With("aggregate_id", aggregateID).
			Wrap(err)
	}
	newDeptID, err := uuid.Parse(ev.GetDepartmentId())
	if err != nil {
		return oops.In("projector.employee.employee").
			Code(ErrCodeEmployeeProjectionFailed).
			With("employee_id", empID).
			Wrap(err)
	}

	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var pre model.Employee
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", empID).
			First(&pre).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				p.logger.Debug().Str("employee_id", empID.String()).
					Msg("department_changed: employee row missing, skipping")
				return nil
			}
			return oops.In("projector.employee.employee").
				Code(ErrCodeEmployeeProjectionFailed).
				With("employee_id", empID).
				Wrap(err)
		}
		if !shouldApply(pre.EventSequence, seq) {
			return nil
		}

		newClinic := lookupClinicID(ctx, tx, newDeptID)
		now := occurredAt.UTC()

		res := tx.Model(&model.Employee{}).
			Where("id = ? AND event_sequence < ?", empID, int64(seq)). //nolint:gosec // JetStream stream sequence fits in int64
			Updates(map[string]any{
				"department_id":  newDeptID,
				"clinic_id":      newClinic,
				"event_sequence": int64(seq), //nolint:gosec // JetStream stream sequence fits in int64
				"updated_at":     now,
			})
		if res.Error != nil {
			return oops.In("projector.employee.employee").
				Code(ErrCodeEmployeeProjectionFailed).
				With("employee_id", empID).
				Wrap(res.Error)
		}
		if res.RowsAffected == 0 {
			return nil
		}

		if pre.ClinicID != nil {
			if err := addClinicEmployees(ctx, tx, *pre.ClinicID, pre.OrganizationID, -1, now); err != nil {
				return err
			}
		}
		if err := addDepartmentEmployees(ctx, tx, pre.DepartmentID, pre.ClinicID, pre.OrganizationID, -1, now); err != nil {
			return err
		}

		if newClinic != nil {
			if err := addClinicEmployees(ctx, tx, *newClinic, pre.OrganizationID, +1, now); err != nil {
				return err
			}
		}
		if err := addDepartmentEmployees(ctx, tx, newDeptID, newClinic, pre.OrganizationID, +1, now); err != nil {
			return err
		}

		return cardUpdateDepartment(ctx, tx, empID, newDeptID, newClinic, now)
	})
}

// ApplyEmployeeTerminated soft-deletes the employee (terminated_at set)
// and decrements the org/clinic/dept employee counters. Any active
// vacation for the employee is handled by its own VacationEnded event
// that the command service emits alongside the termination event.
func (p *Projector) ApplyEmployeeTerminated(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	seq uint64,
	_ *employeev1.EmployeeTerminated,
) error {
	empID, err := uuid.Parse(aggregateID)
	if err != nil {
		return oops.In("projector.employee.employee").
			Code(ErrCodeEmployeeAggregateIDInvalid).
			With("aggregate_id", aggregateID).
			Wrap(err)
	}
	now := occurredAt.UTC()
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var pre model.Employee
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", empID).First(&pre).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return oops.In("projector.employee.employee").
				Code(ErrCodeEmployeeProjectionFailed).
				With("employee_id", empID).
				Wrap(err)
		}
		if !shouldApply(pre.EventSequence, seq) || pre.TerminatedAt.Valid {
			return nil
		}
		if err := tx.Model(&model.Employee{}).
			Where("id = ? AND event_sequence < ?", empID, int64(seq)). //nolint:gosec // JetStream stream sequence fits in int64
			Updates(map[string]any{
				"terminated_at":  now,
				"event_sequence": int64(seq), //nolint:gosec // JetStream stream sequence fits in int64
				"updated_at":     now,
			}).Error; err != nil {
			return oops.In("projector.employee.employee").
				Code(ErrCodeEmployeeProjectionFailed).
				With("employee_id", empID).
				Wrap(err)
		}
		if err := addOrgEmployees(ctx, tx, pre.OrganizationID, -1, now); err != nil {
			return err
		}
		if pre.ClinicID != nil {
			if err := addClinicEmployees(ctx, tx, *pre.ClinicID, pre.OrganizationID, -1, now); err != nil {
				return err
			}
		}
		if err := addDepartmentEmployees(ctx, tx, pre.DepartmentID, pre.ClinicID, pre.OrganizationID, -1, now); err != nil {
			return err
		}
		return cardMarkTerminated(ctx, tx, empID, now)
	})
}

// lookupClinicID queries the existing orgstructure projection for the
// clinic of the given department. Returns nil when the department row
// has not been projected yet (out-of-order event) or the column is
// null.
func lookupClinicID(ctx context.Context, db *gorm.DB, deptID uuid.UUID) *uuid.UUID {
	var clinicID uuid.UUID
	err := db.WithContext(ctx).
		Raw("SELECT clinic_id FROM projections.departments WHERE id = ?", deptID).
		Row().Scan(&clinicID)
	if err != nil || clinicID == uuid.Nil {
		return nil
	}
	return &clinicID
}
