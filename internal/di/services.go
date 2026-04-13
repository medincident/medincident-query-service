package di

import (
	"github.com/rs/zerolog"
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	identityproj "github.com/medincident/medincident-query-service/internal/projector/identity"
	orgproj "github.com/medincident/medincident-query-service/internal/projector/orgstructure"
	identityread "github.com/medincident/medincident-query-service/internal/reader/identity"
	orgread "github.com/medincident/medincident-query-service/internal/reader/orgstructure"
)

// ProvideOrgStructureProjector wires the orgstructure projector.
func ProvideOrgStructureProjector(injector do.Injector) (*orgproj.Projector, error) {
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

// ProvideIdentityProjector wires the identity projector.
func ProvideIdentityProjector(injector do.Injector) (*identityproj.Projector, error) {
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

// ProvideOrganizationReader wires the Organization reader.
func ProvideOrganizationReader(injector do.Injector) (*orgread.OrganizationReader, error) {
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

// ProvideClinicReader wires the Clinic reader.
func ProvideClinicReader(injector do.Injector) (*orgread.ClinicReader, error) {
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

// ProvideDepartmentReader wires the Department reader.
func ProvideDepartmentReader(injector do.Injector) (*orgread.DepartmentReader, error) {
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

// ProvideUserReader wires the User reader.
func ProvideUserReader(injector do.Injector) (*identityread.UserReader, error) {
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

// ProvideSessionReader wires the Session reader.
func ProvideSessionReader(injector do.Injector) (*identityread.SessionReader, error) {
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
