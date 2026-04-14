package employee

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/guregu/null/v6"
	"github.com/samber/oops"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/medincident/medincident-query-service/internal/model"
)

// upsertCardOnHire inserts the card row if absent (ON CONFLICT DO
// NOTHING). Name fields are back-filled from whatever is already in
// projections.organizations / clinics / departments / users; missing
// rows leave the columns null, which subsequent rename/user-profile
// handlers back-fill lazily.
func upsertCardOnHire(ctx context.Context, tx *gorm.DB, e model.Employee, now time.Time) error {
	card := model.EmployeeCard{
		EmployeeID:     e.ID,
		ZitadelUserID:  e.ZitadelUserID,
		OrganizationID: e.OrganizationID,
		ClinicID:       e.ClinicID,
		DepartmentID:   e.DepartmentID,
		Position:       e.Position,
		EventSequence:  e.EventSequence,
		UpdatedAt:      now,
	}
	card.FirstName, card.LastName, card.DisplayName, card.Email = lookupUserName(ctx, tx, e.ZitadelUserID)
	card.OrganizationName = lookupOrgName(ctx, tx, e.OrganizationID)
	if e.ClinicID != nil {
		card.ClinicName = lookupClinicName(ctx, tx, *e.ClinicID)
	}
	card.DepartmentName = lookupDepartmentName(ctx, tx, e.DepartmentID)

	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&card)
	if res.Error != nil {
		return oops.In("projector.employee.card").
			Code(ErrCodeEmployeeProjectionFailed).
			With("employee_id", e.ID).
			Wrap(res.Error)
	}
	return nil
}

// cardUpdatePosition rewrites the position column on the denormalised
// employee card. A missing card row (card was never hired or was
// already pruned) is a silent no-op.
func cardUpdatePosition(ctx context.Context, tx *gorm.DB, empID uuid.UUID, pos *string, now time.Time) error {
	return tx.WithContext(ctx).Model(&model.EmployeeCard{}).
		Where("employee_id = ?", empID).
		Updates(map[string]any{
			"position":   nullStringFromProtoPtr(pos),
			"updated_at": now,
		}).Error
}

// cardUpdateDepartment rewrites department/clinic columns plus their
// denormalised name copies on the employee card.
func cardUpdateDepartment(
	ctx context.Context, tx *gorm.DB,
	empID, newDeptID uuid.UUID, newClinic *uuid.UUID,
	now time.Time,
) error {
	updates := map[string]any{
		"department_id":   newDeptID,
		"department_name": lookupDepartmentName(ctx, tx, newDeptID),
		"clinic_id":       newClinic,
		"updated_at":      now,
	}
	if newClinic != nil {
		updates["clinic_name"] = lookupClinicName(ctx, tx, *newClinic)
	} else {
		updates["clinic_name"] = null.String{}
	}
	return tx.WithContext(ctx).Model(&model.EmployeeCard{}).
		Where("employee_id = ?", empID).
		Updates(updates).Error
}

// cardMarkTerminated stamps the card's terminated_at without otherwise
// touching the row; consumers use this to hide dismissed employees
// from active-directory queries.
func cardMarkTerminated(ctx context.Context, tx *gorm.DB, empID uuid.UUID, now time.Time) error {
	return tx.WithContext(ctx).Model(&model.EmployeeCard{}).
		Where("employee_id = ?", empID).
		Updates(map[string]any{
			"terminated_at": now,
			"updated_at":    now,
		}).Error
}

// lookupUserName loads the first/last/display/email columns from the
// existing Zitadel users projection. Returns zero-valued null.Strings
// when the row is absent or the query fails.
func lookupUserName(ctx context.Context, tx *gorm.DB, zitadelID string) (null.String, null.String, null.String, null.String) {
	var first, last, display, email null.String
	_ = tx.WithContext(ctx).
		Raw("SELECT first_name, last_name, display_name, email FROM projections.users WHERE id = ?", zitadelID).
		Row().Scan(&first, &last, &display, &email)
	return first, last, display, email
}

// lookupOrgName reads projections.organizations.name; returns an
// Invalid null.String on miss.
func lookupOrgName(ctx context.Context, tx *gorm.DB, orgID uuid.UUID) null.String {
	var name null.String
	_ = tx.WithContext(ctx).
		Raw("SELECT name FROM projections.organizations WHERE id = ?", orgID).
		Row().Scan(&name)
	return name
}

// lookupClinicName reads projections.clinics.name; returns an Invalid
// null.String on miss.
func lookupClinicName(ctx context.Context, tx *gorm.DB, clinicID uuid.UUID) null.String {
	var name null.String
	_ = tx.WithContext(ctx).
		Raw("SELECT name FROM projections.clinics WHERE id = ?", clinicID).
		Row().Scan(&name)
	return name
}

// lookupDepartmentName reads projections.departments.name; returns an
// Invalid null.String on miss.
func lookupDepartmentName(ctx context.Context, tx *gorm.DB, deptID uuid.UUID) null.String {
	var name null.String
	_ = tx.WithContext(ctx).
		Raw("SELECT name FROM projections.departments WHERE id = ?", deptID).
		Row().Scan(&name)
	return name
}
