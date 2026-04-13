-- migrate:up

-- All read-model tables live under the projections schema. Projectors
-- consume domain and zitadel events off NATS JetStream and write into
-- these tables. The schema is safe to wipe and rebuild from the event
-- log at any time.
CREATE SCHEMA IF NOT EXISTS projections;

-- migrate:down
DROP SCHEMA IF EXISTS projections CASCADE;
