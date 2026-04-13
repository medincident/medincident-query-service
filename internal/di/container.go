// Package di wires the service's dependency graph via samber/do/v2.
//
// The container is built once from a loaded *config.Config. Providers
// are lifecycle-aware: anything that holds external resources (gorm
// pool, NATS connection, consumer runtime) implements the do
// Shutdowner protocol so injector.ShutdownWithContext cleans up on
// exit.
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
	do.Provide(injector, ProvideLoggerWrapper)
	do.Provide(injector, ProvideZerolog)

	// Persistence
	do.Provide(injector, ProvidePostgresDB)
	do.Provide(injector, ProvideGormDB)

	// NATS
	do.Provide(injector, ProvideNatsConnWrapper)
	do.Provide(injector, ProvideNatsConn)
	do.Provide(injector, ProvideJetStream)

	// Projectors (write-side of the read model)
	do.Provide(injector, ProvideOrgStructureProjector)
	do.Provide(injector, ProvideIdentityProjector)

	// Readers (public query API, called by whichever transport is wired later)
	do.Provide(injector, ProvideOrganizationReader)
	do.Provide(injector, ProvideClinicReader)
	do.Provide(injector, ProvideDepartmentReader)
	do.Provide(injector, ProvideUserReader)
	do.Provide(injector, ProvideSessionReader)

	// Consumer runtime
	do.Provide(injector, ProvideConsumerHandler)
	do.Provide(injector, ProvideConsumerRuntime)

	return injector, nil
}
