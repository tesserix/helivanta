# Initial shared-development application schema

Prepared for separate named schema approval; **not applied**. The earlier
approval initialized only the empty database, roles and credentials. The real
schema plan still reports zero user relations and `applied=false`.

Target: AWS `737498657979`, `ap-south-1`, shared resource
`db-3JVMXNZ43HN2PRVLUOVJWQSAQU`, logical database `helivanta_development`.
The initialized roles, existing Secrets Manager values, shared VPC/RDS and other
products remain intact. No production data is copied, no service/worker is
started and no GKE, CNPG, backup, DNS, identity provider or release flag changes.

## Exact reviewed scope

The task applies **408 canonical migrations**, preserving the existing platform
and module registration order. Their exact SQL and concurrent-index declarations
are hashed as an ordered JSON manifest:

```text
8a46cb72a70038a51b9c55fd2a2d4e6516519afb2118bb7f420cbfd0ab1a5c90
```

This includes the canonical audit, IAM, reference, clinical, workforce, pharmacy,
supply, billing/payment, emergency and other registered module schemas; trusted
`btree_gist`/`pg_trgm` extensions; existing RLS/permission definitions; static
reference initialization; and the prepared event lease/inbox/index migrations.
It does not fabricate user accounts, tenant memberships, clinical authority or
workflow completion. No external NATS/Temporal/OpenFGA/OpenBao/AI call occurs in
this schema-only task. Schema presence is not a working application integration.

Sources:

- [`cmd/aws-dev-schema`](../../../../backend/cmd/aws-dev-schema/main.go) — operator wiring and guarded modes.
- [`internal/awsschema`](../../../../backend/internal/awsschema/schema.go) — exact ordered manifest, initial-empty guard, canonical runner and lints.
- [`internal/awsdevdb/schema_runtime.go`](../../../../backend/internal/awsdevdb/schema_runtime.go) — pinned AWS target and existing-credential connections.
- [`tenantdb.OpenMigrationConfigs`](../../../../backend/pkg/tenantdb/db.go) — app/owner authority checks and bounded, verified-config pools.

The task reads existing owner/app credentials only, in memory. Missing or
mismatched secrets stop the operation; it cannot create or rotate credentials.
Human SSO identity, exact private/encrypted/protected RDS target and certificate
are checked through the existing development boundary. Shared administrator
access is used only for server-enforced read-only catalog discovery; all schema
writes use the non-superuser, non-bypass `helivanta` owner. No raw DSN/password is
passed through a command line, environment variable, log or file.

Verified pgx TLS hostname/CA and localhost SSM dial settings reach the database
driver directly. The dedicated pools allow one app connection and two owner
connections, with no system pool. Both reject role administration, RLS bypass or
role memberships; the owner must own this database and public schema, while the
app must lack schema/owner authority. Plans set server-side read-only mode on
both pools, so accidental DDL is denied by PostgreSQL itself.

Apply requires the exact reviewed manifest digest **before cloud access and
again before DDL**. It refuses any existing user table/view in non-system
schemas. The existing session-affine migration runner keeps its advisory lock,
per-migration transactions, append-only ledger and safe concurrent-index path.
The overall task has a five-minute context deadline and bounded connection,
lock and cleanup behavior. Success requires both forced-RLS and directed-write
provenance lints and a final relation-count observation.

## Modes and execution gate

Build/use only the reviewed, checksummed artifact. From `backend/`:

```sh
# No cloud/database access:
aws-dev-schema --manifest-only
# Pinned AWS/credential/catalog discovery, server-enforced read-only:
aws-dev-schema --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem
# Only after explicit approval of this exact schema task and artifact:
aws-dev-schema --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem \
  --apply \
  --expect-manifest 8a46cb72a70038a51b9c55fd2a2d4e6516519afb2118bb7f420cbfd0ab1a5c90
```

Use the documented development SSM forward on local port 16444. Close all pools
and the tunnel afterward. `target.applied=false` in the report means the read-only
target discovery did not rerun database initialization; the separate
`schema.applied` field records this task's outcome. No hosted workflow receives
AWS credentials or invokes apply automatically.

This task deliberately does not grant the publisher access or enable its Lambda,
queues/DLQs, other workers, HTTP services, frontend, Cognito, feature flags or
public origins. Publisher activation must separately grant only its reviewed
outbox permissions and pass transport/consumer/recovery acceptance. Existing
canonical grants to the inactive `helivanta_system`/worker roles do not enable
their logins. GKE retirement still requires the complete AWS replacement and
verified recoverable retained backup.

## Failure and recovery

There is no automatic database reset, destructive rollback, migration-ledger
deletion or adoption of existing data. A failed statement rolls back its own
transaction; earlier committed migrations remain. Concurrent-index failure can
also leave its documented intermediate state. A lint or connection failure after
DDL is **not** a completed task, even if some/all schemas exist.

Stop, retain the database/ledger, capture safe metadata and prepare a separately
reviewed forward repair. The initial-empty guard intentionally refuses blindly
replaying this initial command against partial or already migrated state. Never
restore/reset the shared physical RDS or another product to repair this schema.

## Evidence before approval

Local PostgreSQL 17.9 applies all 408 migrations through the real bounded pools,
then passes both lints. Negative tests demonstrate wrong-digest refusal before
SQL, server-enforced read-only DDL refusal with zero remaining relations,
inherited system-role rejection, repeat-initialization refusal and the preserved
canonical dependency order. Full affected race suites passed:
`internal/awsdevdb` 19.308s, `internal/awsschema` 4.599s and `pkg/tenantdb` 42.120s.
Vet and affected lint passed with zero issues. Architecture privilege/GORM guards
(2.881s) and contract inventory parity passed without expanding an allowlist.

Real AWS read-only plan on the initialized target reports the same 408/digest,
one database/twelve roles, zero foreign PUBLIC CONNECT grants and zero user
relations. Verified owner inspection found trusted `btree_gist` 1.7 and `pg_trgm`
1.6 available, permitted by the managed extension allowlist, with owner database
CREATE authority. Neither extension was installed by that inspection. Managed
schema execution, lints and application acceptance remain pending named approval.
