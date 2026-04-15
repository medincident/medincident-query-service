//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	employeev1 "github.com/medincident/medincident-query-service/gen/medincident/event/employee/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

func TestEmployeeHired_CreatesRowAndCounters(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	empID := uuid.New()
	occurredAt := time.Now().UTC().Truncate(time.Second)

	ev := buildEmployeeHired(orgID, deptID, "zitadel-user-1", "nurse")
	wire := marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), occurredAt, ev)
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.hired", wire, 7)))

	var got model.Employee
	require.NoError(t, testDB.Where("id = ?", empID).First(&got).Error)
	require.Equal(t, orgID, got.OrganizationID)
	require.Equal(t, deptID, got.DepartmentID)
	require.Nil(t, got.ClinicID, "clinic_id must be null until back-fill")
	require.Equal(t, int64(7), got.EventSequence)

	var oc model.OrganizationCounters
	require.NoError(t, testDB.Where("organization_id = ?", orgID).First(&oc).Error)
	require.Equal(t, 1, oc.EmployeesTotal)

	var dc model.DepartmentCounters
	require.NoError(t, testDB.Where("department_id = ?", deptID).First(&dc).Error)
	require.Equal(t, 1, dc.EmployeesTotal)

	var cc int64
	require.NoError(t, testDB.Model(&model.ClinicCounters{}).Count(&cc).Error)
	require.Equal(t, int64(0), cc)

	var card model.EmployeeCard
	require.NoError(t, testDB.Where("employee_id = ?", empID).First(&card).Error)
	require.Equal(t, "zitadel-user-1", card.ZitadelUserID)
	require.Equal(t, orgID, card.OrganizationID)
}

func TestEmployeeHired_RedeliveryIsIdempotent(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	empID := uuid.New()
	occurredAt := time.Now().UTC().Truncate(time.Second)
	ev := buildEmployeeHired(orgID, deptID, "zitadel-user-1", "nurse")
	wire := marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), occurredAt, ev)

	for i := 0; i < 3; i++ {
		require.NoError(t, handler.HandleMedincident(ctx,
			newTestMsg(t, "medincident.event.employee.v1.hired", wire, 7)))
	}

	var oc model.OrganizationCounters
	require.NoError(t, testDB.Where("organization_id = ?", orgID).First(&oc).Error)
	require.Equal(t, 1, oc.EmployeesTotal, "redelivery must not double-count")
}

func TestEmployeePositionChanged_UpdatesPosition(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	empID := uuid.New()

	hire := marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
		buildEmployeeHired(orgID, deptID, "u1", "nurse"))
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.hired", hire, 10)))

	change := marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
		&employeev1.EmployeePositionChanged{Position: optionalStringPtr("senior nurse")})
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.position_changed", change, 11)))

	var got model.Employee
	require.NoError(t, testDB.Where("id = ?", empID).First(&got).Error)
	require.Equal(t, "senior nurse", got.Position.String)
	require.Equal(t, int64(11), got.EventSequence)

	var card model.EmployeeCard
	require.NoError(t, testDB.Where("employee_id = ?", empID).First(&card).Error)
	require.Equal(t, "senior nurse", card.Position.String)
}

func TestEmployeeDepartmentChanged_MovesCounters(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	oldDept := uuid.New()
	newDept := uuid.New()
	empID := uuid.New()

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.hired",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				buildEmployeeHired(orgID, oldDept, "u1", "nurse")),
			20)))

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.department_changed",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.EmployeeDepartmentChanged{DepartmentId: newDept.String()}),
			21)))

	var emp model.Employee
	require.NoError(t, testDB.Where("id = ?", empID).First(&emp).Error)
	require.Equal(t, newDept, emp.DepartmentID)
	require.Equal(t, int64(21), emp.EventSequence)

	var oldDeptCounter, newDeptCounter model.DepartmentCounters
	require.NoError(t, testDB.Where("department_id = ?", oldDept).First(&oldDeptCounter).Error)
	require.Equal(t, 0, oldDeptCounter.EmployeesTotal)
	require.NoError(t, testDB.Where("department_id = ?", newDept).First(&newDeptCounter).Error)
	require.Equal(t, 1, newDeptCounter.EmployeesTotal)
}

func TestEmployeeTerminated_SoftDeletesAndDecrements(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	empID := uuid.New()
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.hired",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				buildEmployeeHired(orgID, deptID, "u1", "nurse")),
			30)))

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.terminated",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.EmployeeTerminated{}),
			31)))

	var emp model.Employee
	require.NoError(t, testDB.Where("id = ?", empID).First(&emp).Error)
	require.True(t, emp.TerminatedAt.Valid)

	var oc model.OrganizationCounters
	require.NoError(t, testDB.Where("organization_id = ?", orgID).First(&oc).Error)
	require.Equal(t, 0, oc.EmployeesTotal)

	var dc model.DepartmentCounters
	require.NoError(t, testDB.Where("department_id = ?", deptID).First(&dc).Error)
	require.Equal(t, 0, dc.EmployeesTotal)

	var card model.EmployeeCard
	require.NoError(t, testDB.Where("employee_id = ?", empID).First(&card).Error)
	require.True(t, card.TerminatedAt.Valid)
}

func TestFullLifecycle_ZerosCountersAndNoDrift(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	empID := uuid.New()
	vacID := uuid.New()

	type step struct {
		subj string
		msg  proto.Message
		seq  uint64
	}
	steps := []step{
		{"hired", buildEmployeeHired(orgID, deptID, "u", "nurse"), 5000},
		{"vacation_scheduled", &employeev1.VacationScheduled{
			VacationId: vacID.String(),
			StartsAt:   timestamppb.New(time.Now().UTC().Add(time.Hour)),
		}, 5001},
		{"vacation_started", &employeev1.VacationStarted{
			VacationId: vacID.String(),
			StartsAt:   timestamppb.Now(),
		}, 5002},
		{"vacation_ended", &employeev1.VacationEnded{
			VacationId: vacID.String(),
			EndsAt:     timestamppb.Now(),
		}, 5003},
		{"terminated", &employeev1.EmployeeTerminated{}, 5004},
	}

	apply := func(s step) {
		wire := marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(), s.msg)
		require.NoError(t, handler.HandleMedincident(ctx,
			newTestMsg(t, "medincident.event.employee.v1."+s.subj, wire, s.seq)))
	}

	// First pass.
	for _, s := range steps {
		apply(s)
	}
	// Replay (idempotency).
	for _, s := range steps {
		apply(s)
	}

	var oc model.OrganizationCounters
	require.NoError(t, testDB.Where("organization_id = ?", orgID).First(&oc).Error)
	require.Equal(t, 0, oc.EmployeesTotal)

	var dc model.DepartmentCounters
	require.NoError(t, testDB.Where("department_id = ?", deptID).First(&dc).Error)
	require.Equal(t, 0, dc.EmployeesTotal)

	reports, err := driftDetector.Run(ctx)
	require.NoError(t, err)
	require.Empty(t, reports, "final state must have no drift")
}

func TestEmployeeHired_LegacySequence(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	deptID := uuid.New()
	empID := uuid.New()

	ev := buildEmployeeHired(orgID, deptID, "u1", "nurse")
	wire := marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(), ev)

	// Two deliveries with seq=0 (legacy path — no Medincident-Seq header).
	for i := 0; i < 2; i++ {
		require.NoError(t, handler.HandleMedincident(ctx,
			newTestMsg(t, "medincident.event.employee.v1.hired", wire, 0)))
	}

	var oc model.OrganizationCounters
	require.NoError(t, testDB.Where("organization_id = ?", orgID).First(&oc).Error)
	require.Equal(t, 1, oc.EmployeesTotal, "legacy path must still be idempotent on create")
}
