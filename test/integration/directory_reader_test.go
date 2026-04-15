//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/medincident/medincident-query-service/internal/reader/directory"
)

func TestDirectoryReader_GetCard_And_ListCards(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	for i, id := range ids {
		require.NoError(t, handler.HandleMedincident(ctx,
			newTestMsg(t, "medincident.event.employee.v1.hired",
				marshalMedincidentEnvelope(t, employeeAggregate, id.String(), time.Now().UTC(),
					buildEmployeeHired(orgID, deptID, "u", "nurse")),
				uint64(2000+i))))
	}

	card, err := directoryReader.GetCard(ctx, ids[0])
	require.NoError(t, err)
	require.Equal(t, ids[0], card.EmployeeID)

	list, err := directoryReader.ListCards(ctx, directory.ListEmployeeCardsQuery{
		Filter: directory.EmployeeCardFilter{OrganizationID: &orgID},
		Limit:  10,
	})
	require.NoError(t, err)
	require.Len(t, list, 3)

	count, err := directoryReader.CountCards(ctx, directory.EmployeeCardFilter{OrganizationID: &orgID})
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
}
