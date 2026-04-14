//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	clinicv1 "github.com/medincident/medincident-query-service/gen/medincident/event/clinic/v1"
	departmentv1 "github.com/medincident/medincident-query-service/gen/medincident/event/department/v1"
	organizationv1 "github.com/medincident/medincident-query-service/gen/medincident/event/organization/v1"
	"github.com/medincident/medincident-query-service/internal/model"
)

// TestEmployeeHired_BeforeDepartmentCreated_BackfillsClinic exercises
// the out-of-order path where an EmployeeHired event arrives before
// DepartmentCreated for the same department. The employee row starts
// with clinic_id=NULL; the later DepartmentCreated must back-fill
// clinic_id, bump clinic_counters.employees_total, and patch the
// denormalised employee_cards row.
func TestEmployeeHired_BeforeDepartmentCreated_BackfillsClinic(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	clinicID := uuid.New()
	deptID := uuid.New()
	empID := uuid.New()

	// Seed organization + clinic so DepartmentCreated can resolve the
	// parent org_id for counter bumps.
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.organization.v1.created",
			marshalMedincidentEnvelope(t, "organization", orgID.String(), time.Now().UTC(),
				&organizationv1.OrganizationCreated{
					Name:         "org",
					LegalAddress: &organizationv1.Address{Text: "addr"},
				}),
			598)))
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.clinic.v1.created",
			marshalMedincidentEnvelope(t, "clinic", clinicID.String(), time.Now().UTC(),
				&clinicv1.ClinicCreated{
					OrganizationId:  orgID.String(),
					Name:            "c",
					PhysicalAddress: &clinicv1.Address{Text: "addr"},
				}),
			599)))

	// Hire BEFORE the department exists.
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.hired",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				buildEmployeeHired(orgID, deptID, "u1", "nurse")),
			600)))

	var emp model.Employee
	require.NoError(t, testDB.Where("id = ?", empID).First(&emp).Error)
	require.Nil(t, emp.ClinicID, "pre-backfill state: clinic_id must be null")

	// DepartmentCreated arrives.
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.department.v1.created",
			marshalMedincidentEnvelope(t, "department", deptID.String(), time.Now().UTC(),
				&departmentv1.DepartmentCreated{ClinicId: clinicID.String(), Name: "d"}),
			601)))

	require.NoError(t, testDB.Where("id = ?", empID).First(&emp).Error)
	require.NotNil(t, emp.ClinicID)
	require.Equal(t, clinicID, *emp.ClinicID)

	var cc model.ClinicCounters
	require.NoError(t, testDB.Where("clinic_id = ?", clinicID).First(&cc).Error)
	require.Equal(t, 1, cc.EmployeesTotal)

	var card model.EmployeeCard
	require.NoError(t, testDB.Where("employee_id = ?", empID).First(&card).Error)
	require.NotNil(t, card.ClinicID)
	require.Equal(t, clinicID, *card.ClinicID)
}

// TestClinicCreated_IncrementsOrgCounter asserts that publishing a
// ClinicCreated after OrganizationCreated ticks organization_counters.clinics_total.
func TestClinicCreated_IncrementsOrgCounter(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	clinicID := uuid.New()

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.organization.v1.created",
			marshalMedincidentEnvelope(t, "organization", orgID.String(), time.Now().UTC(),
				&organizationv1.OrganizationCreated{
					Name:         "org",
					LegalAddress: &organizationv1.Address{Text: "addr"},
				}),
			800)))

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.clinic.v1.created",
			marshalMedincidentEnvelope(t, "clinic", clinicID.String(), time.Now().UTC(),
				&clinicv1.ClinicCreated{
					OrganizationId:  orgID.String(),
					Name:            "c",
					PhysicalAddress: &clinicv1.Address{Text: "addr"},
				}),
			801)))

	var oc model.OrganizationCounters
	require.NoError(t, testDB.Where("organization_id = ?", orgID).First(&oc).Error)
	require.Equal(t, 1, oc.ClinicsTotal)
}

// TestEmployeeCard_OrgRenameBackfills asserts that renaming an
// organization propagates the new name onto the denormalised
// employee_cards.organization_name column.
func TestEmployeeCard_OrgRenameBackfills(t *testing.T) {
	ctx := context.Background()
	resetDB(t)

	orgID := uuid.New()
	clinicID := uuid.New()
	deptID := uuid.New()
	empID := uuid.New()

	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.organization.v1.created",
			marshalMedincidentEnvelope(t, "organization", orgID.String(), time.Now().UTC(),
				&organizationv1.OrganizationCreated{
					Name:         "old-name",
					LegalAddress: &organizationv1.Address{Text: "a"},
				}),
			900)))
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.clinic.v1.created",
			marshalMedincidentEnvelope(t, "clinic", clinicID.String(), time.Now().UTC(),
				&clinicv1.ClinicCreated{
					OrganizationId:  orgID.String(),
					Name:            "c",
					PhysicalAddress: &clinicv1.Address{Text: "addr"},
				}),
			901)))
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.department.v1.created",
			marshalMedincidentEnvelope(t, "department", deptID.String(), time.Now().UTC(),
				&departmentv1.DepartmentCreated{ClinicId: clinicID.String(), Name: "d"}),
			902)))
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.employee.v1.hired",
			marshalMedincidentEnvelope(t, employeeAggregate, empID.String(), time.Now().UTC(),
				buildEmployeeHired(orgID, deptID, "u1", "nurse")),
			903)))

	// Rename org.
	require.NoError(t, handler.HandleMedincident(ctx,
		newTestMsg(t, "medincident.event.organization.v1.details_changed",
			marshalMedincidentEnvelope(t, "organization", orgID.String(), time.Now().UTC(),
				&organizationv1.OrganizationDetailsChanged{Name: "new-name"}),
			904)))

	var card model.EmployeeCard
	require.NoError(t, testDB.Where("employee_id = ?", empID).First(&card).Error)
	require.Equal(t, "new-name", card.OrganizationName.String)
}
