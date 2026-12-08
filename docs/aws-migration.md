# Helivanta AWS migration runbook

Status on 2026-12-08: design and first Terraform slice prepared; AWS resources
not applied; `https://dev.helivanta.app` is not deployed by this work.

- [Design and full component/replacement inventory](superpowers/specs/2026-12-08-aws-development-migration.md)
- [Ordered implementation and acceptance plan](superpowers/plans/2026-12-08-aws-development-migration.md)
- [Terraform stack instructions](../infra/aws/README.md)
- [Shared migration playbook](https://github.com/tesserix/aws-foundation/tree/main/docs/migration)

## Account and ownership

Use `tesserix-development` SSO, workload region `ap-south-1`, account
`737498657979`. Always verify before account operations:

```sh
aws sso login --profile tesserix-development
aws sts get-caller-identity --profile tesserix-development
```

The established SSO permission set is `Admin`; it is human access, not an app
runtime grant. Terraform also refuses other account IDs. The shared VPC/NAT and
DNS zones belong to `aws-foundation`. Helivanta gets separate state keys and
product tags; never add it to Mark8ly's state or destroy the foundation network.

## Inventory and differences from the shared patterns

The design inventories all 17 registered modules, runtime binaries, shared
stateful dependencies and seven workflow families. Keep the authoritative full
route/event/consumer/migration inventory in `docs/api/reference/inventory.json`,
regenerated from the registry during the affected hosted checks. Keep domain
owners and canonical JSON/Go/Zod schema relationships intact.

User-selected differences:

1. Product infrastructure uses Terraform rather than Mark8ly's SST.
2. Authorization and feature-toggle state belongs to Helivanta's own Postgres DB.
3. AWS-native messaging/orchestration/cryptography replace NATS/Temporal/OpenBao.
4. Product state, persistent data and runtime have separate teardown boundaries.

Mark8ly's already-implemented adapters cannot be assumed present in Helivanta.
Specifically, Helivanta still starts migrations/workers in `cmd/api`, uses
Zitadel login-client APIs and Kubernetes-bound callbacks, GCS numeric generations,
OpenBao ciphertext/HMAC, OpenFGA client calls and GrowthBook snapshots. Each is
an application migration with source/consumer and failure/recovery tests.

## Data and integrations

No production reads or data copies are authorized by this runbook. The choice
between fresh synthetic QA and a separately approved existing-data copy remains
pending. Start no database migrations until the exact schema/task/revision and
approval are recorded. Do not export runtime secret environments or read master
passwords into notes, logs, plan output or shell arguments.

A future data-copy record must list the source/target, dataset owner, consent and
privacy scope, counts/checksums, encryption compatibility, object-version mapping,
role grants and single-writer boundary. OpenBao ciphertext and stable fingerprints
need a separately validated conversion; a plain SQL restore is insufficient.
Disable live payments and provider registrations, configure all notification
paths with synthetic recipient guards, and prevent dev from registering over
production webhooks.

## DNS and public activation

`dev.helivanta.app` is the intended host (the supplied `dev,helivanta.app` spelling
is interpreted as a comma typo). Add its hosted zone through a separate
`aws-foundation` product directory/state, then publish the returned NS records
in the parent domain's owning DNS configuration. Do not modify the production
apex. Provision certificates using the applicable global-service exception and
verify delegation, certificate state and edge HTTPS before exposing the app.

Forward all business traffic through Global API; keep product APIs private.
Retain shell auth/callback/CSP/emergency-information exceptions. Every runtime
uses exact dev origins, issuer/audience, callback URLs and proxy trust. Browser
sign-in, recovery, cookie flags, account switching, domain errors, CSV/binary
files and native API entry must be tested on the real dev host.

## Cost basis

AWS Price List API queried on 2026-12-08 reports Mumbai single-AZ PostgreSQL
`db.t4g.small` at USD 0.042/hour: USD 30.66 for a 730-hour month, compute only.
The authored platform adds 20 GiB gp3 with a 100 GiB autoscaling ceiling, backups,
KMS, private S3, ECR and CloudWatch. Usage, storage, I/O, excess backup, transfer,
credits and tax are additional. No second VPC/NAT is created. Runtime/Lambda,
Step Functions, queues, scanner, WAF, edge and any shared rate-limit store have
not yet been priced; this is not a complete monthly quote. Budget ceiling is
pending and must be resolved against the actual runtime plan before deployment.

## Acceptance and rebuild record

Record immutable running revision, exact deployed capabilities, fixture tenant
and resource scope, denial evidence, event/workflow final state, failed dependency
behavior and alert receipt. Hosted fixtures or infrastructure success do not
prove onboarding, clinical acceptance or live integration completion.

Before any approved runtime teardown: stop new commands, reconcile uncertain
operations, drain/reconcile outbox and queue work, inventory active executions,
retain DLQs and workflow commands for replay, capture image digests and effective
configuration references. Store captures in the protected product recovery
location and record the location here without secret values. Inspect the runtime
destroy plan for Helivanta-only resources. Do not drop persistent database/files,
keys, audit or Terraform state with the runtime.

A full data reset is a separate named action. First capture encrypted RDS
snapshots, exact S3 version inventories, crypto key references, DB role/schema
and event/workflow recovery evidence. Verify restore access; only then review
and change Terraform deletion guards. Do not remove nonempty buckets with
`force_destroy`, schedule key deletion or destroy shared network resources as a
convenience. Rebuild from reviewed Terraform and immutable artifacts, restore
approved data, reauthorize/reconcile outstanding work and rerun UI/API denial
and completion acceptance before opening the environment.

No teardown, restore, production change or rebuild rehearsal has been executed.

## Validation evidence — first infrastructure slice

Executed locally on 2026-12-08, without application builds or running services:

- `terraform fmt -check -recursive infra/aws` — passed.
- `terraform -chdir=infra/aws/bootstrap init -backend=false -input=false`,
  `validate` and `test -no-color` — passed; two mocked-provider tests.
- `terraform -chdir=infra/aws/development init -backend=false -input=false`,
  `validate` and `test -no-color` — passed; three mocked-provider tests, including
  wrong-account and public-subnet rejection.
- Deliberately changing RDS `storage_encrypted` to `false` made the encryption
  assertion fail. Restored the source and reran the tests successfully.
- `AWS_PROFILE=tesserix-development terraform -chdir=infra/aws/bootstrap plan
-input=false -no-color -out=bootstrap.tfplan` — 8 creates, no changes/deletes.
- An isolated copy of the development configuration, with its uncreated remote
  backend removed for read-only review, was initialized using the installed
  signed/checksummed provider and planned against actual dev network metadata:
  34 creates, no changes/deletes. The copy is not an apply target; deployment
  requires the canonical remote backend and a new saved plan.
- `actionlint .github/workflows/aws-infrastructure.yml`, authored Markdown local
  link checks and Prettier formatting — passed.

No hosted workflow has run for these uncommitted files. No database-role/RLS
compatibility, application tests, cloud runtime, DNS delegation, public HTTPS,
alert delivery, data restore or rebuild rehearsal is claimed. In particular,
verify the existing cross-tenant system-role requirements against RDS's managed
Postgres privilege model before wiring any runtime; a private database resource
alone does not prove `tenantdb.OpenWithSystem` compatibility.
