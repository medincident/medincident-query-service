package consumer

import (
	"context"
	"time"

	"github.com/samber/oops"

	zitadelv1 "github.com/medincident/medincident-query-service/gen/zitadel/events/v1"
	sessionsv1 "github.com/medincident/medincident-query-service/gen/zitadel/sessions/v1"
	usersv1 "github.com/medincident/medincident-query-service/gen/zitadel/users/v1"
)

// Zitadel event_type discriminators emitted by the zitadel-actions
// gateway. These mirror the upstream zitadel event type strings.
const (
	ZitadelEventUserHumanAdded          = "user.human.added"
	ZitadelEventUserHumanProfileChanged = "user.human.profile.changed"
	ZitadelEventUserHumanEmailChanged   = "user.human.email.changed"
	ZitadelEventUserHumanEmailVerified  = "user.human.email.verified"
	ZitadelEventSessionAdded            = "session.added"
	ZitadelEventSessionUserChecked      = "session.user.checked"
)

func (h *Handler) dispatchZitadel(ctx context.Context, env *zitadelv1.Envelope) error {
	occurredAt := envelopeOccurredAt(env.GetCreatedAt())
	aggregateID := env.GetAggregateId()
	eventType := env.GetEventType()

	// UserHumanEmailVerified is a marker event with an empty payload,
	// so the dispatch cannot rely on UnmarshalNew. Branch early.
	if eventType == ZitadelEventUserHumanEmailVerified {
		return h.ident.ApplyUserHumanEmailVerified(ctx, aggregateID, occurredAt)
	}

	payload := env.GetPayload()
	if payload == nil {
		return oops.In("consumer.zitadel").
			Code(ErrCodePayloadUnmarshalFailed).
			With("event_type", eventType).
			With("aggregate_id", aggregateID).
			Errorf("nil payload")
	}
	msg, err := payload.UnmarshalNew()
	if err != nil {
		return oops.In("consumer.zitadel").
			Code(ErrCodePayloadUnmarshalFailed).
			With("type_url", payload.GetTypeUrl()).
			With("event_type", eventType).
			With("aggregate_id", aggregateID).
			Wrap(err)
	}

	switch eventType {
	case ZitadelEventUserHumanAdded:
		ev, ok := msg.(*usersv1.UserHumanAdded)
		if !ok {
			return typeMismatch(eventType, msg)
		}
		return h.ident.ApplyUserHumanAdded(ctx, aggregateID, occurredAt, ev)
	case ZitadelEventUserHumanProfileChanged:
		ev, ok := msg.(*usersv1.UserHumanProfileChanged)
		if !ok {
			return typeMismatch(eventType, msg)
		}
		return h.ident.ApplyUserHumanProfileChanged(ctx, aggregateID, occurredAt, ev)
	case ZitadelEventUserHumanEmailChanged:
		ev, ok := msg.(*usersv1.UserHumanEmailChanged)
		if !ok {
			return typeMismatch(eventType, msg)
		}
		return h.ident.ApplyUserHumanEmailChanged(ctx, aggregateID, occurredAt, ev)
	case ZitadelEventSessionAdded:
		ev, ok := msg.(*sessionsv1.SessionAdded)
		if !ok {
			return typeMismatch(eventType, msg)
		}
		return h.ident.ApplySessionAdded(ctx, aggregateID, occurredAt, ev)
	case ZitadelEventSessionUserChecked:
		ev, ok := msg.(*sessionsv1.SessionUserChecked)
		if !ok {
			return typeMismatch(eventType, msg)
		}
		return h.ident.ApplySessionUserChecked(ctx, aggregateID, occurredAt, ev)
	default:
		h.logger.Warn().
			Str("event_type", eventType).
			Str("aggregate_id", aggregateID).
			Msg("unknown zitadel event type; skipping")
		return nil
	}
}

// typeMismatch returns a malformed-payload error when the unmarshaled
// payload's concrete type does not match the declared event_type.
// This is always a publisher bug or a schema drift.
func typeMismatch(eventType string, got any) error {
	return oops.In("consumer.zitadel").
		Code(ErrCodePayloadUnmarshalFailed).
		With("event_type", eventType).
		Errorf("payload type %T does not match event_type", got)
}

// envelopeOccurredAt converts a protobuf timestamp to time.Time,
// defaulting to time.Now().UTC() when the publisher forgot to set one.
func envelopeOccurredAt(ts timestampLike) time.Time {
	if ts == nil || !ts.IsValid() {
		return time.Now().UTC()
	}
	return ts.AsTime().UTC()
}

// timestampLike is a minimal interface that the protobuf-generated
// Timestamp and the envelope's CreatedAt/OccurredAt fields satisfy.
// Using an interface here avoids an import cycle with the envelope
// subpackages while keeping the helper usable from both dispatchers.
type timestampLike interface {
	AsTime() time.Time
	IsValid() bool
}
