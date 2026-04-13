//go:build integration

package integration_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	medincidentv1 "github.com/medincident/medincident-query-service/gen/medincident/event/v1"
	zitadelv1 "github.com/medincident/medincident-query-service/gen/zitadel/events/v1"
)

// marshalMedincidentEnvelope wraps a typed domain event into a
// medincident envelope and returns the binary wire format that the
// consumer Handler expects.
func marshalMedincidentEnvelope(
	t *testing.T,
	aggregateType, aggregateID string,
	occurredAt time.Time,
	payload proto.Message,
) []byte {
	t.Helper()
	any, err := anypb.New(payload)
	require.NoError(t, err)
	env := &medincidentv1.Envelope{
		OccurredAt:    timestamppb.New(occurredAt),
		AggregateType: aggregateType,
		AggregateId:   aggregateID,
		Payload:       any,
	}
	buf, err := proto.Marshal(env)
	require.NoError(t, err)
	return buf
}

// marshalZitadelEnvelope wraps a typed zitadel event into a zitadel
// envelope and returns the binary wire format.
func marshalZitadelEnvelope(
	t *testing.T,
	eventType, aggregateType, aggregateID string,
	createdAt time.Time,
	payload proto.Message,
) []byte {
	t.Helper()
	env := &zitadelv1.Envelope{
		AggregateId:   aggregateID,
		AggregateType: aggregateType,
		EventType:     eventType,
		CreatedAt:     timestamppb.New(createdAt),
	}
	if payload != nil {
		any, err := anypb.New(payload)
		require.NoError(t, err)
		env.Payload = any
	}
	buf, err := proto.Marshal(env)
	require.NoError(t, err)
	return buf
}

// countRows returns SELECT COUNT(*) FROM <table>.
func countRows(t *testing.T, table string) int64 {
	t.Helper()
	raw, err := testDB.DB()
	require.NoError(t, err)
	var n int64
	row := raw.QueryRow("SELECT COUNT(*) FROM " + table)
	require.NoError(t, row.Scan(&n))
	return n
}
