// Package config loads, expands and validates the YAML configuration
// file used by the service entry point.
package config

import (
	"errors"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/samber/oops"
	"gopkg.in/yaml.v3"
)

// validate is the app-scope validator instance. validator.Validate is
// safe for concurrent use and caches struct metadata across calls, so
// a package-level var is both simpler and faster than rebuilding it
// per Read.
var validate = validator.New(validator.WithRequiredStructEnabled())

// Error codes emitted by Read.
const (
	ErrCodeConfigReadFailed      = "read_failed"
	ErrCodeConfigUnmarshalFailed = "unmarshal_failed"
	ErrCodeConfigValidateFailed  = "validate_failed"
)

// Config is the root application configuration.
type Config struct {
	Postgres PostgresConfig `yaml:"postgres" validate:"required"`
	Nats     NatsConfig     `yaml:"nats"     validate:"required"`
	Consumer ConsumerConfig `yaml:"consumer" validate:"required"`
	Zerolog  ZerologConfig  `yaml:"zerolog"  validate:"required"`
}

// PostgresConfig configures the read-model Postgres pool.
type PostgresConfig struct {
	DSN  string             `yaml:"dsn"  validate:"required,startswith=postgres://|startswith=postgresql://"`
	Pool PostgresPoolConfig `yaml:"pool" validate:"required"`
}

// PostgresPoolConfig tunes the underlying *sql.DB pool.
type PostgresPoolConfig struct {
	MaxOpenConns    int           `yaml:"max_open_conns"     validate:"required,min=1,max=10000"`
	MaxIdleConns    int           `yaml:"max_idle_conns"     validate:"min=0,ltefield=MaxOpenConns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"  validate:"required,min=1s"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time" validate:"required,min=1s"`
}

// NatsConfig holds NATS connection settings.
type NatsConfig struct {
	URL           string        `yaml:"url"            validate:"required,url"`
	MaxReconnects int           `yaml:"max_reconnects" validate:"min=-1"`
	ReconnectWait time.Duration `yaml:"reconnect_wait" validate:"required,min=100ms"`
}

// ConsumerConfig tunes the JetStream pull consumer runtime.
type ConsumerConfig struct {
	Name         string        `yaml:"name"          validate:"required,min=1,max=128"`
	BatchSize    int           `yaml:"batch_size"    validate:"required,min=1,max=4096"`
	FetchTimeout time.Duration `yaml:"fetch_timeout" validate:"required,min=100ms,max=1m"`
	NakDelay     time.Duration `yaml:"nak_delay"     validate:"required,min=100ms,max=10m"`
	MaxDeliver   int           `yaml:"max_deliver"   validate:"required,min=1,max=1000"`
}

// Default values applied by defaultConfig when a field is absent from
// the loaded YAML.
const (
	defaultPostgresMaxOpenConns    = 20
	defaultPostgresMaxIdleConns    = 2
	defaultPostgresConnMaxLifetime = 30 * time.Minute
	defaultPostgresConnMaxIdleTime = 5 * time.Minute

	defaultNatsURL           = "nats://localhost:4222"
	defaultNatsMaxReconnects = -1
	defaultNatsReconnectWait = 2 * time.Second

	defaultConsumerName         = "medincident-query-service"
	defaultConsumerBatchSize    = 64
	defaultConsumerFetchTimeout = 2 * time.Second
	defaultConsumerNakDelay     = 5 * time.Second
	defaultConsumerMaxDeliver   = 10
)

func defaultConfig() Config {
	return Config{
		Postgres: PostgresConfig{
			Pool: PostgresPoolConfig{
				MaxOpenConns:    defaultPostgresMaxOpenConns,
				MaxIdleConns:    defaultPostgresMaxIdleConns,
				ConnMaxLifetime: defaultPostgresConnMaxLifetime,
				ConnMaxIdleTime: defaultPostgresConnMaxIdleTime,
			},
		},
		Nats: NatsConfig{
			URL:           defaultNatsURL,
			MaxReconnects: defaultNatsMaxReconnects,
			ReconnectWait: defaultNatsReconnectWait,
		},
		Consumer: ConsumerConfig{
			Name:         defaultConsumerName,
			BatchSize:    defaultConsumerBatchSize,
			FetchTimeout: defaultConsumerFetchTimeout,
			NakDelay:     defaultConsumerNakDelay,
			MaxDeliver:   defaultConsumerMaxDeliver,
		},
		Zerolog: ZerologConfig{
			Level:      "info",
			Timestamp:  true,
			TimeFormat: time.RFC3339,
			Outputs: []ZerologOutputConfig{
				{
					Type:       ZerologOutputTypeConsole,
					Target:     ZerologConsoleTargetStdout,
					Pretty:     true,
					TimeFormat: "15:04:05",
					PartsOrder: []string{"time", "level", "caller", "message"},
				},
			},
		},
	}
}

// formatValidationErrors walks validator.ValidationErrors and returns
// a sorted slice like ["Nats.URL: required", "Consumer.Name: required"].
func formatValidationErrors(err error) []string {
	var ve validator.ValidationErrors
	if !errors.As(err, &ve) {
		return []string{err.Error()}
	}
	msgs := make([]string, 0, len(ve))
	for _, fe := range ve {
		ns := strings.TrimPrefix(fe.StructNamespace(), "Config.")
		tag := fe.Tag()
		if param := fe.Param(); param != "" {
			tag = tag + "=" + param
		}
		msgs = append(msgs, ns+": "+tag)
	}
	sort.Strings(msgs)
	return msgs
}

// Read loads a YAML config file from path and expands ${VAR} / $VAR
// references in its content using the current process environment.
func Read(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, oops.
			In("config").
			Code(ErrCodeConfigReadFailed).
			With("path", path).
			Wrap(err)
	}
	expanded := os.ExpandEnv(string(data))
	cfg := defaultConfig()
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, oops.
			In("config").
			Code(ErrCodeConfigUnmarshalFailed).
			With("path", path).
			Wrap(err)
	}
	if err := validate.Struct(&cfg); err != nil {
		return nil, oops.
			In("config").
			Code(ErrCodeConfigValidateFailed).
			With("path", path).
			With("violations", formatValidationErrors(err)).
			Wrap(err)
	}
	return &cfg, nil
}
