//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/rs/zerolog"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/medincident/medincident-query-service/internal/consumer"
	"github.com/medincident/medincident-query-service/internal/drift"
	employeeproj "github.com/medincident/medincident-query-service/internal/projector/employee"
	identityproj "github.com/medincident/medincident-query-service/internal/projector/identity"
	orgproj "github.com/medincident/medincident-query-service/internal/projector/orgstructure"
	directoryread "github.com/medincident/medincident-query-service/internal/reader/directory"
	identityread "github.com/medincident/medincident-query-service/internal/reader/identity"
	orgread "github.com/medincident/medincident-query-service/internal/reader/orgstructure"
	statsread "github.com/medincident/medincident-query-service/internal/reader/stats"
)

var (
	testDB     *gorm.DB
	testLogger = zerolog.Nop()

	natsConn *nats.Conn
	testJS   jetstream.JetStream

	handler *consumer.Handler

	orgReader  *orgread.OrganizationReader
	clinReader *orgread.ClinicReader
	deptReader *orgread.DepartmentReader

	userReader    *identityread.UserReader
	sessionReader *identityread.SessionReader

	statsReader *statsread.Reader

	directoryReader *directoryread.EmployeeReader

	driftDetector *drift.Detector
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	// Postgres
	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("medincident"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to start postgres: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = pgContainer.Terminate(ctx) }()

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to get postgres DSN: %v\n", err)
		os.Exit(1)
	}
	if err := runMigrations(dsn); err != nil {
		fmt.Fprintf(os.Stderr, "failed to migrate: %v\n", err)
		os.Exit(1)
	}
	testDB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
		SkipDefaultTransaction: true,
		Logger:                 gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to open gorm: %v\n", err)
		os.Exit(1)
	}

	// NATS with JetStream — use a plain container so we control the
	// argv precisely (-js enables JetStream with no extra value).
	natsContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "nats:2.10-alpine",
			Cmd:          []string{"-js"},
			ExposedPorts: []string{"4222/tcp"},
			WaitingFor: wait.ForAll(
				wait.ForListeningPort("4222/tcp"),
				wait.ForLog("Server is ready"),
			).WithStartupTimeoutDefault(30 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to start NATS: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = natsContainer.Terminate(ctx) }()

	natsHost, err := natsContainer.Host(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to get NATS host: %v\n", err)
		os.Exit(1)
	}
	natsPort, err := natsContainer.MappedPort(ctx, "4222/tcp")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to get NATS port: %v\n", err)
		os.Exit(1)
	}
	natsURL := fmt.Sprintf("nats://%s:%s", natsHost, natsPort.Port())
	natsConn, err = nats.Connect(natsURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to connect to NATS: %v\n", err)
		os.Exit(1)
	}
	defer natsConn.Drain()

	testJS, err = jetstream.New(natsConn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to build JetStream: %v\n", err)
		os.Exit(1)
	}

	// Pre-provision streams consumed by the query service. Production
	// has operators doing this out-of-band, but hermetic tests need it
	// inline.
	if err := createStreams(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create streams: %v\n", err)
		os.Exit(1)
	}

	// Wire projectors, readers, handler.
	orgProjector := orgproj.NewProjector(testDB, &testLogger)
	employeeProjector := employeeproj.NewProjector(testDB, &testLogger)
	identProjector := identityproj.NewProjector(testDB, &testLogger)
	handler = consumer.NewHandler(orgProjector, employeeProjector, identProjector, &testLogger)

	orgReader = orgread.NewOrganizationReader(testDB, &testLogger)
	clinReader = orgread.NewClinicReader(testDB, &testLogger)
	deptReader = orgread.NewDepartmentReader(testDB, &testLogger)
	userReader = identityread.NewUserReader(testDB, &testLogger)
	sessionReader = identityread.NewSessionReader(testDB, &testLogger)
	statsReader = statsread.NewReader(testDB, &testLogger)
	directoryReader = directoryread.NewEmployeeReader(testDB, &testLogger)
	driftDetector = drift.NewDetector(testDB, &testLogger)

	os.Exit(m.Run())
}

// runMigrations invokes dbmate via `go tool` against the given DSN.
func runMigrations(dsn string) error {
	cmd := exec.Command("go", "tool", "dbmate",
		"--url", dsn,
		"--migrations-dir", "../../db/migrations",
		"--no-dump-schema",
		"up",
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func createStreams(ctx context.Context) error {
	if _, err := testJS.CreateStream(ctx, jetstream.StreamConfig{
		Name:     consumer.StreamNameMedincident,
		Subjects: []string{"medincident.event.>"},
	}); err != nil {
		return fmt.Errorf("create medincident stream: %w", err)
	}
	if _, err := testJS.CreateStream(ctx, jetstream.StreamConfig{
		Name:     consumer.StreamNameZitadel,
		Subjects: []string{"zitadel.>"},
	}); err != nil {
		return fmt.Errorf("create zitadel stream: %w", err)
	}
	return nil
}

// resetDB truncates every projection table so tests remain isolated.
func resetDB(t *testing.T) {
	t.Helper()
	raw, err := testDB.DB()
	if err != nil {
		t.Fatalf("get raw db: %v", err)
	}
	truncate := []string{
		`TRUNCATE TABLE projections.employee_cards CASCADE`,
		`TRUNCATE TABLE projections.employee_vacations CASCADE`,
		`TRUNCATE TABLE projections.employees CASCADE`,
		`TRUNCATE TABLE projections.department_counters CASCADE`,
		`TRUNCATE TABLE projections.clinic_counters CASCADE`,
		`TRUNCATE TABLE projections.organization_counters CASCADE`,
		`TRUNCATE TABLE projections.departments CASCADE`,
		`TRUNCATE TABLE projections.clinics CASCADE`,
		`TRUNCATE TABLE projections.organizations CASCADE`,
		`TRUNCATE TABLE projections.users CASCADE`,
		`TRUNCATE TABLE projections.sessions CASCADE`,
	}
	for _, q := range truncate {
		if _, err := raw.Exec(q); err != nil {
			t.Fatalf("truncate %q: %v", q, err)
		}
	}
}
