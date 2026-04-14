//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	departmentv1 "github.com/medincident/medincident-query-service/gen/medincident/event/department/v1"
	orgread "github.com/medincident/medincident-query-service/internal/reader/orgstructure"
)

func publishDepartmentCreated(t *testing.T, ctx context.Context, deptID, clinicID uuid.UUID, name string) {
	t.Helper()
	wire := marshalMedincidentEnvelope(t,
		"department", deptID.String(),
		time.Now().UTC(),
		&departmentv1.DepartmentCreated{
			ClinicId: clinicID.String(),
			Name:     name,
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.department.test", wire, 0)))
}

func TestDepartment_Created_then_Read(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	clinicID := uuid.Must(uuid.NewV7())
	deptID := uuid.Must(uuid.NewV7())
	publishDepartmentCreated(t, ctx, deptID, clinicID, "Терапия")

	row, err := deptReader.Get(ctx, deptID)
	require.NoError(t, err)
	assert.Equal(t, deptID, row.ID)
	assert.Equal(t, clinicID, row.ClinicID)
	assert.Equal(t, "Терапия", row.Name)
}

func TestDepartment_DetailsChanged(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	clinicID := uuid.Must(uuid.NewV7())
	deptID := uuid.Must(uuid.NewV7())
	publishDepartmentCreated(t, ctx, deptID, clinicID, "Кардиология")

	desc := "новое описание отделения"
	wire := marshalMedincidentEnvelope(t,
		"department", deptID.String(),
		time.Now().UTC().Add(time.Second),
		&departmentv1.DepartmentDetailsChanged{
			Name:        "Кардиология №2",
			Description: &desc,
		},
	)
	require.NoError(t, handler.HandleMedincident(ctx, newTestMsg(t, "medincident.event.department.test", wire, 0)))

	row, err := deptReader.Get(ctx, deptID)
	require.NoError(t, err)
	assert.Equal(t, "Кардиология №2", row.Name)
	require.True(t, row.Description.Valid)
	assert.Equal(t, desc, row.Description.String)
}

func TestDepartment_ListByClinic(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	clinicA := uuid.Must(uuid.NewV7())
	clinicB := uuid.Must(uuid.NewV7())
	publishDepartmentCreated(t, ctx, uuid.Must(uuid.NewV7()), clinicA, "A dept 1")
	publishDepartmentCreated(t, ctx, uuid.Must(uuid.NewV7()), clinicA, "A dept 2")
	publishDepartmentCreated(t, ctx, uuid.Must(uuid.NewV7()), clinicB, "B dept 1")

	listA, err := deptReader.ListByClinic(ctx, clinicA, orgread.ListQuery{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, listA, 2)

	listB, err := deptReader.ListByClinic(ctx, clinicB, orgread.ListQuery{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, listB, 1)

	countA, err := deptReader.CountByClinic(ctx, clinicA)
	require.NoError(t, err)
	assert.Equal(t, int64(2), countA)
}

func TestDepartment_Get_NotFound(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	_, err := deptReader.Get(ctx, uuid.Must(uuid.NewV7()))
	require.Error(t, err)
	assert.Equal(t, "department_not_found", codeOf(t, err))
}
