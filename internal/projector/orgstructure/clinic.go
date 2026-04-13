package orgstructure

import (
	"context"
	"time"

	"github.com/guregu/null/v6"
	"github.com/samber/oops"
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

	res := p.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&row)
	if res.Error != nil {
		return oops.In("projector.orgstructure.clinic").
			Code(ErrCodeClinicProjectionFailed).
			With("clinic_id", id).
			Wrap(res.Error)
	}
	return nil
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
	res := p.db.WithContext(ctx).
		Model(&model.Clinic{}).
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
	return nil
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
	res := p.db.WithContext(ctx).
		Model(&model.Clinic{}).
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
