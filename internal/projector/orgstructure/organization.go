package orgstructure

import (
	"context"
	"time"

	"github.com/guregu/null/v6"
	"github.com/samber/oops"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	organizationv1 "github.com/medincident/medincident-query-service/gen/medincident/event/organization/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

// Error codes emitted by the Organization projector methods.
const (
	ErrCodeOrganizationAggregateIDInvalid = "organization_aggregate_id_invalid"
	ErrCodeOrganizationProjectionFailed   = "organization_projection_failed"
)

// ApplyOrganizationCreated upserts a fresh row for the given aggregate
// id. The upsert uses ON CONFLICT DO NOTHING because a "created" event
// is terminal — it never replaces a later state. An idempotent replay
// after a subsequent update is ignored.
func (p *Projector) ApplyOrganizationCreated(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	event *organizationv1.OrganizationCreated,
) error {
	id, err := parseAggregateID(aggregateID, ErrCodeOrganizationAggregateIDInvalid, "organization")
	if err != nil {
		return err
	}

	row := model.Organization{
		ID:          id,
		Name:        event.GetName(),
		Description: nullStringFromProto(event.Description),
		LegalAddress: model.Address{
			Text:  event.GetLegalAddress().GetText(),
			Point: pointFromOrgProto(event.GetLegalAddress().GetPoint()),
		},
		CreatedAt: occurredAt.UTC(),
		UpdatedAt: occurredAt.UTC(),
	}
	now := occurredAt.UTC()

	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return oops.In("projector.orgstructure.organization").
				Code(ErrCodeOrganizationProjectionFailed).
				With("organization_id", id).
				Wrap(err)
		}
		if err := tx.Exec(`
INSERT INTO projections.organization_counters
    (organization_id, employees_total, clinics_total, departments_total, updated_at)
VALUES (?, 0, 0, 0, ?)
ON CONFLICT (organization_id) DO NOTHING`,
			id, now).Error; err != nil {
			return oops.In("projector.orgstructure.organization").
				Code(ErrCodeOrganizationProjectionFailed).
				With("organization_id", id).
				Wrap(err)
		}
		return nil
	})
}

// ApplyOrganizationDetailsChanged rewrites name+description on an
// existing projection row. If the row is absent the call is a no-op
// because a Changed event without a Created predecessor means the
// event was consumed before the Created event (out-of-order delivery):
// the subsequent Created event will carry the corrected initial
// state, converging the projection.
func (p *Projector) ApplyOrganizationDetailsChanged(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	event *organizationv1.OrganizationDetailsChanged,
) error {
	id, err := parseAggregateID(aggregateID, ErrCodeOrganizationAggregateIDInvalid, "organization")
	if err != nil {
		return err
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Organization{}).
			Where("id = ?", id).
			Updates(map[string]any{
				"name":        event.GetName(),
				"description": nullStringFromProto(event.Description),
				"updated_at":  occurredAt.UTC(),
			})
		if res.Error != nil {
			return oops.In("projector.orgstructure.organization").
				Code(ErrCodeOrganizationProjectionFailed).
				With("organization_id", id).
				Wrap(res.Error)
		}
		if res.RowsAffected == 0 {
			p.logger.Debug().
				Str("organization_id", id.String()).
				Msg("organization details_changed before created; skipped")
		}
		if err := tx.Exec(`
UPDATE projections.employee_cards
   SET organization_name = ?, updated_at = now()
 WHERE organization_id = ?`,
			event.GetName(), id).Error; err != nil {
			return oops.In("projector.orgstructure.organization").
				Code(ErrCodeOrganizationProjectionFailed).
				With("organization_id", id).
				Wrap(err)
		}
		return nil
	})
}

// ApplyOrganizationLegalAddressChanged rewrites the legal_address_*
// columns on an existing projection row. Same no-op semantics as
// ApplyOrganizationDetailsChanged when the row is missing.
func (p *Projector) ApplyOrganizationLegalAddressChanged(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	event *organizationv1.OrganizationLegalAddressChanged,
) error {
	id, err := parseAggregateID(aggregateID, ErrCodeOrganizationAggregateIDInvalid, "organization")
	if err != nil {
		return err
	}
	point := pointFromOrgProto(event.GetLegalAddress().GetPoint())
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Organization{}).
			Where("id = ?", id).
			Updates(map[string]any{
				"legal_address_text":      event.GetLegalAddress().GetText(),
				"legal_address_longitude": point.Longitude,
				"legal_address_latitude":  point.Latitude,
				"updated_at":              occurredAt.UTC(),
			})
		if res.Error != nil {
			return oops.In("projector.orgstructure.organization").
				Code(ErrCodeOrganizationProjectionFailed).
				With("organization_id", id).
				Wrap(res.Error)
		}
		if res.RowsAffected == 0 {
			p.logger.Debug().
				Str("organization_id", id.String()).
				Msg("organization legal_address_changed before created; skipped")
		}
		return nil
	})
}

// pointFromOrgProto converts an organizationv1.Point to the nullable
// model.Point. A nil input produces an Invalid Point.
func pointFromOrgProto(p *organizationv1.Point) model.Point {
	if p == nil {
		return model.Point{}
	}
	return model.Point{
		Longitude: null.FloatFrom(p.GetLongitude()),
		Latitude:  null.FloatFrom(p.GetLatitude()),
	}
}
