//go:build integration

package integration_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	medincidentv1 "github.com/medincident/medincident-query-service/gen/medincident/event/v1"
	zitadelv1 "github.com/medincident/medincident-query-service/gen/zitadel/events/v1"
	"github.com/medincident/medincident-query-service/internal/consumer"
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

// newTestMsg wraps wire bytes into a minimal jetstream.Msg stub for
// tests that exercise the Handler directly. Returns a message whose
// Headers() carry Medincident-Seq iff seq > 0.
func newTestMsg(t *testing.T, subject string, wire []byte, seq uint64) jetstream.Msg {
	t.Helper()
	hdr := nats.Header{}
	if seq > 0 {
		hdr.Set(consumer.HeaderMedincidentSeq, strconv.FormatUint(seq, 10))
	}
	return &testMsg{subject: subject, data: wire, headers: hdr}
}

// testMsg is a jetstream.Msg stub carrying only the subject, wire
// bytes, and headers the dispatch code actually reads. Every other
// method returns nil / empty so accidental use from production paths
// is obvious in a test failure trace.
type testMsg struct {
	subject string
	data    []byte
	headers nats.Header
}

func (m *testMsg) Subject() string                           { return m.subject }
func (m *testMsg) Data() []byte                              { return m.data }
func (m *testMsg) Headers() nats.Header                      { return m.headers }
func (m *testMsg) Ack() error                                { return nil }
func (m *testMsg) DoubleAck(context.Context) error           { return nil }
func (m *testMsg) Nak() error                                { return nil }
func (m *testMsg) NakWithDelay(time.Duration) error          { return nil }
func (m *testMsg) InProgress() error                         { return nil }
func (m *testMsg) Term() error                               { return nil }
func (m *testMsg) TermWithReason(string) error               { return nil }
func (m *testMsg) Reply() string                             { return "" }
func (m *testMsg) Metadata() (*jetstream.MsgMetadata, error) { return nil, nil }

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
