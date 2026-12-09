# Current continuation, 9 December 2026

The live database now has **411 ledger entries** and 543 relations, including
the separately approved IAM discovery and outbox publication migrations. Release flags remain disabled
at version 1. Cognito MFA is OFF; the same pool/client/Google provider remain,
with a no-drift post-apply plan. The dev TLS certificate is ISSUED. These
completed resources do not establish application availability: the request-only
owner Lambda, owner/session/scoped authorization adapters, workflows/storage,
frontend and public application routing still require completion.

The outbox publication-only grant is approved and applied at clean source
`b361f905`, with independent post-apply read-only inspection. Its
[exact approval scope](../../infra/aws/application/outbox/README.md) grants only
SELECT/UPDATE on the outbox to the already-created dispatcher role. The
completed checkpoint must not be replayed. The
[messaging stack](../../infra/aws/messaging/README.md) is deployed and verified.
The [publication Lambda](../../infra/aws/outbox/README.md) is live as version 1
with concurrency one, without a schedule or consumer compute. Never activate publication before actual consumer and retry/
ledger-horizon acceptance. Cognito handshake provider mode is now explicitly selectable: omit the legacy
Zitadel organization scope while retaining server-bound tenant/state/PKCE/nonce.
AWS request-only bootstrap must use `Provider: OIDCProviderCognito` together with
`authn.NewCognitoVerifier`; the legacy `cmd/api` remains unsuitable for Lambda.
The new mode is tested source, not a deployed application callback. The actual
onboarding source is now verified at main `8b36f08` in isolated worktree
`onboarding-service-helivanta-cognito-20261209` (clean, no code changes yet).
Its signup identity source is still concretely Zitadel-bound and customer
provisioning still consumes Kubernetes claims; those need real AWS owners.
Old task status below is chronological history;
completed migration checkpoints must not be replayed.

---

# Shared AWS development continuation

The owner reconfirmed Cognito identity and product-owned database flags for AWS;
do not provision Zitadel/GrowthBook dependencies in the AWS target. The database
flag provider and audited operator CLI are implemented. The owner approved its
independent metadata-schema task from `e4a955e1`; it applied successfully and
read-only verification passed. There are 409 total migrations (408 application
plus one release metadata migration), 543 relations, and development policy
version 1 with all flags disabled. App writes/journal reads remain forbidden;
roles, connection budgets and other-product isolation are unchanged. See
[the release execution record](../../infra/aws/application/release/README.md).

Latest schema status, 2026-12-09: all 408 canonical migrations are applied and
live forced-RLS/directed-write provenance checks passed. The initial `239826e9`
command stopped at its five-minute deadline after 357 migrations. The owner
separately approved `b51ac589`'s guarded continuation; it completed the remaining
51 after verifying the exact retained checkpoint. Read-only acceptance found 541
user relations, zero invalid indexes, the eight-connection database limit,
unchanged role isolation and all three existing TLS logins working. See
[the schema execution record](../../infra/aws/application/schema/README.md).
No reset/rollback, runtime activation or GKE deletion occurred. Full application
migration and recoverable-backup acceptance remain incomplete.

The owner's latest request is to deploy a fresh Helivanta application to
`https://dev.helivanta.app` after Roamie, sharing the existing development VPC
and RDS with Mark8ly and Roamie. Legacy Helivanta resources remain retired.
The owner explicitly selected **fresh dev with retained backup**. Create an
isolated logical database/schema on shared RDS using synthetic development data;
do not copy production patient/staff records. Retain an encrypted, recoverable
CNPG backup before removing the existing deployment.

The owner subsequently authorized removal of the full Helivanta GKE deployment
**once the full AWS replacement is working**. That condition has not been met.
No GKE workloads, GitOps applications, databases, PVCs or tunnels have been
deleted by this continuation. Capture recoverable state before that retirement
and remove the owning GitOps/Kargo definitions so reconcilers cannot recreate
the product. Shared platform services and other products remain out of scope.

## Applied shared foundation

Foundation source: `tesserix/aws-foundation` commit `c8f54e2097479884c1610b0651b404f173142a97`.
Hosted infrastructure checks passed in run `48065271747`.

- Account/profile: `737498657979` / `tesserix-development`; region `ap-south-1`.
- VPC: `vpc-0bdd0f13b1cb22fdd`.
- RDS: `development-shared-postgres`, immutable resource `db-3JVMXNZ43HN2PRVLUOVJWQSAQU`.
- Endpoint: `development-shared-postgres.cjyq4ycy6k97.ap-south-1.rds.amazonaws.com`.
- Helivanta client group: `sg-04bd446d22b9175eb`.
- Connection allocations: Mark8ly 20, Roamie 8, Helivanta 8.

Parallel and canonical metadata applies succeeded. The plan created one client
group and metadata, updated database ingress and budget metadata, and contained
no deletion/replacement or RDS/VPC lifecycle change. Private saved plans/logs:
`~/.local/state/tesserix-parallel-dev/2026-12-08/shared-client-cleanup/helivanta-reactivation.*`
and `canonical-contract/helivanta-client.*`. Never publish their raw contents.

## Application status

The application migration remains incomplete. The Go Global API streaming
adapter, private SigV4 owner transport and ingress role binding exist. The fresh
application database/schema is applied and verified on shared RDS. No fresh
Helivanta owner Lambda, Cognito pool or public dev edge has been deployed by this
continuation. DNS/TLS and a real browser-to-owner journey remain unverified.

## Restored DNS delegation — 2026-12-09

Foundation commits `f8c417ce13ffc41eea4b1de70b494303361266bf` and
`36254a11b2fd664c2663ef53c23eb2e57eecc03f` reactivate the retained foundation
owner `products/helivanta/development/dns`, using its existing state key and
`/platform/dns/helivanta-development/{zone-id,name-servers}` metadata contract.
The seven-create plan applied with no existing-resource updates/deletions.
Hosted validation passed in run `48165351951`, after adding Linux provider
checksums to the lockfile without changing provider versions.

The new public zone is `Z0780942A3AO3MRO235C`, `dev.helivanta.app`, delegated by
four unproxied NS records in Cloudflare parent zone
`e76d96d83878f5121cd527d34da713d7`:

- `ns-1468.awsdns-55.org`
- `ns-1663.awsdns-15.co.uk`
- `ns-422.awsdns-52.com`
- `ns-836.awsdns-40.net`

AWS/Cloudflare readback, the parent authoritative server and public resolver
`1.1.1.1` agree. The production apex's existing Cloudflare tunnel CNAME is
unchanged. Private recovery evidence is under
`~/.local/state/tesserix-parallel-dev/2026-12-08/helivanta-dns/`, including
`before-cloudflare-zone.json`, `before-reactivation.pull.log` and the reviewed
`reactivation.*` plan/apply files. Never publish their raw contents.

This establishes delegation only: there is no application A/AAAA alias, ACM
certificate or new AWS Helivanta owner runtime behind this domain yet. HTTPS
application acceptance remains pending. The production apex still relies on
GKE; a working fresh dev host alone cannot prove that every current production
entry point, callback, workflow and datastore has been replaced. Keep the GKE
deployment until that replacement and its recoverable-state captures are
verified. The current no-production-data-copy restriction remains in force.

`events.NewSQSHandler` adds a bounded standard-queue consumer adapter with raw
SNS subject attributes, an exact queue/region/consumer binding, partial batch
failure responses, existing atomic inbox/effect handling, directed tenant scope
and required AfterCommit retries. It is source preparation, not a deployed bus.
The event envelope and registered subject/consumer manifest are unchanged.

Local validation on this slice: the first test failed for the missing SQS
constructor, then passed with the adapter. All `pkg/events` tests passed under
`go test -race -count=1 -timeout=5m ./pkg/events` using isolated PostgreSQL/NATS
containers. Focused SQS cases cover post-commit retry, conflicting duplicate,
transaction rollback, partial batch failure, foreign-source/malformed refusal
and directed destination isolation. `go vet ./pkg/events`, `go build ./pkg/events`,
`golangci-lint run ./pkg/events/...`, contract generation/check and workflow
`actionlint` passed. This is not live AWS SQS delivery acceptance.

Deployment must generate one queue/subscription/DLQ per durable consumer, enable
`ReportBatchItemFailures`, cap batch size at ten, set visibility timeout for the
Lambda timeout/retry budget, restrict queue publishing to the exact SNS topic,
and restrict function invocation to its intended operators/runtime. Event
metadata validation cannot authenticate an arbitrary direct Lambda invocation.
Retention/redrive/replay must preserve the inbox ledger's deduplication window;
do not deploy AWS queues whose retention exceeds that ledger's supported window.

## SNS outbox source and backup discovery — 2026-12-09

`events.DispatchSNS` now claims at most twenty committed events with a durable
two-minute lease, releases database locks before publishing, and settles only
after a nonempty SNS acknowledgment and a matching lease. Uncertain outcomes
replay the original business event ID. Attempt ordering prevents a whole poison
batch from starving later work. Publication is restricted to the exact dev topic;
envelope/row identity, tenant, directed destination, UTF-8 and the SNS message
size including its subject attribute are validated before sending. Provider
errors remain private. Migrations `0006_events_publish_leases` and
`0007_events_dispatch_ready_index` are append-only and **not applied live**.

Local validation: `go mod tidy`, `go test -race -count=1 -timeout=5m ./pkg/events`
(39.773s), `go vet ./pkg/events`, `go build ./pkg/events`,
`golangci-lint run ./pkg/events/...` (zero issues), and
`go run ./cmd/contractdocs -check` passed. Tests use isolated PostgreSQL/NATS
containers; SNS calls use a test double. They establish transaction/lease/retry
behavior, not live AWS publication. The earlier missing-implementation and
poison-starvation regressions were observed failing before the fix. Commit
`dc6f919280364d07b5c5d18c57a781c8f3d0dc5a` passed hosted application workflow
`48191117550`, including its Linux ARM64 Global API package.

The subsequent `cmd/outbox-lambda` source adds a scheduled, publication-only
entrypoint. It pins the function alias, EventBridge rule, AWS region/account,
Secrets Manager credential ARN, fresh product DB and shared RDS endpoint. It
fetches AWSCURRENT per valid invocation, verifies PostgreSQL TLS with AWS's
regional CA, and closes its single connection afterward. Event metadata is not
an IAM substitute: a deployed alias must deny other invokers. The independent
`tenantdb.OutboxDispatcher` exposes no HTTP/tenant or migration pool, requires
cross-tenant publication privileges, and rejects DDL, table ownership, role
membership, DELETE, column REFERENCES and access to unrelated user tables.
The existing broad system role deliberately fails its capability probe.

Local source checks passed: full `pkg/tenantdb` and `pkg/events` race suites
(39.231s/37.907s), `cmd/outbox-lambda` race tests (5.534s), focused consumer/
privilege/GORM architecture guards, contract inventory parity, affected vet and
lint (zero issues), and a Linux ARM64 static build. Tests first failed for the
absent entrypoint/pool, then reproduced two privilege-probe gaps (column grants
and a second user schema) before their fixes. A final regression also proved
that SQL `LIKE 'pg_%'` mistakenly excludes user schemas such as `pgx_private`;
the outbox probe now excludes only the literal reserved `pg_` prefix. Its full
tenantdb and Lambda race suites passed again (40.539s/4.039s), with clean vet,
lint and the rebuilt Linux ARM64 binary. Hosted packaging now includes an
independent outbox ZIP with the CA bundle. See its
[deployment contract](../../backend/cmd/outbox-lambda/README.md).
No SNS topic, dispatcher role/secret, schedule, Lambda or migration was applied
live by this source work; live queue delivery and IAM acceptance remain pending.

Read-only GKE discovery found `helivanta/helivanta-postgres` healthy with two
ready instances and continuous archiving enabled. Scheduled backups run every
six hours with 30-day retention under
`gs://tesseracthub-480811-helivanta-backups-prod/cnpg`. The bucket enforces public
access prevention and uniform access, enables versioning and seven-day soft
delete, and uses GCS encryption. No restore rehearsal or fresh final backup has
been performed: recoverability is not yet proven. The five product PVCs use
`economy-rwo-retain`; PVC deletion alone would leave billable disks. Preserve
backup access/keys while removing the approved product disks after acceptance.

The latest readback found scheduled backup
`helivanta-postgres-scheduled-backup-20261209000000` completed at
`2026-12-09T00:00:40Z`. Bucket lifecycle deletes only noncurrent object versions
after seven days; no current-object age deletion rule was returned. CNPG's
separate 30-day retention still applies while it is running. Do not delete the
backup bucket, current retained objects or their required access during product
retirement. A successful scheduled backup remains separate from proven restore.

The same continuation reverified shared RDS 17.9 as available, private,
encrypted and deletion-protected, with the expected immutable ID/VPC. A
TLS-verified read-only SQL catalog query found no Helivanta databases or canonical
roles, without reading business records. Its temporary SSM tunnel was closed.
The complete fresh registry migration/RLS lint also passed locally under
`go test -race -count=1 -timeout=5m ./internal/archtest -run
'^(TestAllMigrationsPassRLSLint|TestAllMigrationsHaveUniqueIDs)$'` (17.931s).
This uses isolated PostgreSQL 16 containers, not live managed PostgreSQL 17;
managed-role/extension/schema and cross-product denial acceptance remain pending.

Still required: deployed SNS dispatcher and event-source mappings,
audited DLQ recovery, authoritative revocation without ephemeral broadcasts,
Postgres authorization/flags, Cognito/onboarding, private S3/KMS and scanning,
seven workflow-family replacements, request-only owner boot and migrations/
workers split, Next.js hosting, DNS/TLS and end-to-end acceptance. Follow the
[component checklist](../deployment/2026-12-08-aws-application-migration.md).

## Fresh database initialization approved and applied — 2026-12-09

[`infra/aws/application/database/README.md`](../../infra/aws/application/database/README.md)
defines the exact named approval scope and recovery phases for
`cmd/aws-dev-database`. Default mode is server-enforced read-only discovery. The
guarded apply automatically requires a successful, rolled-back BYPASSRLS role
probe, then creates three independently scoped Secrets Manager credentials,
twelve product roles (only owner/app/publisher may log in) and one empty logical
database with a hard eight-connection ceiling. Active role limits total five.
It rejects name collisions, repeat resets, unmanaged/foreign/stale credentials,
foreign product PUBLIC CONNECT and widened cloud targets; it never rotates an
existing secret or mutates other products' grants. It creates no physical RDS,
network or compute resource. Application schemas/flags/runtime remain separate.

The initial default-mode run verified the expected SSO identity, account, immutable
RDS/VPC/private endpoint and certificate: zero Helivanta DBs/reserved roles and
zero foreign product PUBLIC CONNECT grants, with `applied=false`. The temporary
SSM tunnel was closed. The owner then explicitly approved the rollback-only
probe and fresh database initialization at source
`10bb55fc1fc005f0986615cea646614b44071379`, native artifact SHA256
`776b94e07bcc30e6ef2d42c8525cf153903a5c9595e79a16af01c7cf778eba81`.
The managed role probe passed with verified cleanup, and approved apply created
the empty database, twelve roles and three product secrets. **Module schemas,
outbox grants, workers, flags and application runtime were not applied.**

Live read-only verification authenticated all three product credentials over
verified RDS TLS, confirmed database/schema ownership, active connection limits
of five and hard DB limit eight, nine inactive worker logins and zero temporary
memberships. Actual app-to-foreign connection attempts were denied by all three
other product DBs, matching their CONNECT ACLs. No other non-admin product role
has a Helivanta CONNECT grant. Public business-table count remains zero; no
production data was copied or foreign business records/credentials read. Libpq
startup errors omit SQLSTATE; the denial evidence pairs exact authenticated
server permission messages with authoritative catalog grants. The tunnel and
all verification connections were closed. Safe before/probe/apply/after reports
are protected under
`~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-database/`.

Local PostgreSQL **17.9** testing now applies the complete canonical registry as
the production-named, non-bypass owner, then passes RLS and directed-provenance
lints. It verifies actual cross-product connection denial in both directions,
FORCE RLS against the owner, real SCRAM password/wrong-password refusal,
foreign-data preservation, no-login workers, role collisions, concurrency and
repeat refusal, and rollback-only role-probe cleanup. The final complete race
suite passed in 16.026s; focused AWS adapter tests passed in 3.041s. Earlier RED
tests reproduced missing initialization, foreign secret account/version
acceptance, foreign PUBLIC CONNECT and the absent database connection ceiling.
Synthetic isolation fixture cleanup preserves the canonical schema lint.

`go vet`, affected `golangci-lint` (zero issues), `actionlint`, documentation links
and Linux AMD64 operator build passed. The SDK's required accept-encoding and
presigned-url patch updates were covered by event, Lambda ingress and selected
Global API race regressions (36.607s/2.515s/3.272s/3.108s); contract inventory
parity passed. Focused hosted database workflow `48201184060` and application
regressions `48201183732` passed at the exact source revision. The database job
packages a non-deploying, checksummed operator ZIP with CA and source revision;
CI did not apply SQL or receive cloud credentials. Feature-branch API/shell image
build/scan checks also passed with production publication/deploy disabled.
Managed role/database initialization is verified; full schema, application,
backup recovery and clinical acceptance remain unproven.

## Initial application-schema preparation history — 2026-12-09

This section records the pre-approval baseline. The successful approved schema
execution and subsequent checkpoint continuation are recorded at the top of this
handoff and in the linked schema execution record.

[`infra/aws/application/schema/README.md`](../../infra/aws/application/schema/README.md)
defines a separate, not-yet-approved initial schema action. `cmd/aws-dev-schema`
uses existing owner/app Secrets Manager credentials only, preserving the pinned
RDS TLS/SSM connection configuration directly through pgx. It creates/rotates no
credentials or roles. Migration pools are app one/owner two, with no system pool;
both identities reject administrative/bypass authority and role memberships, and
the owner must own the logical database/public schema. Plan sessions are enforced
read-only by PostgreSQL, not merely a CLI convention.

The exact ordered manifest has 408 canonical migrations and SHA256
`8a46cb72a70038a51b9c55fd2a2d4e6516519afb2118bb7f420cbfd0ab1a5c90`.
Apply requires that digest before cloud access and DDL, refuses existing user
relations, preserves the existing canonical dependency order and per-migration
recovery, and requires forced-RLS/directed-provenance lints. No publisher grant,
worker activation, identity, flag or runtime deployment is bundled into this task.

Local PostgreSQL 17.9 race testing applies the full manifest through the new
bounded pools, proves read-only DDL refusal without residual relations, inherited
system-role rejection, digest/repeat refusal and successful lints. A failed test
caught an initial lexicographic-order mistake; canonical registration order is
now retained, with duplicate IDs rejected independently. Final affected suites
passed: `internal/awsdevdb` 19.308s, `internal/awsschema` 4.599s and
`pkg/tenantdb` 42.120s, with clean vet/lint. Architecture privilege/GORM guards
passed (2.881s) without allowlist expansion; contract parity passed.

The real read-only schema plan reports the same count/digest, one initialized
database/twelve roles, zero foreign PUBLIC CONNECT and **zero user relations**.
Read-only owner inspection confirms trusted `btree_gist` 1.7 and `pg_trgm` 1.6
available/permitted by RDS, with owner database CREATE authority. Neither
extension nor schema was installed by those observations. Safe plan evidence:
`~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-database/schema-read-only-plan.json`.
The SSM tunnel was closed. The earlier approval covered only empty database
initialization; **do not apply this manifest until its separate named approval**.

Use local controlled synthetic fixtures and focused hosted checks. Keep protected
recovery assets and shared backend state. An ingress allocation or passing test
does not establish application, clinical or human sign-in acceptance.


## Dedicated Cognito and Google provider verified — 2026-12-09

Native Cognito source `388fd95c` created the protected Helivanta development pool,
public PKCE browser client, hosted domain and nine non-secret SSM contracts.
Dedicated Google activation source `3ff8f3f8` then created one Google provider,
updated the browser provider list/enabled contract and deleted nothing. Google
credentials were validated against the owner-supplied file and stored as two
new product-scoped SSM SecureStrings without displaying their contents or
reusing another product's client. Readback and a real authorization redirect to
Google verified the client and exact Cognito callback; no personal sign-in was
performed. See [identity evidence](../../infra/aws/identity/README.md).

The 408 application migrations plus the independent release-policy migration
are already applied. Database flags remain disabled at version 1. Do not replay
initialization or the completed schema continuation. These verified components
do not complete request-only owner runtime, scoped authorization/session/factor
adapters, events/workflows/storage, frontend/edge/DNS or backup recovery. Keep
GKE intact until full AWS application and recovery acceptance is recorded.


## Post-GKE AWS continuation — 2026-12-09

The owner subsequently directed immediate GKE/GCP retirement, explicitly
including backups, superseding the earlier retain condition. GKE runtime and
dedicated namespaces are deleted (tesserix-k8s PRs #1793 and #1795); remaining
GCP storage-access/retention cleanup is recorded separately in that repository.
Do not recreate GKE or claim AWS is working. Read-only AWS inventory still
shows no Helivanta application Lambda and only NS/SOA in the dev zone.

The next source slice adds a one-connection, app-only request pool, explicit
IAM database route authorization and a separately guarded, subject-scoped
account-discovery policy/index task. See the [exact schema approval scope](../../infra/aws/application/authorization/README.md).
The 408 business migrations and disabled database flags remain unchanged.
The new policy migration has NOT been approved/applied on live AWS. It is not
an authorization replacement for governed/resource/clinical checks.

The [edge stack](../../infra/aws/edge/README.md) prepares only the real certificate
and validation CNAME, with no application aliases or placeholder Lambda.
Cognito/onboarding/session/factor adapters, scoped/operating authorization,
files/crypto/scanner, consumers/workflows, request Lambda, frontend/Global API,
application edge routing and full acceptance remain unfinished.
