# Development outbox Lambda

Source preparation only: no dispatcher, schedule, topic, dedicated database role
or credential has been deployed. The application migration remains incomplete.

This entrypoint runs `events.DispatchSNS` with one publication-only connection,
without loading HTTP sessions, schema-owner credentials, NATS or Temporal.
It reads the existing registry's directed-subject declarations without serving
routes or booting workers. Business writes still commit their original envelope
to the outbox; consumers retain the existing inbox and AfterCommit contracts.

The deployment must use:

- AWS account `737498657979`, region `ap-south-1` and shared dev private subnets.
- Function `helivanta-development-outbox-dispatcher`, alias `live`, reserved
  concurrency one and timeout at least 150 seconds. No Function URL or HTTP path.
- EventBridge rule `helivanta-development-outbox-dispatcher` targeting that alias.
  Its resource policy must allow only `events.amazonaws.com` with the exact rule
  ARN and source account. No general-purpose invoke grant. Event metadata checks
  are additional validation, not a substitute for this AWS policy.
- Environment `HELIVANTA_OUTBOX_DATABASE_SECRET_ARN` identifying Secrets Manager
  secret `helivanta/development/outbox` (including its generated ARN suffix).
  The role needs `GetSecretValue` on this one ARN, its scoped KMS decryption,
  `sns:Publish` only on `helivanta-development-events`, and its own ENI/log grants.
  It must not retrieve other product, schema-owner or shared administrator secrets.
- Credential JSON fields `host`, integer `port`, `dbname`, `username`, `password`.
  They must name the pinned shared RDS host, port 5432, fresh database
  `helivanta_development` and role `helivanta_outbox_dispatcher`. Secret material
  is never included in Terraform variables, output, source or environment values.
- An isolated LOGIN/BYPASSRLS PostgreSQL role, with no role memberships,
  superuser/replication/role/database/schema creation or table ownership. Grant
  schema USAGE and **only SELECT/UPDATE on `public.outbox_events`**. No ledger,
  other user table, INSERT, DELETE or column-level REFERENCES access. Remove
  PUBLIC database access and grant this role CONNECT only to its product DB.
  The constructor verifies the effective table/column and DDL privileges before
  dispatch. Existing broad `helivanta_system` is intentionally rejected.
- The ZIP contains root `bootstrap` and `rds-ap-south-1-bundle.pem`. PostgreSQL
  uses `sslmode=verify-full`, a five-second connect limit and bounded SQL timeouts.
  The public CA bundle is pinned in `infra/aws/certs/`; its SHA256 is
  `ca4a9dc14e06c3f84274eff3ffed0e5d4d3463141593e1159eb4a0904df6cd74`.
  It matched AWS's official regional truststore byte for byte on 2026-12-09.

The handler bounds each invocation to 140 seconds. It fetches AWSCURRENT on
each valid invocation, closes its one-connection pool afterward and sanitizes
dependency errors/panics. The dispatcher claims at most twenty events for two
minutes and has its own 110-second deadline. Failed/uncertain publication retains
the durable lease and original business event identity for subsequent retries.

Before activation, apply the reviewed fresh schema/role plan, provision the real
per-consumer queues/subscriptions/DLQs, and verify IAM-origin denial, TLS, queue
delivery, duplicate/AfterCommit handling and backlog/failure alarms. Schedule
retry/age bounds must avoid an unbounded pileup behind concurrency one. An AWS
publish acknowledgment proves broker acceptance, not downstream business success.
