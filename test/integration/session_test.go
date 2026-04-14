//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	sessionsv1 "github.com/medincident/medincident-query-service/gen/zitadel/sessions/v1"
	identityread "github.com/medincident/medincident-query-service/internal/reader/identity"
)

func TestSession_Added_then_Read(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	sessionID := "zitadel-session-1"

	fingerprint := "fp-abc"
	description := "desktop firefox"
	wire := marshalZitadelEnvelope(t,
		"session.added", "session", sessionID,
		time.Now().UTC(),
		&sessionsv1.SessionAdded{
			UserAgent: &sessionsv1.UserAgent{
				Ip: "10.0.0.1",
				Headers: map[string]*sessionsv1.HeaderValues{
					"Accept-Language": {Values: []string{"en-US", "en"}},
					"User-Agent":      {Values: []string{"Mozilla/5.0"}},
				},
				FingerprintId: &fingerprint,
				Description:   &description,
			},
		},
	)
	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t, "zitadel.sessions.v1.test", wire, 0)))

	row, err := sessionReader.Get(ctx, sessionID)
	require.NoError(t, err)
	assert.False(t, row.UserID.Valid, "user_id should be empty until a user check")

	var ua map[string]any
	require.NoError(t, json.Unmarshal(row.UserAgent, &ua))
	assert.Equal(t, "10.0.0.1", ua["ip"])
	assert.Equal(t, "fp-abc", ua["fingerprint_id"])
	assert.Equal(t, "desktop firefox", ua["description"])
	headers, ok := ua["headers"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, headers, "Accept-Language")
}

func TestSession_UserChecked_updatesUserLink(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	sessionID := "zitadel-session-2"

	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.sessions.v1.test",
		marshalZitadelEnvelope(t,
			"session.added", "session", sessionID,
			time.Now().UTC(),
			&sessionsv1.SessionAdded{UserAgent: &sessionsv1.UserAgent{Ip: "127.0.0.1"}},
		),
		0,
	)))

	lang := "ru"
	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.sessions.v1.test",
		marshalZitadelEnvelope(t,
			"session.user.checked", "session", sessionID,
			time.Now().UTC().Add(time.Second),
			&sessionsv1.SessionUserChecked{
				UserId:            "zuser-42",
				UserResourceOwner: "medincident",
				PreferredLanguage: &lang,
				CheckedAt:         timestamppb.Now(),
			},
		),
		0,
	)))

	row, err := sessionReader.Get(ctx, sessionID)
	require.NoError(t, err)
	require.True(t, row.UserID.Valid)
	assert.Equal(t, "zuser-42", row.UserID.String)
	assert.Equal(t, "medincident", row.UserResourceOwner.String)
	require.True(t, row.PreferredLanguage.Valid)
	assert.Equal(t, "ru", row.PreferredLanguage.String)
}

func TestSession_ListByUser(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		sid := "zitadel-session-list-" + time.Now().UTC().Format("150405.000000000")
		time.Sleep(1 * time.Millisecond)
		require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
			"zitadel.sessions.v1.test",
			marshalZitadelEnvelope(t,
				"session.added", "session", sid,
				time.Now().UTC(),
				&sessionsv1.SessionAdded{},
			),
			0,
		)))
		require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
			"zitadel.sessions.v1.test",
			marshalZitadelEnvelope(t,
				"session.user.checked", "session", sid,
				time.Now().UTC().Add(time.Second),
				&sessionsv1.SessionUserChecked{
					UserId:            "zuser-42",
					UserResourceOwner: "medincident",
				},
			),
			0,
		)))
	}

	// Unattached session that should be filtered out.
	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.sessions.v1.test",
		marshalZitadelEnvelope(t,
			"session.added", "session", "orphan-session",
			time.Now().UTC(),
			&sessionsv1.SessionAdded{},
		),
		0,
	)))

	rows, err := sessionReader.ListByUser(ctx, "zuser-42", identityread.ListQuery{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, rows, 2)

	total, err := sessionReader.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
}
