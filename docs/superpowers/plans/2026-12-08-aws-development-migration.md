# AWS development implementation plan

Status: original slice 1 retired; fresh shared-development migration in progress.
Shared client access is applied. Global API Lambda source and SigV4 owner
transport passed hosted checks; the old unapplied runtime Terraform was removed
during retirement. SQS consumer and SNS leased publisher source passed focused
local/hosted checks; the publication-only Lambda is being validated. No app traffic has
moved. See the [current continuation](../../handoffs/2026-12-08-aws-development-continuation.md)
and [application checklist](../../deployment/2026-12-08-aws-application-migration.md).

Design: [AWS development migration](../specs/2026-12-08-aws-development-migration.md).
Operational record: [AWS migration runbook](../../aws-migration.md).

User decisions: AWS-native replacement of Temporal/NATS/OpenBao; Helivanta-owned
Postgres authorization and feature toggles; separate product directory/state and
independent teardown/rebuild. Keep the full app's current owners and release gates.
The owner selected fresh dev with a retained encrypted backup; do not copy
production patient/staff records. GKE retirement remains conditional on complete
AWS application acceptance and proven recovery of the retained backup.

| Slice                          | Implementation                                                                                                                                                                  | Required exit evidence                                                                                                                                | Status                                                                  |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| 0. Inventory and design        | Registry, runtime binaries, frontend routes, workers, shared dependencies, GKE manifests, Mark8ly comparison; record scope/data/budget decisions                                | Sources/revisions and replacement contracts recorded; distinguish generated coverage from runtime acceptance                                          | Drafted; domain journey review continues with each implementation slice |
| 1. Persistent foundation       | Product state bucket, KMS, private RDS, private versioned S3, immutable ECR, security groups; reuse foundation network                                                          | Wrong-account/public-network tests, encryption/recovery assertions, real read-only plan and hosted CI for exact commit                                | Applied: 8 bootstrap + 34 platform resources; private RDS available     |
| 2. Relational authorization    | IAM-owned read/write seams; current membership incarnations and scoped permissions; bounded subject discovery; remove tuple-sync dependence from AWS path                       | Real Postgres authorization and concurrent-revocation parity; cross-tenant/outlet denial; no system/owner DB role in HTTP runtime                     | Pending                                                                 |
| 3. Database release flags      | Desired state, environment separation, command/version history, pilot/deadline scope, bounded snapshot source; operator management path                                         | Server route/page/panel parity, dependency/outage tests, account switching, unauthorized operator writes denied; update flag contract/runbook         | Pending                                                                 |
| 4. Cognito and onboarding      | Preserve Helivanta sessions, factor requirements, password/recovery flows, staff invitation receipts, employer/organization owner proofs; replace Kubernetes workload callbacks | Fresh synthetic tenant and staff sign-in; audience/replay/scope denials; invite/recovery retries; separate dev callbacks and recipient guards         | Pending                                                                 |
| 5. KMS and private S3 adapters | Versioned crypto and opaque storage references; KMS MAC; conditional uploads, exact-version promotion/download; scanner identity                                                | Version mismatch, wrong context, stale signatures, lost write receipt, concurrent upload and unauthorized download denied; canonical generator checks | Pending                                                                 |
| 6. SNS/SQS bus                 | Canonical per-consumer queue subscriptions, envelope parity, transactional inbox/outbox, required AfterCommit retries, DLQ/replay; DB revocation freshness                      | Duplicate/crash/timeout/out-of-order tests for all registered consumers; no false broadcast semantics or cross-tenant receipt                         | Pending                                                                 |
| 7. Workflow engines            | Replace all seven Temporal families with Standard workflows/versioned durable timer commands, restricted activities and auditable retry/reconciliation                          | Owner-state assertions after restart, duplicate start, late signal, deadline move/pause/cancel, terminal failure, version rollover and recovery       | Pending                                                                 |
| 8. Runtime and delivery        | Split HTTP from migrations/system workers; Lambda/OpenNext/Global API, Fargate scanner/one-offs, Scheduler; restricted OIDC CI; logs/alarms                                     | Focused builds, signed immutable images, payload/cookie/client-IP parity, pool/concurrency budgets, dependency failure and alert delivery             | Pending                                                                 |
| 9. Dev DNS and acceptance      | Foundation-owned dev DNS zone, parent delegation, ACM, public edge routes and WAF; dev QA records and reviewed flags                                                            | HTTPS on exact dev host; full released UI journeys through Global API; cross-tenant/scope denial; accepted event/workflow final state                 | Pending                                                                 |
| 10. Rebuild rehearsal          | Capture retained state/snapshots, drain runtime work, destroy only reviewed Helivanta runtime plan, rebuild and reconcile                                                       | Same authority and data after rebuild; no Mark8ly/foundation change; measured recovery record                                                         | Pending, specific teardown approval required                            |

## Shared dev RDS consolidation — required before application wiring

The user's subsequent decision is one dev RDS for all products. The [consolidation
plan](../../aws-shared-development-rds.md) supersedes the dedicated-instance part
of slice 1. The active target is foundation-owned `development-shared-postgres`
in `vpc-0bdd0f13b1cb22fdd`; Mark8ly/Roamie have moved and both legacy RDS
instances are deleted. Helivanta's scoped client and budget are applied. Its
logical DB creation, roles/schema and runtime cutover remain pending. Keep the
shared service and old recovery assets outside product runtime teardown.

## Validation workflow

Write adverse behavior tests before each adapter change and run them against
controlled dependencies in hosted CI. Do not use a mocked bus/database to claim
transactional or authorization acceptance. Local Terraform formatting, schema
validation and `terraform test` with an explicit mock provider exercise only IaC
controls; they do not build/start applications, databases or containers.

Application builds and behavioral suites run in focused GitHub Actions jobs for
an explicitly authorized branch/commit. Preserve the public repository. Commit
and push only with user authorization. Inspect actual logs and required checks;
do not claim a hosted pass from a workflow file or a queued run.

For API/event/schema/migration changes run `go run ./cmd/contractdocs` and its
`-check` in hosted CI, plus the affected canonical generators/checks. Update
owner contracts and consumer expectations in the same slice. Tests must include
unauthorized scope, revoked/stale authority, duplicate commands and unavailable
dependencies. Do not globally activate released or locked capabilities as a
migration shortcut.

## First slice boundaries

The authored Terraform does not provision a public app, Lambda stubs, queue or
state-machine placeholders, database roles/tables, real contacts or patient data.
It does not copy secrets, change DNS, alter production/GKE or deploy Mark8ly.
Those remain explicit work above. No application code changed in slice 1, so no
local application builds or tests are run to simulate application readiness.

The persistent foundation is deliberately protected against accidental deletion.
Runtime has a separate future state so compute can be rebuilt independently.
Full data-stack deletion requires named approval, captured restore state,
reviewed changes to deletion guards and its own Terraform destroy plan.
