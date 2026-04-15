package di

import (
	"github.com/rs/zerolog"
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/medincident/medincident-query-service/internal/drift"
	employeeproj "github.com/medincident/medincident-query-service/internal/projector/employee"
	identityproj "github.com/medincident/medincident-query-service/internal/projector/identity"
	orgproj "github.com/medincident/medincident-query-service/internal/projector/orgstructure"
	directoryread "github.com/medincident/medincident-query-service/internal/reader/directory"
	identityread "github.com/medincident/medincident-query-service/internal/reader/identity"
	orgread "github.com/medincident/medincident-query-service/internal/reader/orgstructure"
	statsread "github.com/medincident/medincident-query-service/internal/reader/stats"
)

func provideOrgStructureProjector(injector do.Injector) (*orgproj.Projector, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return orgproj.NewProjector(db, logger), nil
}

func provideEmployeeProjector(injector do.Injector) (*employeeproj.Projector, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return employeeproj.NewProjector(db, logger), nil
}

func provideIdentityProjector(injector do.Injector) (*identityproj.Projector, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return identityproj.NewProjector(db, logger), nil
}

func provideOrganizationReader(injector do.Injector) (*orgread.OrganizationReader, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return orgread.NewOrganizationReader(db, logger), nil
}

func provideClinicReader(injector do.Injector) (*orgread.ClinicReader, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return orgread.NewClinicReader(db, logger), nil
}

func provideDepartmentReader(injector do.Injector) (*orgread.DepartmentReader, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return orgread.NewDepartmentReader(db, logger), nil
}

func provideUserReader(injector do.Injector) (*identityread.UserReader, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return identityread.NewUserReader(db, logger), nil
}

func provideSessionReader(injector do.Injector) (*identityread.SessionReader, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return identityread.NewSessionReader(db, logger), nil
}

func provideStatsReader(injector do.Injector) (*statsread.Reader, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return statsread.NewReader(db, logger), nil
}

func provideEmployeeDirectoryReader(injector do.Injector) (*directoryread.EmployeeReader, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return directoryread.NewEmployeeReader(db, logger), nil
}

func provideDriftDetector(injector do.Injector) (*drift.Detector, error) {
	db, err := do.Invoke[*gorm.DB](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return drift.NewDetector(db, logger), nil
}
