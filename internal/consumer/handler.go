// Package consumer wires the NATS JetStream runtime: stream discovery,
// durable pull consumer bootstrapping and the dispatch loop that
// routes messages to projector handlers.
//
// Dispatch logic (Handle*) is split out of the runtime loop so
// integration tests can exercise it directly without booting a real
// JetStream stack.
package consumer

import (
	"context"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/rs/zerolog"
	"github.com/samber/oops"
	"google.golang.org/protobuf/proto"

	medincidentv1 "github.com/medincident/medincident-query-service/gen/medincident/event/v1"
	zitadelv1 "github.com/medincident/medincident-query-service/gen/zitadel/events/v1"
	"github.com/medincident/medincident-query-service/internal/projector/employee"
	"github.com/medincident/medincident-query-service/internal/projector/identity"
	"github.com/medincident/medincident-query-service/internal/projector/orgstructure"
)

// Error codes emitted by the consumer handlers.
const (
	ErrCodeEnvelopeUnmarshalFailed = "envelope_unmarshal_failed"
	ErrCodePayloadUnmarshalFailed  = "payload_unmarshal_failed"
	ErrCodeUnknownAggregate        = "unknown_aggregate"
	ErrCodeUnknownEventType        = "unknown_event_type"
)

// Handler owns every projector and the logger; the NATS runtime calls
// HandleMedincident or HandleZitadel depending on which stream the
// message was pulled from.
type Handler struct {
	org      *orgstructure.Projector
	employee *employee.Projector
	ident    *identity.Projector
	logger   *zerolog.Logger
}

// NewHandler builds a Handler from existing projector instances.
func NewHandler(
	org *orgstructure.Projector,
	emp *employee.Projector,
	ident *identity.Projector,
	logger *zerolog.Logger,
) *Handler {
	return &Handler{org: org, employee: emp, ident: ident, logger: logger}
}

// HandleMedincident decodes a medincident.event.v1.Envelope wire
// payload and dispatches it to the orgstructure projector. The
// Medincident-Seq NATS header, if present, is parsed and threaded
// through dispatch so handlers can apply per-aggregate idempotency
// guards.
func (h *Handler) HandleMedincident(ctx context.Context, msg jetstream.Msg) error {
	env := new(medincidentv1.Envelope)
	if err := proto.Unmarshal(msg.Data(), env); err != nil {
		return oops.In("consumer.medincident").
			Code(ErrCodeEnvelopeUnmarshalFailed).
			Wrap(err)
	}
	seq, _ := ParseMedincidentSeq(msg.Headers())
	return h.dispatchMedincident(ctx, env, seq)
}

// HandleZitadel decodes a zitadel.events.v1.Envelope wire payload and
// dispatches it to the identity projector.
func (h *Handler) HandleZitadel(ctx context.Context, msg jetstream.Msg) error {
	env := new(zitadelv1.Envelope)
	if err := proto.Unmarshal(msg.Data(), env); err != nil {
		return oops.In("consumer.zitadel").
			Code(ErrCodeEnvelopeUnmarshalFailed).
			Wrap(err)
	}
	return h.dispatchZitadel(ctx, env)
}
