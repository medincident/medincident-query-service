package orgstructure

import (
	"context"
	"time"

	"github.com/guregu/null/v6"
	"github.com/samber/oops"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	clinicv1 "github.com/medincident/medincident-query-service/gen/medincident/event/clinic/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by the Clinic projector methods.
const (
	ErrCodeClinicAggregateIDInvalid    = "clinic_aggregate_id_invalid"
	ErrCodeClinicOrganizationIDInvalid = "clinic_organization_id_invalid"
	ErrCodeClinicProjectionFailed      = "clinic_projection_failed"
)

// ApplyClinicCreated upserts a fresh clinic projection. DoNothing on
// conflict preserves any subsequent updates that may have arrived
// earlier under out-of-order delivery.
func (p *Projector) ApplyClinicCreated(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	event *clinicv1.ClinicCreated,
) error {
	id, err := parseAggregateID(aggregateID, ErrCodeClinicAggregateIDInvalid, "clinic")
	if err != nil {
		return err
	}
	orgID, err := parseAggregateID(event.GetOrganizationId(), ErrCodeClinicOrganizationIDInvalid, "clinic.organization")
	if err != nil {
		return err
	}

	row := model.Clinic{
		ID:             id,
		OrganizationID: orgID,
		Name:           event.GetName(),
		Description:    nullStringFromProto(event.Description),
		PhysicalAddress: model.Address{
			Text:  event.GetPhysicalAddress().GetText(),
			Point: pointFromClinicProto(event.GetPhysicalAddress().GetPoint()),
		},
		CreatedAt: occurredAt.UTC(),
		UpdatedAt: occurredAt.UTC(),
	}
	now := occurredAt.UTC()

	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return oops.In("projector.orgstructure.clinic").
				Code(ErrCodeClinicProjectionFailed).
				With("clinic_id", id).
				Wrap(err)
		}
		if err := tx.Exec(`
INSERT INTO projections.clinic_counters
    (clinic_id, organization_id, employees_total, departments_total, updated_at)
VALUES (?, ?, 0, 0, ?)
ON CONFLICT (clinic_id) DO NOTHING`,
			id, orgID, now).Error; err != nil {
			return oops.In("projector.orgstructure.clinic").
				Code(ErrCodeClinicProjectionFailed).
				With("clinic_id", id).
				Wrap(err)
		}
		if err := tx.Exec(`
INSERT INTO projections.organization_counters (organization_id, clinics_total, updated_at)
VALUES (?, 1, ?)
ON CONFLICT (organization_id) DO UPDATE
SET clinics_total = projections.organization_counters.clinics_total + 1,
    updated_at    = EXCLUDED.updated_at`,
			orgID, now).Error; err != nil {
			return oops.In("projector.orgstructure.clinic").
				Code(ErrCodeClinicProjectionFailed).
				With("organization_id", orgID).
				Wrap(err)
		}
		return nil
	})
}

// ApplyClinicDetailsChanged rewrites name+description. No-op when the
// row is absent (out-of-order delivery).
func (p *Projector) ApplyClinicDetailsChanged(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	event *clinicv1.ClinicDetailsChanged,
) error {
	id, err := parseAggregateID(aggregateID, ErrCodeClinicAggregateIDInvalid, "clinic")
	if err != nil {
		return err
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Clinic{}).
			Where("id = ?", id).
			Updates(map[string]any{
				"name":        event.GetName(),
				"description": nullStringFromProto(event.Description),
				"updated_at":  occurredAt.UTC(),
			})
		if res.Error != nil {
			return oops.In("projector.orgstructure.clinic").
				Code(ErrCodeClinicProjectionFailed).
				With("clinic_id", id).
				Wrap(res.Error)
		}
		if res.RowsAffected == 0 {
			p.logger.Debug().
				Str("clinic_id", id.String()).
				Msg("clinic details_changed before created; skipped")
		}
		if err := tx.Exec(`
UPDATE projections.employee_cards
   SET clinic_name = ?, updated_at = now()
 WHERE clinic_id = ?`,
			event.GetName(), id).Error; err != nil {
			return oops.In("projector.orgstructure.clinic").
				Code(ErrCodeClinicProjectionFailed).
				With("clinic_id", id).
				Wrap(err)
		}
		return nil
	})
}

// ApplyClinicPhysicalAddressChanged rewrites the physical_address_*
// columns. No-op when the row is absent.
func (p *Projector) ApplyClinicPhysicalAddressChanged(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	event *clinicv1.ClinicPhysicalAddressChanged,
) error {
	id, err := parseAggregateID(aggregateID, ErrCodeClinicAggregateIDInvalid, "clinic")
	if err != nil {
		return err
	}
	point := pointFromClinicProto(event.GetPhysicalAddress().GetPoint())
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Clinic{}).
			Where("id = ?", id).
			Updates(map[string]any{
				"physical_address_text":      event.GetPhysicalAddress().GetText(),
				"physical_address_longitude": point.Longitude,
				"physical_address_latitude":  point.Latitude,
				"updated_at":                 occurredAt.UTC(),
			})
		if res.Error != nil {
			return oops.In("projector.orgstructure.clinic").
				Code(ErrCodeClinicProjectionFailed).
				With("clinic_id", id).
				Wrap(res.Error)
		}
		if res.RowsAffected == 0 {
			p.logger.Debug().
				Str("clinic_id", id.String()).
				Msg("clinic physical_address_changed before created; skipped")
		}
		return nil
	})
}

// pointFromClinicProto converts a clinicv1.Point to the nullable
// model.Point. A nil input produces an Invalid Point.
func pointFromClinicProto(p *clinicv1.Point) model.Point {
	if p == nil {
		return model.Point{}
	}
	return model.Point{
		Longitude: null.FloatFrom(p.GetLongitude()),
		Latitude:  null.FloatFrom(p.GetLatitude()),
	}
}
