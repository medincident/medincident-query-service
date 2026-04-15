package main

import (
	"context"
	"log"
	"os"

	"github.com/rs/zerolog"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/medincident/medincident-query-service/internal/drift"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL unset")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	logger := zerolog.New(os.Stdout).With().Timestamp().Logger()
	reports, err := drift.NewDetector(db, &logger).Run(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range reports {
		logger.Error().
			Str("invariant", r.Invariant).
			Str("scope_id", r.ScopeID).
			Int64("counter", r.Counter).
			Int64("truth", r.Truth).
			Msg("drift")
	}
	if len(reports) > 0 {
		os.Exit(1)
	}
}
