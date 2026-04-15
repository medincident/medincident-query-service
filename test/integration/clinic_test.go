//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	clinicv1 "github.com/medincident/medincident-query-service/gen/medincident/event/clinic/v1"
	orgread "github.com/medincident/medincident-query-service/internal/reader/orgstructure"
)

func publishClinicCreated(t *testing.T, ctx context.Context, clinicID, orgID uuid.UUID, name string) {
	t.Helper()
	wire := marshalMedincidentEnvelope(t,
		"clinic", clinicID.String(),
		time.Now().UTC(),
		&clinicv1.ClinicCreated{
			OrganizationId: orgID.String(),
			Name:           name,
			PhysicalAddress: &clinicv1.Address{
				Text:  "Адрес клиники",
				Point: &clinicv1.Point{Longitude: 30.3, Latitude: 59.9},
			},
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.clinic.test", wire, 0)))
}

func TestClinic_Created_then_Read(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	orgID := uuid.Must(uuid.NewV7())
	clinicID := uuid.Must(uuid.NewV7())
	publishClinicCreated(t, ctx, clinicID, orgID, "Поликлиника №1")

	row, err := clinReader.Get(ctx, clinicID)
	require.NoError(t, err)
	assert.Equal(t, clinicID, row.ID)
	assert.Equal(t, orgID, row.OrganizationID)
	assert.Equal(t, "Поликлиника №1", row.Name)
	assert.Equal(t, "Адрес клиники", row.PhysicalAddress.Text)
}

func TestClinic_DetailsAndAddress_Changed(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	orgID := uuid.Must(uuid.NewV7())
	clinicID := uuid.Must(uuid.NewV7())
	publishClinicCreated(t, ctx, clinicID, orgID, "Клиника А")

	desc := "обновлённое описание клиники"
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t,
		"medincident.event.clinic.test",
		marshalMedincidentEnvelope(t,
			"clinic", clinicID.String(),
			time.Now().UTC().Add(time.Second),
			&clinicv1.ClinicDetailsChanged{Name: "Клиника Б", Description: &desc},
		),
		0,
	)))

	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t,
		"medincident.event.clinic.test",
		marshalMedincidentEnvelope(t,
			"clinic", clinicID.String(),
			time.Now().UTC().Add(2*time.Second),
			&clinicv1.ClinicPhysicalAddressChanged{
				PhysicalAddress: &clinicv1.Address{
					Text: "Новый адрес клиники",
				},
			},
		),
		0,
	)))

	row, err := clinReader.Get(ctx, clinicID)
	require.NoError(t, err)
	assert.Equal(t, "Клиника Б", row.Name)
	require.True(t, row.Description.Valid)
	assert.Equal(t, desc, row.Description.String)
	assert.Equal(t, "Новый адрес клиники", row.PhysicalAddress.Text)
	// Point was cleared because the event carried no coordinates.
	assert.False(t, row.PhysicalAddress.Point.Longitude.Valid)
}

func TestClinic_ListByOrganization_FiltersAndCounts(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	orgA := uuid.Must(uuid.NewV7())
	orgB := uuid.Must(uuid.NewV7())

	publishClinicCreated(t, ctx, uuid.Must(uuid.NewV7()), orgA, "A1")
	publishClinicCreated(t, ctx, uuid.Must(uuid.NewV7()), orgA, "A2")
	publishClinicCreated(t, ctx, uuid.Must(uuid.NewV7()), orgB, "B1")

	listA, err := clinReader.ListByOrganization(ctx, orgA, orgread.ListQuery{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, listA, 2)

	listB, err := clinReader.ListByOrganization(ctx, orgB, orgread.ListQuery{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, listB, 1)

	countA, err := clinReader.CountByOrganization(ctx, orgA)
	require.NoError(t, err)
	assert.Equal(t, int64(2), countA)

	countB, err := clinReader.CountByOrganization(ctx, orgB)
	require.NoError(t, err)
	assert.Equal(t, int64(1), countB)

	total, err := clinReader.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
}

func TestClinic_Get_NotFound(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	_, err := clinReader.Get(ctx, uuid.Must(uuid.NewV7()))
	require.Error(t, err)
	assert.Equal(t, "clinic_not_found", codeOf(t, err))
}
