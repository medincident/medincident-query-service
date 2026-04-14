package consumer

import (
	"context"
	"time"

	"github.com/samber/oops"

	clinicv1 "github.com/medincident/medincident-query-service/gen/medincident/event/clinic/v1"
	departmentv1 "github.com/medincident/medincident-query-service/gen/medincident/event/department/v1"
	employeev1 "github.com/medincident/medincident-query-service/gen/medincident/event/employee/v1"
	organizationv1 "github.com/medincident/medincident-query-service/gen/medincident/event/organization/v1"
	medincidentv1 "github.com/medincident/medincident-query-service/gen/medincident/event/v1"
)

// Aggregate type discriminators carried in the medincident envelope.
// These mirror the string constants the command service writes into
// Envelope.AggregateType before publishing to NATS.
const (
	AggregateTypeOrganization = "organization"
	AggregateTypeClinic       = "clinic"
	AggregateTypeDepartment   = "department"
	AggregateTypeEmployee     = "employee"
)

func (h *Handler) dispatchMedincident(
	ctx context.Context,
	env *medincidentv1.Envelope,
	seq uint64,
) error {
	occurredAt := envelopeOccurredAt(env.GetOccurredAt())
	payload := env.GetPayload()
	if payload == nil {
		return oops.In("consumer.medincident").
			Code(ErrCodePayloadUnmarshalFailed).
			With("aggregate_type", env.GetAggregateType()).
			With("aggregate_id", env.GetAggregateId()).
			Errorf("nil payload")
	}
	msg, err := payload.UnmarshalNew()
	if err != nil {
		return oops.In("consumer.medincident").
			Code(ErrCodePayloadUnmarshalFailed).
			With("type_url", payload.GetTypeUrl()).
			With("aggregate_type", env.GetAggregateType()).
			With("aggregate_id", env.GetAggregateId()).
			Wrap(err)
	}

	switch env.GetAggregateType() {
	case AggregateTypeOrganization:
		return h.dispatchOrganizationEvent(ctx, env.GetAggregateId(), occurredAt, msg, seq)
	case AggregateTypeClinic:
		return h.dispatchClinicEvent(ctx, env.GetAggregateId(), occurredAt, msg, seq)
	case AggregateTypeDepartment:
		return h.dispatchDepartmentEvent(ctx, env.GetAggregateId(), occurredAt, msg, seq)
	case AggregateTypeEmployee:
		return h.dispatchEmployeeEvent(ctx, env.GetAggregateId(), occurredAt, msg, seq)
	default:
		h.logger.Warn().
			Str("aggregate_type", env.GetAggregateType()).
			Str("aggregate_id", env.GetAggregateId()).
			Str("type_url", payload.GetTypeUrl()).
			Msg("unknown medincident aggregate type; skipping")
		return nil
	}
}

func (h *Handler) dispatchOrganizationEvent(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	msg any,
	seq uint64,
) error {
	_ = seq
	switch ev := msg.(type) {
	case *organizationv1.OrganizationCreated:
		return h.org.ApplyOrganizationCreated(ctx, aggregateID, occurredAt, ev)
	case *organizationv1.OrganizationDetailsChanged:
		return h.org.ApplyOrganizationDetailsChanged(ctx, aggregateID, occurredAt, ev)
	case *organizationv1.OrganizationLegalAddressChanged:
		return h.org.ApplyOrganizationLegalAddressChanged(ctx, aggregateID, occurredAt, ev)
	default:
		h.logger.Warn().
			Str("aggregate_type", AggregateTypeOrganization).
			Str("aggregate_id", aggregateID).
			Msgf("unknown organization event payload %T; skipping", msg)
		return nil
	}
}

func (h *Handler) dispatchClinicEvent(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	msg any,
	seq uint64,
) error {
	_ = seq
	switch ev := msg.(type) {
	case *clinicv1.ClinicCreated:
		return h.org.ApplyClinicCreated(ctx, aggregateID, occurredAt, ev)
	case *clinicv1.ClinicDetailsChanged:
		return h.org.ApplyClinicDetailsChanged(ctx, aggregateID, occurredAt, ev)
	case *clinicv1.ClinicPhysicalAddressChanged:
		return h.org.ApplyClinicPhysicalAddressChanged(ctx, aggregateID, occurredAt, ev)
	default:
		h.logger.Warn().
			Str("aggregate_type", AggregateTypeClinic).
			Str("aggregate_id", aggregateID).
			Msgf("unknown clinic event payload %T; skipping", msg)
		return nil
	}
}

func (h *Handler) dispatchEmployeeEvent(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	msg any,
	seq uint64,
) error {
	switch ev := msg.(type) {
	case *employeev1.EmployeeHired:
		return h.employee.ApplyEmployeeHired(ctx, aggregateID, occurredAt, seq, ev)
	case *employeev1.EmployeePositionChanged:
		return h.employee.ApplyEmployeePositionChanged(ctx, aggregateID, occurredAt, seq, ev)
	case *employeev1.EmployeeDepartmentChanged:
		return h.employee.ApplyEmployeeDepartmentChanged(ctx, aggregateID, occurredAt, seq, ev)
	case *employeev1.EmployeeTerminated:
		return h.employee.ApplyEmployeeTerminated(ctx, aggregateID, occurredAt, seq, ev)
	case *employeev1.VacationScheduled:
		return h.employee.ApplyVacationScheduled(ctx, aggregateID, occurredAt, seq, ev)
	case *employeev1.VacationStarted:
		return h.employee.ApplyVacationStarted(ctx, aggregateID, occurredAt, seq, ev)
	case *employeev1.VacationEndDateChanged:
		return h.employee.ApplyVacationEndDateChanged(ctx, aggregateID, occurredAt, seq, ev)
	case *employeev1.VacationEnded:
		return h.employee.ApplyVacationEnded(ctx, aggregateID, occurredAt, seq, ev)
	case *employeev1.VacationCancelled:
		return h.employee.ApplyVacationCancelled(ctx, aggregateID, occurredAt, seq, ev)
	default:
		h.logger.Warn().
			Str("aggregate_type", AggregateTypeEmployee).
			Str("aggregate_id", aggregateID).
			Msgf("unknown employee event payload %T; skipping", msg)
		return nil
	}
}

func (h *Handler) dispatchDepartmentEvent(
	ctx context.Context,
	aggregateID string,
	occurredAt time.Time,
	msg any,
	seq uint64,
) error {
	_ = seq
	switch ev := msg.(type) {
	case *departmentv1.DepartmentCreated:
		return h.org.ApplyDepartmentCreated(ctx, aggregateID, occurredAt, ev)
	case *departmentv1.DepartmentDetailsChanged:
		return h.org.ApplyDepartmentDetailsChanged(ctx, aggregateID, occurredAt, ev)
	default:
		h.logger.Warn().
			Str("aggregate_type", AggregateTypeDepartment).
			Str("aggregate_id", aggregateID).
			Msgf("unknown department event payload %T; skipping", msg)
		return nil
	}
}
