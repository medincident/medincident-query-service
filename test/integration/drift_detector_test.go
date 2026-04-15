//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDriftDetector_ReportsManualCounterDrift(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	for i := 0; i < 3; i++ {
		empID := uuid.New()
		require.NoError(t, handler.HandleMedincident(ctx,
			newTestMsg(t, "medincident.event.employee.v1.hired",
				marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
					buildEmployeeHired(orgID, deptID, "u", "nurse")),
				uint64(3000+i))))
	}

	reports, err := driftDetector.Run(ctx)
	require.NoError(t, err)
	require.Empty(t, reports, "clean state must have no drift")

	// Corrupt the counter.
	require.NoError(t, testDB.Exec(
		`UPDATE projections.organization_counters SET employees_total = 999 WHERE organization_id = ?`,
		orgID).Error)

	reports, err = driftDetector.Run(ctx)
	require.NoError(t, err)
	require.Len(t, reports, 1)
	require.Equal(t, "organization_counters.employees_total", reports[0].Invariant)
	require.Equal(t, int64(999), reports[0].Counter)
	require.Equal(t, int64(3), reports[0].Truth)
}

func TestDriftDetector_OrphanVacation(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	vacID := uuid.New()
	require.NoError(t, testDB.Exec(
		`INSERT INTO projections.employee_vacations (id, employee_id, state, starts_at, created_at, updated_at)
         VALUES (?, ?, 'active', now(), now(), now())`,
		vacID, uuid.New()).Error)

	reports, err := driftDetector.Run(ctx)
	require.NoError(t, err)
	var found bool
	for _, r := range reports {
		if r.Invariant == "orphan_employee_vacation" && r.ScopeID == vacID.String() {
			found = true
		}
	}
	require.True(t, found, "orphan vacation must be reported")
}
