# Initial shared-development application schema

All **408 canonical migrations are applied** to the fresh development database,
and live forced-RLS and directed-write provenance checks passed on 2026-12-09.
The initial five-minute execution stopped after 357 migrations; the separately
approved checkpoint continuation completed the remaining 51 without reset or
replaying committed migrations. The full application migration is still incomplete.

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
schema execution was subsequently approved; its partial outcome follows.

## Initial execution and retained checkpoint — 2026-12-09

Approved source: `239826e9313021b39fd5bbc8105a5ef1a0b7876b`. The clean native
artifact embeds that revision with `vcs.modified=false`; SHA256:
`5589599f902f43769a60319794b278e1a693bb3ba9db2dba179f9028490f6f9c`.
The fresh read-only baseline again reported zero relations and the exact manifest
above. The live command used `--apply --expect-manifest` and exited nonzero at
its five-minute deadline. Its sanitized error retained all committed steps.
No reset, rollback, retry or ledger edit followed.

Subsequent server-enforced read-only owner inspection found 357 ledger entries,
519 user relations, zero invalid indexes and zero other sessions in this database.
The final ledger entry is `0083_workforce_posting_supervisor_choice_index`.
The sorted ID list matches exactly the first 357 canonical migrations; its JSON
SHA256 (compact UTF-8 array, no trailing newline) is:

```text
2cedcf740641359d8e4e8aea8a2b9b8b6c52e9587a991b9da48109c6da275354
```

Protected operator evidence is under
`~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-database/`:
`schema-before-approved-apply.json`, `schema-approved-apply.safe.log` and
`schema-after-timeout-catalog.json`. These contain sanitized task/catalog metadata,
not credentials or business records. The failed command's JSON report is empty;
it is not successful migration evidence. All SSM/database sessions were closed.

All four exact-source hosted checks passed: database `48211196638`, application
`48211196682`, infrastructure `48211196681` and images `48211196583`. The database
operator ZIP source, checksum, official CA and four expected entries
were independently verified; hosted success does not change the partial live state.

## Reviewed forward continuation — approved and applied

The continuation keeps the full 408-migration manifest unchanged and applies only
the remaining **51 canonical migrations**. It cannot initialize/adopt arbitrary
existing databases. The exact retained 357-ID ledger, 519-relation count and zero
invalid indexes are checked on the session holding the migration advisory lock,
before any remaining schema DDL. Any extra/missing/changed ledger ID, relation-count
drift, invalid index or completed checkpoint refuses continuation. Captured IDs
are metadata; the tool does not query patient/staff/business tables.

The existing AWS account/resource, TLS, role authority and bounded-pool guards
remain active. No initial migration is replayed or its timestamp rewritten. The
existing transactional/concurrent-index runner applies only the canonical suffix,
followed by both RLS/provenance lints and the relation-count observation. The
continuation has a fifteen-minute overall deadline for the observed remote
round-trip cost; normal initial runs retain their five-minute deadline.
There is no unbounded retry, destructive rollback or shared-RDS restore path.

The following command executed once after separate named approval of the
reviewed continuation source/artifact. It is an execution record, not a rerun
instruction: the checkpoint no longer matches the completed database.

```sh
aws-dev-schema --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem \
  --apply \
  --expect-manifest 8a46cb72a70038a51b9c55fd2a2d4e6516519afb2118bb7f420cbfd0ab1a5c90 \
  --resume-checkpoint 2cedcf740641359d8e4e8aea8a2b9b8b6c52e9587a991b9da48109c6da275354
```

The checkpoint digest and explicit apply mode are required before cloud access,
then the actual retained ledger is checked under the lock. A second/partial failed
continuation requires fresh inspection and its own reviewed forward recovery;
do not change the captured constants to bypass a refusal. The original initial
command still refuses this nonempty database.

Local PostgreSQL 17.9 recovery tests reproduce this exact prefix and relation
count, finish its suffix and pass both lints, then reject repeat continuation.
Checkpoint drift and invalid-index fixtures refuse remaining DDL; read-only
connections cannot continue migrations. Committed ledger timestamps remain intact.
None of these local checks authorizes live forward repair. Runtime/publisher,
identity, flags, DNS, production-data copying and GKE retirement remain excluded.

Final affected race suites passed with the bounded checkpoint query:
`go test -race -count=1 -timeout=5m ./internal/awsdevdb ./internal/awsschema ./pkg/tenantdb`
(30.659s, 31.179s and 51.144s). Affected vet/lint passed with zero issues, as did
the architecture consumer/privilege/GORM checks (32.945s), contract inventory
parity, `go mod tidy -diff`, Linux AMD64/native builds and Markdown local links.
CLI negative checks rejected incorrect manifest/checkpoint values before cloud
access. Local container tests use Colima with its explicit Docker host and
`TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock`; the initial missing
socket/reaper configuration failed before tests ran and was corrected without
disabling cleanup. An initial row-close lint finding was fixed before final checks.

## Successful live continuation and acceptance — 2026-12-09

The owner approved the forward continuation from clean, pushed source
`b51ac589b1dd01112edebbcbc0b21961c4e8e1c7`. The native artifact embeds that revision
with `vcs.modified=false`; SHA256:
`b93733358b4999b35f2a1af37e9e98f001bd83581467b8c2dc3fed269bbc19ab`.
The development SSO identity, account/region, exact RDS immutable resource, VPC,
private/encrypted/deletion-protected available instance and retained checkpoint
were reverified before the approved command ran. A fresh read-only baseline again
found the exact 357-ID digest, 519 relations, zero invalid indexes and zero other
database sessions. The guarded continuation exited zero; its report records
`schema.applied=true`, all 408 migrations, **541 user relations**,
`rls_verified=true` and `directed_provenance_verified=true`.

Independent server-enforced read-only verification confirmed:

- 408 unique migration ledger entries and zero invalid indexes. The compact,
  sorted full ledger JSON has SHA256
  `7e546d7cf72c4247f8ec39ed5c96c9dd7319ab44ef466251087ec18bb9c93621`.
- The database still enforces eight connections. Twelve product roles remain;
  active login limits total five, nine roles remain unable to log in, and there
  are no product role memberships. Owner/app remain non-superuser/non-bypass
  without role/database creation or replication authority.
- All three existing product credentials authenticate using verified RDS TLS.
  App CONNECT remains denied to all three foreign product databases. No foreign
  credentials or business records were read.
- The inactive publisher retains zero user-table DML grants; schema application
  did not activate it. No other sessions remained in the Helivanta database.

Protected evidence lives beside the earlier captures:
`schema-before-approved-continuation.json`, `schema-approved-continuation.json`,
`schema-approved-continuation.safe.log` (empty: no errors) and
`schema-after-approved-continuation.json`. All operator database/SSM sessions were
closed. No credential rotation, production-data copy, runtime/worker/flag
activation, DNS change, rollback/reset or GKE/CNPG/storage deletion occurred.

All exact-source hosted workflows passed: database `48214415029`, application
`48214415050`, infrastructure `48214414817` and images `48214415150`. This remains
feature-branch validation, not production publication or an operational API/web
deployment. The schema is accepted; application adapters, identity, runtime,
workflow transport/recovery, HTTPS acceptance and retained-backup restore proof
remain required before the full migration and GKE retirement can be completed.
