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
	"github.com/medincident/medincident-query-service/internal/model"
)

func TestVacationScheduled_InsertsRow(t *testing.T) {
	ctx := context.Background()
	resetDB(t)
	_, _, empID := hireFixture(t, 100)
	vacID := uuid.New()

	ev := &employeev1.VacationScheduled{
		VacationId: vacID.String(),
		StartsAt:   timestamppb.New(time.Now().UTC().Add(24 * time.Hour)),
		EndsAt:     timestamppb.New(time.Now().UTC().Add(72 * time.Hour)),
	}
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_scheduled",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(), ev),
			101)))

	var v model.EmployeeVacation
	require.NoError(t, testDB.Where("id = ?", vacID).First(&v).Error)
	require.Equal(t, model.VacationStateScheduled, v.State)
	require.Equal(t, empID, v.EmployeeID)
}

func TestVacationStarted_TransitionsAndUpdatesCard(t *testing.T) {
	ctx := context.Background()
	resetDB(t)
	_, _, empID := hireFixture(t, 200)
	vacID := uuid.New()

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_scheduled",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.VacationScheduled{
					VacationId: vacID.String(),
					StartsAt:   timestamppb.New(time.Now().UTC().Add(time.Hour)),
				}),
			201)))
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_started",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.VacationStarted{
					VacationId: vacID.String(),
					StartsAt:   timestamppb.New(time.Now().UTC()),
				}),
			202)))

	var v model.EmployeeVacation
	require.NoError(t, testDB.Where("id = ?", vacID).First(&v).Error)
	require.Equal(t, model.VacationStateActive, v.State)

	var card model.EmployeeCard
	require.NoError(t, testDB.Where("employee_id = ?", empID).First(&card).Error)
	require.NotNil(t, card.CurrentVacationID)
	require.Equal(t, vacID, *card.CurrentVacationID)
}

func TestVacationEnded_ClearsCard(t *testing.T) {
	ctx := context.Background()
	resetDB(t)
	_, _, empID := hireFixture(t, 300)
	vacID := uuid.New()

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_started",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.VacationStarted{
					VacationId: vacID.String(),
					StartsAt:   timestamppb.Now(),
				}),
			301)))
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_ended",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.VacationEnded{
					VacationId: vacID.String(),
					EndsAt:     timestamppb.Now(),
				}),
			302)))

	var v model.EmployeeVacation
	require.NoError(t, testDB.Where("id = ?", vacID).First(&v).Error)
	require.Equal(t, model.VacationStateEnded, v.State)

	var card model.EmployeeCard
	require.NoError(t, testDB.Where("employee_id = ?", empID).First(&card).Error)
	require.Nil(t, card.CurrentVacationID)
}

func TestVacationEndDateChanged(t *testing.T) {
	ctx := context.Background()
	resetDB(t)
	_, _, empID := hireFixture(t, 400)
	vacID := uuid.New()

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_scheduled",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.VacationScheduled{
					VacationId: vacID.String(),
					StartsAt:   timestamppb.New(time.Now().UTC().Add(time.Hour)),
				}),
			401)))

	newEnd := time.Now().UTC().Add(96 * time.Hour)
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_end_date_changed",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.VacationEndDateChanged{
					VacationId: vacID.String(),
					EndsAt:     timestamppb.New(newEnd),
				}),
			402)))

	var v model.EmployeeVacation
	require.NoError(t, testDB.Where("id = ?", vacID).First(&v).Error)
	require.True(t, v.EndsAt.Valid)
	require.WithinDuration(t, newEnd, v.EndsAt.Time, time.Second)
}

func TestVacationCancelled(t *testing.T) {
	ctx := context.Background()
	resetDB(t)
	_, _, empID := hireFixture(t, 500)
	vacID := uuid.New()

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_scheduled",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.VacationScheduled{
					VacationId: vacID.String(),
					StartsAt:   timestamppb.New(time.Now().UTC().Add(time.Hour)),
				}),
			501)))
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.vacation_cancelled",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				&employeev1.VacationCancelled{VacationId: vacID.String()}),
			502)))

	var v model.EmployeeVacation
	require.NoError(t, testDB.Where("id = ?", vacID).First(&v).Error)
	require.Equal(t, model.VacationStateCancelled, v.State)
}
