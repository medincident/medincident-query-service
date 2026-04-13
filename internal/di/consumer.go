package di

import (
	"github.com/nats-io/nats.go/jetstream"
	"github.com/rs/zerolog"
	"github.com/samber/do/v2"

	"github.com/medincident/medincident-query-service/internal/config"
	"github.com/medincident/medincident-query-service/internal/consumer"
	"github.com/medincident/medincident-query-service/internal/projector/identity"
	"github.com/medincident/medincident-query-service/internal/projector/orgstructure"
)

// ProvideConsumerHandler wires the event-dispatch handler used by the
// runtime and by integration tests.
func ProvideConsumerHandler(injector do.Injector) (*consumer.Handler, error) {
	org, err := do.Invoke[*orgstructure.Projector](injector)
	if err != nil {
		return nil, err
	}
	ident, err := do.Invoke[*identity.Projector](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return consumer.NewHandler(org, ident, logger), nil
}

// ProvideConsumerRuntime wires the JetStream consumer runtime. The
// returned Runtime implements the samber/do Shutdowner protocol, so
// ShutdownWithContext takes care of stopping the workers.
func ProvideConsumerRuntime(injector do.Injector) (*consumer.Runtime, error) {
	js, err := do.Invoke[jetstream.JetStream](injector)
	if err != nil {
		return nil, err
	}
	cfg, err := do.Invoke[*config.Config](injector)
	if err != nil {
		return nil, err
	}
	handler, err := do.Invoke[*consumer.Handler](injector)
	if err != nil {
		return nil, err
	}
	logger, err := do.Invoke[*zerolog.Logger](injector)
	if err != nil {
		return nil, err
	}
	return consumer.NewRuntime(js, cfg, handler, logger), nil
}
