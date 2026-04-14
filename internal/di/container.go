// Package di wires the service's dependency graph via samber/do/v2.
//
// The container is built once from a loaded *config.Config. Providers
// are lifecycle-aware: anything that holds external resources (gorm
// pool, NATS connection, consumer runtime) is held by a private
// wrapper that implements the do Shutdowner protocol. Consumers depend
// on the real type (e.g. *gorm.DB, *nats.Conn), not the wrapper.
//
// Provider functions are all unexported — NewContainer is the only
// public entry point. Consumers resolve dependencies via do.Invoke on
// the returned injector, keyed by the real type.
package di

import (
	"github.com/samber/do/v2"

	"github.com/medincident/medincident-query-service/internal/config"
)

// NewContainer wires all providers and returns a ready-to-invoke injector.
func NewContainer(cfg *config.Config) (do.Injector, error) {
	injector := do.New()

	do.ProvideValue(injector, cfg)

	// Logging
	do.Provide(injector, provideLoggerWrapper)
	do.Provide(injector, provideZerolog)

	// Persistence
	do.Provide(injector, providePostgresDBWrapper)
	do.Provide(injector, provideGormDB)

	// NATS
	do.Provide(injector, provideNatsConnWrapper)
	do.Provide(injector, provideNatsConn)
	do.Provide(injector, provideJetStream)

	// Projectors (write-side of the read model)
	do.Provide(injector, provideOrgStructureProjector)
	do.Provide(injector, provideEmployeeProjector)
	do.Provide(injector, provideIdentityProjector)

	// Readers (public query API, called by whichever transport is wired later)
	do.Provide(injector, provideOrganizationReader)
	do.Provide(injector, provideClinicReader)
	do.Provide(injector, provideDepartmentReader)
	do.Provide(injector, provideUserReader)
	do.Provide(injector, provideSessionReader)
	do.Provide(injector, provideStatsReader)
	do.Provide(injector, provideEmployeeDirectoryReader)
	do.Provide(injector, provideDriftDetector)

	// Consumer runtime
	do.Provide(injector, provideConsumerHandler)
	do.Provide(injector, provideConsumerRuntime)

	return injector, nil
}
