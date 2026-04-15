//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	organizationv1 "github.com/medincident/medincident-query-service/gen/medincident/event/organization/v1"
	usersv1 "github.com/medincident/medincident-query-service/gen/zitadel/users/v1"
	"github.com/medincident/medincident-query-service/internal/config"
	"github.com/medincident/medincident-query-service/internal/consumer"
)

// TestRuntime_End2End publishes real events via JetStream and verifies
// that the consumer runtime pulls them, dispatches to the projectors,
// and acks. This is the only test that exercises the NATS wiring
// itself; per-event coverage lives in the handler tests.
func TestRuntime_End2End(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	cfg := &config.Config{
		Consumer: config.ConsumerConfig{
			Name:         "test-runtime",
			BatchSize:    16,
			FetchTimeout: 500 * time.Millisecond,
			NakDelay:     1 * time.Second,
			MaxDeliver:   5,
		},
	}
	runtime := consumer.NewRuntime(testJS, cfg, handler, &testLogger)
	require.NoError(t, runtime.Start(ctx))
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = runtime.Shutdown(shutdownCtx)
	}()

	// Publish an OrganizationCreated via JetStream.
	orgID := uuid.Must(uuid.NewV7())
	orgWire := marshalMedincidentEnvelope(t,
		"organization", orgID.String(),
		time.Now().UTC(),
		&organizationv1.OrganizationCreated{
			Name:         "Runtime Org",
			LegalAddress: &organizationv1.Address{Text: "runtime address"},
		},
	)
	_, err := testJS.Publish(ctx, "medincident.event.organization.v1.created", orgWire,
		jetstream.WithMsgID(orgID.String()+":created"),
	)
	require.NoError(t, err)

	// Publish a UserHumanAdded via JetStream.
	userID := "zitadel-runtime-user"
	userWire := marshalZitadelEnvelope(t,
		"user.human.added", "user", userID,
		time.Now().UTC(),
		&usersv1.UserHumanAdded{
			UserName:  "runtime",
			FirstName: "Run",
			LastName:  "Time",
			Email:     "runtime@example.com",
		},
	)
	_, err = testJS.Publish(ctx, "zitadel.users.v1.human.added", userWire,
		jetstream.WithMsgID(userID+":added"),
	)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		_, err := orgReader.Get(ctx, orgID)
		return err == nil
	}, 5*time.Second, 50*time.Millisecond, "organization projection should be created")

	require.Eventually(t, func() bool {
		_, err := userReader.Get(ctx, userID)
		return err == nil
	}, 5*time.Second, 50*time.Millisecond, "user projection should be created")

	row, err := orgReader.Get(ctx, orgID)
	require.NoError(t, err)
	assert.Equal(t, "Runtime Org", row.Name)

	user, err := userReader.Get(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, "runtime@example.com", user.Email)
}
