package orgstructure

import (
	"github.com/google/uuid"
	"github.com/guregu/null/v6"
	"github.com/samber/oops"
)

// parseAggregateID converts the UUID string carried in the envelope
// header into a uuid.UUID. Invalid aggregate ids are a publisher-side
// bug and should never be retried by the consumer — callers surface
// the error with a Terminate ack so the offending message does not
// redeliver forever.
func parseAggregateID(aggregateID, code, aggregate string) (uuid.UUID, error) {
	id, err := uuid.Parse(aggregateID)
	if err != nil {
		return uuid.Nil, oops.In("projector.orgstructure").
			Code(code).
			With("aggregate", aggregate).
			With("aggregate_id", aggregateID).
			Wrap(err)
	}
	return id, nil
}

// nullStringFromProto converts a proto optional string to a
// null.String. A nil pointer becomes an Invalid null.String.
func nullStringFromProto(v *string) null.String {
	if v == nil {
		return null.String{}
	}
	return null.StringFrom(*v)
}
