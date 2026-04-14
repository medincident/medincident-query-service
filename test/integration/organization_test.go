//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/samber/oops"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	organizationv1 "github.com/medincident/medincident-query-service/gen/medincident/event/organization/v1"
	orgread "github.com/medincident/medincident-query-service/internal/reader/orgstructure"
)

// codeOf extracts the oops Code as a string from any error in a joined
// multi-error tree.
func codeOf(t *testing.T, err error) string {
	t.Helper()
	var oe oops.OopsError
	if !errors.As(err, &oe) {
		t.Fatalf("expected oops error, got %T: %v", err, err)
	}
	code, ok := oe.Code().(string)
	if !ok {
		t.Fatalf("oops.Code() returned non-string: %T %v", oe.Code(), oe.Code())
	}
	return code
}

func TestOrganization_Created_then_Read(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())
	desc := "Крупнейшая частная клиника региона"

	wire := marshalMedincidentEnvelope(t,
		"organization", id.String(),
		time.Now().UTC(),
		&organizationv1.OrganizationCreated{
			Name:        "Клиника Пушкина",
			Description: &desc,
			LegalAddress: &organizationv1.Address{
				Text: "г. Москва, ул. Пушкина, д. Колотушкина",
				Point: &organizationv1.Point{
					Longitude: 37.6,
					Latitude:  55.75,
				},
			},
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.organization.test", wire, 0)))

	row, err := orgReader.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, id, row.ID)
	assert.Equal(t, "Клиника Пушкина", row.Name)
	assert.True(t, row.Description.Valid)
	assert.Equal(t, desc, row.Description.String)
	assert.Equal(t, "г. Москва, ул. Пушкина, д. Колотушкина", row.LegalAddress.Text)
	require.True(t, row.LegalAddress.Point.Longitude.Valid)
	assert.InDelta(t, 37.6, row.LegalAddress.Point.Longitude.Float64, 0.0001)
	require.True(t, row.LegalAddress.Point.Latitude.Valid)
	assert.InDelta(t, 55.75, row.LegalAddress.Point.Latitude.Float64, 0.0001)
}

func TestOrganization_DetailsChanged_RewritesNameAndDescription(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())
	firstDesc := "первое описание"
	secondDesc := "новое описание организации"

	createdWire := marshalMedincidentEnvelope(t,
		"organization", id.String(),
		time.Now().UTC(),
		&organizationv1.OrganizationCreated{
			Name:         "Стартовое имя",
			Description:  &firstDesc,
			LegalAddress: &organizationv1.Address{Text: "Москва, ул. Ленина, д. 1"},
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.organization.test", createdWire, 0)))

	changedWire := marshalMedincidentEnvelope(t,
		"organization", id.String(),
		time.Now().UTC().Add(time.Second),
		&organizationv1.OrganizationDetailsChanged{
			Name:        "Новое имя",
			Description: &secondDesc,
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.organization.test", changedWire, 0)))

	row, err := orgReader.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "Новое имя", row.Name)
	assert.Equal(t, secondDesc, row.Description.String)
	// Legal address stays untouched.
	assert.Equal(t, "Москва, ул. Ленина, д. 1", row.LegalAddress.Text)
}

func TestOrganization_LegalAddressChanged_RewritesCoordinates(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())

	createdWire := marshalMedincidentEnvelope(t,
		"organization", id.String(),
		time.Now().UTC(),
		&organizationv1.OrganizationCreated{
			Name:         "Первичное имя",
			LegalAddress: &organizationv1.Address{Text: "Старый адрес"},
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.organization.test", createdWire, 0)))

	changedWire := marshalMedincidentEnvelope(t,
		"organization", id.String(),
		time.Now().UTC().Add(time.Second),
		&organizationv1.OrganizationLegalAddressChanged{
			LegalAddress: &organizationv1.Address{
				Text:  "Новый адрес, д. 42",
				Point: &organizationv1.Point{Longitude: 30.31, Latitude: 59.94},
			},
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.organization.test", changedWire, 0)))

	row, err := orgReader.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "Новый адрес, д. 42", row.LegalAddress.Text)
	require.True(t, row.LegalAddress.Point.Longitude.Valid)
	assert.InDelta(t, 30.31, row.LegalAddress.Point.Longitude.Float64, 0.0001)
	require.True(t, row.LegalAddress.Point.Latitude.Valid)
	assert.InDelta(t, 59.94, row.LegalAddress.Point.Latitude.Float64, 0.0001)
}

func TestOrganization_ChangeBeforeCreate_NoopThenCreateWins(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())

	// DetailsChanged arrives first (out-of-order delivery simulation).
	changedWire := marshalMedincidentEnvelope(t,
		"organization", id.String(),
		time.Now().UTC(),
		&organizationv1.OrganizationDetailsChanged{Name: "Ignored"},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.organization.test", changedWire, 0)))
	// No row should exist yet — change is a no-op without a created row.
	_, err := orgReader.Get(ctx, id)
	require.Error(t, err)
	assert.Equal(t, "organization_not_found", codeOf(t, err))

	// Created arrives; row appears.
	createdWire := marshalMedincidentEnvelope(t,
		"organization", id.String(),
		time.Now().UTC().Add(time.Second),
		&organizationv1.OrganizationCreated{
			Name:         "Настоящее имя",
			LegalAddress: &organizationv1.Address{Text: "Адрес"},
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.organization.test", createdWire, 0)))
	row, err := orgReader.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "Настоящее имя", row.Name)
}

func TestOrganization_Get_NotFound(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	_, err := orgReader.Get(ctx, uuid.Must(uuid.NewV7()))
	require.Error(t, err)
	assert.Equal(t, "organization_not_found", codeOf(t, err))
}

func TestOrganization_List_OrdersByCreatedAtDesc(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	now := time.Now().UTC()
	ids := make([]uuid.UUID, 0, 3)
	for i := 0; i < 3; i++ {
		id := uuid.Must(uuid.NewV7())
		ids = append(ids, id)
		wire := marshalMedincidentEnvelope(t,
			"organization", id.String(),
			now.Add(time.Duration(i)*time.Minute),
			&organizationv1.OrganizationCreated{
				Name:         "Org " + id.String()[:8],
				LegalAddress: &organizationv1.Address{Text: "addr"},
			},
		)
		require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.organization.test", wire, 0)))
	}

	rows, err := orgReader.List(ctx, orgread.ListQuery{Limit: 10})
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, ids[2], rows[0].ID, "newest should come first")
	assert.Equal(t, ids[0], rows[2].ID, "oldest should come last")

	total, err := orgReader.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
}

func TestOrganization_List_LimitOutOfRange(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	_, err := orgReader.List(ctx, orgread.ListQuery{Limit: -5})
	require.Error(t, err)
	assert.Equal(t, "list_limit_out_of_range", codeOf(t, err))
}
