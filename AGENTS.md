# Agent Instructions — medincident-query-service

Event-driven **read side** of the medincident platform. Consumes domain
events from NATS JetStream and projects them into postgres read models
that are exposed to callers via reader services. Transport (gRPC/HTTP)
is intentionally not wired yet; readers are invoked directly by whichever
transport is added next.

---

## Project layout

```
cmd/server/main.go                          — entry point, graceful shutdown
internal/
  config/                                   — YAML config types + reader
  di/                                       — samber/do providers
  model/                                    — gorm projection models
  projector/                                — event → projection mappers
    orgstructure/                            — organization/clinic/department
    identity/                                — user/session (zitadel passthrough)
  reader/                                   — query-side read methods
    orgstructure/
    identity/
  consumer/                                 — NATS JetStream consumer runtime
gen/                                        — buf-generated Go (committed)
db/migrations/                              — dbmate SQL migrations
test/integration/                           — integration tests via testcontainers
configs/config.example.yaml                 — annotated config reference
```

---

## Key libraries

| Library | Purpose |
|---|---|
| `github.com/samber/do/v2` | Dependency injection container |
| `github.com/samber/oops` | Structured errors with stack traces |
| `github.com/rs/zerolog` | Structured JSON logging |
| `gorm.io/gorm` | Postgres ORM (same as command-service) |
| `github.com/guregu/null/v6` | Nullable columns in gorm models |
| `github.com/nats-io/nats.go` | NATS client + JetStream |
| `github.com/go-playground/validator/v10` | Config validation |
| `google.golang.org/protobuf` | Envelope + event proto decoding |
| `github.com/testcontainers/testcontainers-go` | Integration tests |

---

## Tooling

```bash
task gen               # buf generate from remote proto repo
task gen:check         # fail if gen/ drifts (CI gate)
task fmt               # gofumpt + goimports via golangci-lint
task lint              # golangci-lint
task test:unit         # race, count=1
task test:integration  # testcontainers (requires Docker)
task migrate           # dbmate up (requires DATABASE_URL)
```

---

## Read model schema

All projections live under the `projections` schema.

| Table | Aggregate | Notes |
|---|---|---|
| `projections.organizations` | Organization | mirrors command-service domain.organizations |
| `projections.clinics` | Clinic | organization_id column (no FK — tolerate out-of-order delivery) |
| `projections.departments` | Department | clinic_id column (no FK) |
| `projections.users` | Zitadel user | user_id is TEXT (Zitadel id), gender stored as int, email_verified bool |
| `projections.sessions` | Zitadel session | session_id TEXT, user_agent stored as JSONB |

---

## Event → projection pipeline

1. Consumer pulls a batch from a durable JetStream consumer
2. For each message:
   1. Unmarshal the envelope (`medincident.event.v1.Envelope` or
      `zitadel.events.v1.Envelope`)
   2. Dispatch by `aggregate_type` / `event_type` to a projector
   3. Projector applies a naturally-idempotent operation (UPSERT on
      creation events, WHERE-id UPDATE on change events). JetStream's
      durable-consumer ack semantics guarantee a message is delivered
      once to a given consumer, so no external idempotency ledger is
      kept.
   4. On success, ack; on transient error, nak with delay; on malformed
      payload, term with reason

---

## Stream & subject layout

| Stream | Subjects | Durable consumer |
|---|---|---|
| `medincident` | `medincident.event.>` | `medincident-query-service-medincident` |
| `zitadel` | `zitadel.>` | `medincident-query-service-zitadel` |

Streams are **provisioned by operators** in production. The integration
test suite creates them inline with `jetstream.CreateStream` for
hermetic runs.

---

## Error handling

Use `samber/oops` for all internal errors:

```go
return oops.In("reader.orgstructure.organization").
    Code(ErrCodeOrganizationNotFound).
    Public("Organization not found.").
    With("organization_id", id).
    Errorf("not found")
```

Never use `fmt.Errorf("%w", err)` — oops handles wrapping and stack
traces. Code constants live in the package that emits them and are
matched by string by callers.

---

## Logging

Get the logger from the DI container:

```go
logger := do.MustInvoke[*zerolog.Logger](injector)
logger.Info().Str("aggregate_id", id).Str("subject", subject).Msg("projected")
```

Log structured fields, not formatted strings.

---

## Integration tests

Tests live in `test/integration/` behind `//go:build integration` and
share a testcontainers stack (postgres 17 + NATS 2 with JetStream).
`TestMain` runs migrations, creates streams, and wires the full DI
graph against the containers.

Run: `task test:integration` (requires Docker).
