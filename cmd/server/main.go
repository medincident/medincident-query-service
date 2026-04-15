package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/samber/do/v2"

	"github.com/medincident/medincident-query-service/internal/config"
	"github.com/medincident/medincident-query-service/internal/consumer"
	"github.com/medincident/medincident-query-service/internal/di"
)

const shutdownTimeout = 10 * time.Second

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "config.yaml", "path to the YAML configuration file")
	flag.Parse()

	bootLogger := zerolog.New(os.Stdout).With().Timestamp().Logger()

	cfg, err := config.Read(configPath)
	if err != nil {
		bootLogger.Fatal().Err(err).Str("config", configPath).Msg("failed to read config")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	container, err := di.NewContainer(cfg)
	if err != nil {
		bootLogger.Fatal().Err(err).Msg("failed to build DI container")
	}

	logger := do.MustInvoke[*zerolog.Logger](container)
	runtime, err := do.Invoke[*consumer.Runtime](container)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to resolve consumer runtime")
	}

	if err := runtime.Start(ctx); err != nil {
		logger.Fatal().Err(err).Msg("failed to start consumer runtime")
	}
	logger.Info().Msg("query-service started")

	<-ctx.Done()
	logger.Info().Msg("query-service stopping")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := container.ShutdownWithContext(shutdownCtx); err != nil {
		logger.Error().Err(err).Msg("shutdown error")
	}
	logger.Info().Msg("query-service stopped")
}
