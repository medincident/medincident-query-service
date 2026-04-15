//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	usersv1 "github.com/medincident/medincident-query-service/gen/zitadel/users/v1"
	identityread "github.com/medincident/medincident-query-service/internal/reader/identity"
)

func TestUser_Added_then_Read(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	userID := "zitadel-user-" + time.Now().UTC().Format("150405.000000")

	nick := "Joey"
	wire := marshalZitadelEnvelope(t,
		"user.human.added", "user", userID,
		time.Now().UTC(),
		&usersv1.UserHumanAdded{
			UserName:          "joe.doe",
			FirstName:         "Joe",
			LastName:          "Doe",
			DisplayName:       "Joe Doe",
			NickName:          &nick,
			Email:             "joe@example.com",
			PreferredLanguage: "en",
			Gender:            usersv1.Gender_GENDER_MALE,
		},
	)
	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t, "zitadel.users.v1.test", wire, 0)))

	row, err := userReader.Get(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, "joe.doe", row.UserName)
	assert.Equal(t, "Joe", row.FirstName)
	assert.Equal(t, "Doe", row.LastName)
	assert.Equal(t, "joe@example.com", row.Email)
	assert.False(t, row.EmailVerified)
	assert.Equal(t, int32(usersv1.Gender_GENDER_MALE), row.Gender)
	require.True(t, row.NickName.Valid)
	assert.Equal(t, "Joey", row.NickName.String)
}

func TestUser_ProfileChanged_FieldMaskPartialUpdate(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	userID := "zitadel-user-profile"

	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.users.v1.test",
		marshalZitadelEnvelope(t,
			"user.human.added", "user", userID,
			time.Now().UTC(),
			&usersv1.UserHumanAdded{
				UserName:          "alice",
				FirstName:         "Alice",
				LastName:          "Smith",
				DisplayName:       "Alice Smith",
				Email:             "alice@example.com",
				PreferredLanguage: "en",
				Gender:            usersv1.Gender_GENDER_FEMALE,
			},
		),
		0,
	)))

	// Only first_name and last_name are in the mask; display_name and
	// preferred_language must remain untouched.
	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.users.v1.test",
		marshalZitadelEnvelope(t,
			"user.human.profile.changed", "user", userID,
			time.Now().UTC().Add(time.Second),
			&usersv1.UserHumanProfileChanged{
				FirstName:         "Alicia",
				LastName:          "Smythe",
				DisplayName:       "ignored on the wire",
				PreferredLanguage: "ignored",
				UpdatedFields: &fieldmaskpb.FieldMask{
					Paths: []string{"first_name", "last_name"},
				},
			},
		),
		0,
	)))

	row, err := userReader.Get(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, "Alicia", row.FirstName)
	assert.Equal(t, "Smythe", row.LastName)
	assert.Equal(t, "Alice Smith", row.DisplayName, "display_name not in mask — must stay")
	assert.Equal(t, "en", row.PreferredLanguage, "preferred_language not in mask — must stay")
}

func TestUser_EmailChangedAndVerified(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	userID := "zitadel-user-email"

	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.users.v1.test",
		marshalZitadelEnvelope(t,
			"user.human.added", "user", userID,
			time.Now().UTC(),
			&usersv1.UserHumanAdded{
				UserName:  "bob",
				FirstName: "Bob",
				LastName:  "Roe",
				Email:     "bob@old.example",
				Gender:    usersv1.Gender_GENDER_MALE,
			},
		),
		0,
	)))

	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.users.v1.test",
		marshalZitadelEnvelope(t,
			"user.human.email.changed", "user", userID,
			time.Now().UTC().Add(time.Second),
			&usersv1.UserHumanEmailChanged{Email: "bob@new.example"},
		),
		0,
	)))

	row, err := userReader.Get(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, "bob@new.example", row.Email)
	assert.False(t, row.EmailVerified, "email verification must reset when address changes")

	// Marker event: empty payload.
	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.users.v1.test",
		marshalZitadelEnvelope(t,
			"user.human.email.verified", "user", userID,
			time.Now().UTC().Add(2*time.Second),
			nil,
		),
		0,
	)))

	row, err = userReader.Get(ctx, userID)
	require.NoError(t, err)
	assert.True(t, row.EmailVerified)
}

func TestUser_GetByEmail(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	userID := "zitadel-user-byemail"

	require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
		"zitadel.users.v1.test",
		marshalZitadelEnvelope(t,
			"user.human.added", "user", userID,
			time.Now().UTC(),
			&usersv1.UserHumanAdded{
				UserName:  "carol",
				FirstName: "Carol",
				LastName:  "Song",
				Email:     "carol@example.com",
			},
		),
		0,
	)))

	row, err := userReader.GetByEmail(ctx, "carol@example.com")
	require.NoError(t, err)
	assert.Equal(t, userID, row.ID)
}

func TestUser_GetByEmail_NotFound(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	_, err := userReader.GetByEmail(ctx, "ghost@example.com")
	require.Error(t, err)
	assert.Equal(t, "user_not_found", codeOf(t, err))
}

func TestUser_List(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		userID := "zitadel-user-list-" + time.Now().UTC().Format("150405.000000000")
		time.Sleep(1 * time.Millisecond)
		require.NoError(t, handler.HandleZitadel(ctx, newTestMsg(t,
			"zitadel.users.v1.test",
			marshalZitadelEnvelope(t,
				"user.human.added", "user", userID,
				time.Now().UTC().Add(time.Duration(i)*time.Minute),
				&usersv1.UserHumanAdded{
					UserName:  "user" + userID,
					FirstName: "U",
					LastName:  "ser",
					Email:     userID + "@example.com",
				},
			),
			0,
		)))
	}

	rows, err := userReader.List(ctx, identityread.ListQuery{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, rows, 3)

	total, err := userReader.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
}
