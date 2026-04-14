//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	employeev1 "github.com/medincident/medincident-query-service/gen/medincident/event/employee/v1"
)

// employeeAggregate is the Envelope.AggregateType string the command
// service uses for all employee-domain events.
const employeeAggregate = "employee"

// buildEmployeeHired constructs an EmployeeHired proto message. Pass
// position="" to omit the optional position field.
func buildEmployeeHired(orgID, deptID uuid.UUID, zitadelUser, position string) *employeev1.EmployeeHired {
	return &employeev1.EmployeeHired{
		ZitadelUserId:  zitadelUser,
		OrganizationId: orgID.String(),
		DepartmentId:   deptID.String(),
		Position:       optionalString(position),
	}
}

// optionalString returns a *string holding s, or nil when s is empty.
func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// optionalStringPtr always returns a pointer to s (even when empty).
func optionalStringPtr(s string) *string { return &s }

// hireFixture hires a single employee into a fresh random
// org/department with the given event_sequence. Returns the generated
// IDs. Shared across vacation_test.go, stats_reader_test.go, etc.
func hireFixture(t *testing.T, seq uint64) (orgID, deptID, empID uuid.UUID) {
	t.Helper()
	orgID = uuid.New()
	deptID = uuid.New()
	empID = uuid.New()
	ctx := context.Background()
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.hired",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				buildEmployeeHired(orgID, deptID, "u-"+empID.String(), "nurse")),
			seq)))
	return orgID, deptID, empID
}
