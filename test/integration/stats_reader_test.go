//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	employeev1 "github.com/medincident/medincident-query-service/gen/medincident/event/employee/v1"
)

func TestStatisticsReader_OrganizationStats(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	emp1 := uuid.New()
	emp2 := uuid.New()

	for i, id := range []uuid.UUID{emp1, emp2} {
		require.NoError(t, handler.HandleMedincident(ctx,
			newTestMsg(t, "medincident.event.employee.v1.hired",
				marshalMedincidentEnvelope(t, employeeAggregate, id.String(), time.Now().UTC(),
					buildEmployeeHired(orgID, deptID, "u", "nurse")),
				uint64(1000+i))))
	}

	// Start a vacation for emp1.
	vac := uuid.New()
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_started",
			marshalMedincidentEnvelope(t, employeeAggregate, emp1.String(), time.Now().UTC(),
				&employeev1.VacationStarted{
					VacationId: vac.String(),
					StartsAt:   timestamppb.Now(),
				}),
			1002)))

	stats, err := statsReader.GetOrganizationStats(ctx, orgID)
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.EmployeesTotal)
	require.Equal(t, int64(1), stats.EmployeesOnVacation)
	require.Equal(t, int64(0), stats.VacationsScheduled)
}
