# Development database release policy

Prepared for the separately named release-schema approval; **not applied**.
The owner explicitly selected Cognito and product-owned database feature flags
for AWS. This task creates the product's availability metadata on the existing
shared RDS; it does not deploy a GrowthBook service or grant clinical authority.

Target: account `737498657979`, `ap-south-1`, shared immutable RDS resource
`db-3JVMXNZ43HN2PRVLUOVJWQSAQU`, database `helivanta_development`.
The accepted application baseline remains 408 canonical migrations, 541 user
relations and sorted-ledger SHA256
`7e546d7cf72c4247f8ec39ed5c96c9dd7319ab44ef466251087ec18bb9c93621`.

## Exact schema scope

One separately owned metadata migration, `0001_release_database_policy`, creates
`public.release_policy_state` and `public.release_policy_changes`, both with forced
RLS, plus receipt/immutability triggers. The exact embedded SQL SHA256 is:

```text
e4e9156a6a992ae1017d9add274fc4f8532782a235b00aefd73f963fca4d8466
```

The development row starts at version 1 with `{"values":{}}`: all capabilities
default off. Its initial receipt is retained. No production environment row,
tenant account, staff record, release activation or copied production configuration
is created. Tables are product-wide operator metadata, not tenant business data;
their two explicit RLS-lint exemptions accompany real forced-RLS and privilege
tests. Application credentials can SELECT only the policy state; they cannot
read the operator journal or mutate either table. The owner/operator has separate
access. No additional database role, login, connection allocation or secret is
created. Runtime uses its app pool, never the operator's owner pool.

The existing verified SSO/account/RDS/TLS and bounded app/owner connection guards
are reused. The operator task checks the exact 408-ID baseline, 541 relations and
zero invalid indexes under the existing session-affine migration advisory lock.
It refuses a partial, completed or changed checkpoint. The migration is atomic;
acceptance requires RLS lint, 543 user relations and an app-readable disabled
version-1 policy. There is no reset, automatic rollback or destructive retry.
Failure retains state for inspection and a separately reviewed forward repair.

Sources:

- [`aws-dev-release`](../../../../backend/cmd/aws-dev-release/main.go): verified development operator/task modes.
- [`database_schema.sql`](../../../../backend/internal/release/database_schema.sql): immutable schema source.
- [`database.go`](../../../../backend/internal/release/database.go): strict documents, reader, operator command and schema digest.
- [`runtime.go`](../../../../backend/internal/release/runtime.go): exclusive runtime-provider selection.

## Reviewable operator modes

Use a clean, checksummed build of the reviewed source, with the existing
development SSM port forward on 16444. From `backend/`:

```sh
# No AWS or database access:
aws-dev-release --manifest-only
# Server-enforced read-only target/catalog inspection:
aws-dev-release --initialize \
  --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem
# Only after the separate named metadata-schema approval:
aws-dev-release --initialize --apply \
  --expect-schema e4e9156a6a992ae1017d9add274fc4f8532782a235b00aefd73f963fca4d8466 \
  --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem
```

Policy changes are separate reviewed operator commands: bounded JSON file,
UUIDv7 command ID, expected version, reason and normalized policy SHA256.
Without `--apply`, the command only inspects the current environment/version.
The actor comes from verified development administrator SSO, not the input file.
The owner transaction locks the environment row, compares its version, appends
the immutable before/after receipt and updates state together. A conflicting
command replay or stale version fails; an identical replay returns the original
receipt, even if later commands advanced the current state. Reports distinguish
the command's version from the current policy version. No browser administration
route or ordinary tenant permission grants this operator capability.

The writer requires an actual database transaction. Database triggers reject
updates without matching receipts, history UPDATE/DELETE/TRUNCATE, and state
DELETE/TRUNCATE. An operator failure rolls back receipt and state together.
Actor/reason fields must not contain patient/staff information or credentials.
Do not edit rows directly, change a schema exemption to hide tenant data, or
activate a locked capability as a migration shortcut.

## AWS runtime

```text
HELIVANTA_RELEASE_PROVIDER=database
HELIVANTA_RELEASE_ENVIRONMENT=development
```

Database mode rejects a simultaneous identity fixture, GrowthBook configuration
or mounted pilot file. Pilot policy comes from the same versioned database
document. Existing GKE/provider wiring remains only for the deployment that has
not yet been retired; it is not an AWS dependency.

The compiled `contracts/release-capabilities.json` remains authoritative for
eligibility, dependencies and route/page/panel mappings. The v1 browser snapshots
and account binding are unchanged. Unknown enabled flags, malformed/nonboolean
documents and invalid pilots fail closed. Inert future disabled keys may coexist
during deployment. Missing keys remain off. Operator writes refuse unsupported
keys and globally locked capabilities. Explicit pilot tenants/deadlines never
override compiled pilot eligibility or independent IAM/resource authority.

Database snapshots refresh during requests after 30 seconds, with bounded,
cancellable refresh serialization and a five-second database budget. Cold starts
need no background loop; database `Run` performs one refresh and exits. Failed or
older-version reads never extend the retained snapshot's one-minute expiry;
expired state denies business availability while baseline security retains its
existing independent checks. Pilot snapshots cannot outlive their deadline.

## Evidence and remaining boundaries

Real PostgreSQL tests cover app write/journal-read refusal, immutable history,
receipt-required updates, atomic failure rollback, exact/conflicting replay,
stale/concurrent versions, environment separation, dependencies, pilot isolation
and expiry, malformed documents, cancelled/unavailable reads, and cold/resumed
request refresh. PostgreSQL 17.9 initialization tests apply the release schema as
the actual non-superuser product owner after all 408 application migrations, then
read the disabled state using the app pool and pass RLS lint.

The architecture guard adds exactly the verified operator CLI and its synthetic
owner-transaction test to the privileged-call allowlist. Request-path code gets
only a fixed app-policy read operation; no new GORM pool opener or system-pool
caller is permitted. CI packages the operator alongside existing tasks without
AWS credentials or automatic apply. No live flag schema, feature activation,
Cognito runtime, public HTTPS application, or GKE retirement is claimed here.

Final affected suites passed: release 5.453s, PostgreSQL 17.9 bootstrap 16.033s,
operator 2.444s; the unchanged application-schema/tenantdb/API suites also passed
(15.830s, 36.444s and 5.836s). Vet and affected lint passed with zero issues.
Privileged-call/GORM/current-authorization/consumer architecture checks passed
(22.948s), as did contract inventory parity, `go mod tidy -diff`, Linux AMD64 and
native operator builds, Actionlint and documentation links. Canonical generation
parity and all 15 release-contract tests passed using the required Node 24
runtime after linking the existing frozen workspace dependencies.

The actual AWS read-only operator plan passed through verified development SSO,
RDS TLS and SSM: the target still has 541 relations, twelve roles, no foreign
PUBLIC CONNECT and no database policy yet (`applied=false`, `policy_version=0`).
The protected report is
`~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-database/release-schema-read-only-plan.json`.
The preview artifact was used only for inspection. All operator database/SSM
sessions were closed; no application credentials or business records were exposed.
