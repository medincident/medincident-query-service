package employee

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/samber/oops"
	"gorm.io/gorm"
)

// addOrgEmployees upserts the organization_counters row for the given
// org and applies the delta to employees_total. The INSERT-path value
// is clamped with GREATEST(0, delta) because Postgres evaluates CHECK
// constraints against the proposed VALUES row before resolving
// ON CONFLICT — a bare negative delta would otherwise trip the
// employees_total >= 0 guard even when the UPDATE path would land at
// zero. The UPDATE branch uses the raw delta so existing rows move
// correctly.
func addOrgEmployees(ctx context.Context, tx *gorm.DB, orgID uuid.UUID, delta int, now time.Time) error {
	const q = `
INSERT INTO projections.organization_counters (organization_id, employees_total, updated_at)
VALUES (?, GREATEST(0, ?::int), ?)
ON CONFLICT (organization_id) DO UPDATE
SET employees_total = projections.organization_counters.employees_total + ?::int,
    updated_at      = EXCLUDED.updated_at`
	if err := tx.WithContext(ctx).Exec(q, orgID, delta, now, delta).Error; err != nil {
		return oops.In("projector.employee.counters").
			Code(ErrCodeEmployeeProjectionFailed).
			With("organization_id", orgID).
			Wrap(err)
	}
	return nil
}

// addClinicEmployees upserts the clinic_counters row and applies the
// delta. Lazy insert captures the organization_id on first write.
// See addOrgEmployees for the GREATEST/double-bind reason.
func addClinicEmployees(ctx context.Context, tx *gorm.DB, clinicID, orgID uuid.UUID, delta int, now time.Time) error {
	const q = `
INSERT INTO projections.clinic_counters (clinic_id, organization_id, employees_total, updated_at)
VALUES (?, ?, GREATEST(0, ?::int), ?)
ON CONFLICT (clinic_id) DO UPDATE
SET employees_total = projections.clinic_counters.employees_total + ?::int,
    updated_at      = EXCLUDED.updated_at`
	if err := tx.WithContext(ctx).Exec(q, clinicID, orgID, delta, now, delta).Error; err != nil {
		return oops.In("projector.employee.counters").
			Code(ErrCodeEmployeeProjectionFailed).
			With("clinic_id", clinicID).
			Wrap(err)
	}
	return nil
}

// addDepartmentEmployees upserts the department_counters row. Lazy
// insert captures clinic_id and organization_id on first write; on
// conflict, clinic_id is only set if it was previously null
// (COALESCE) so that a later EmployeeHired after DepartmentCreated
// doesn't overwrite a back-filled value. See addOrgEmployees for the
// GREATEST/double-bind reason.
func addDepartmentEmployees(
	ctx context.Context, tx *gorm.DB,
	deptID uuid.UUID, clinicID *uuid.UUID, orgID uuid.UUID,
	delta int, now time.Time,
) error {
	const q = `
INSERT INTO projections.department_counters (department_id, clinic_id, organization_id, employees_total, updated_at)
VALUES (?, ?, ?, GREATEST(0, ?::int), ?)
ON CONFLICT (department_id) DO UPDATE
SET employees_total = projections.department_counters.employees_total + ?::int,
    clinic_id       = COALESCE(projections.department_counters.clinic_id, EXCLUDED.clinic_id),
    updated_at      = EXCLUDED.updated_at`
	if err := tx.WithContext(ctx).Exec(q, deptID, clinicID, orgID, delta, now, delta).Error; err != nil {
		return oops.In("projector.employee.counters").
			Code(ErrCodeEmployeeProjectionFailed).
			With("department_id", deptID).
			Wrap(err)
	}
	return nil
}
