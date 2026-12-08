# Helivanta AWS migration runbook

Status on 2026-12-09: the legacy Helivanta data/platform stack is retired, with
recovery assets retained. The owner requested a fresh application on the shared
dev VPC/RDS. Helivanta's isolated client group and eight-connection budget are
applied; the application and `https://dev.helivanta.app` remain pending. See the
[current continuation](handoffs/2026-12-08-aws-development-continuation.md).

- [Design and full component/replacement inventory](superpowers/specs/2026-12-08-aws-development-migration.md)
- [Ordered implementation and acceptance plan](superpowers/plans/2026-12-08-aws-development-migration.md)
- [Terraform stack instructions](../infra/aws/README.md)
- [Shared migration playbook](https://github.com/tesserix/aws-foundation/tree/main/docs/migration)

## Shared dev RDS decision — supersedes dedicated-instance target

All dev products will share one RDS instance, with separate logical databases,
roles and credentials. The [shared RDS decision and consolidation plan](aws-shared-development-rds.md)
records central ownership, access and teardown boundaries. The current target is
`development-shared-postgres` (`db-3JVMXNZ43HN2PRVLUOVJWQSAQU`) in VPC
`vpc-0bdd0f13b1cb22fdd`. Mark8ly and Roamie use it; both legacy RDS instances
are deleted. The original deployment records below are historical. Do not
recreate a dedicated Helivanta database instance for the new dev application.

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
Mumbai gp3 was quoted at USD 0.131/GiB-month: USD 2.62 for the initial 20 GiB.
Compute plus initial storage totals USD 33.28/month, before the additional items
below. The platform has a 100 GiB autoscaling ceiling, backups,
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

Hosted infrastructure validation and the existing image build/scan workflow
passed on the migration branch. No database-role/RLS compatibility, application
behavioral tests, cloud app runtime, DNS delegation, public HTTPS,
alert delivery, data restore or rebuild rehearsal is claimed. In particular,
verify the existing cross-tenant system-role requirements against RDS's managed
Postgres privilege model before wiring any runtime; a private database resource
alone does not prove `tenantdb.OpenWithSystem` compatibility.

## Live deployment record — 2026-12-08

Source branch: `feat/aws-development-migration`, in the isolated worktree
`helivanta-aws-development-20261208`. Functional infrastructure and exact remote
backends were applied from commit `dc0db2c9`. The user authorized committing and
pushing migration work; no PR, merge or production change was performed.

- Bootstrap apply: 8 added, 0 changed, 0 destroyed.
- Platform/data apply: 34 added, 0 changed, 0 destroyed.
- State bucket: `helivanta-development-tfstate-737498657979`; independent keys
  `helivanta/development/bootstrap.tfstate` and
  `helivanta/development/platform.tfstate`. Both state objects were verified as
  versioned SSE-KMS objects. The protected pre-move bootstrap backup is at
  `~/.local/state/helivanta-aws/2026-12-08-bootstrap/` on the operator workstation.
- RDS: `helivanta-development`, Postgres 17.9, `db.t4g.small`, status `available`,
  private, encrypted, IAM authentication enabled, deletion protection on and
  seven-day automated backups. Its first AWS backup completed; no restore test
  was performed. Parameter group is in sync and `rds.force_ssl` is `1`.
  The AWS-managed master secret is active; its value was not read.
- Private document buckets: `helivanta-development-quarantine-737498657979`,
  `helivanta-development-released-737498657979` and
  `helivanta-development-exports-737498657979`. Each has versioning, SSE-KMS and
  all four public access blocks verified through AWS APIs.
- Image repositories: `helivanta/development/api`, `shell` and `jobs`. AWS verified
  immutable tags, KMS encryption and scan-on-push. No runtime image was published
  to these repositories in this slice.
- Database ingress was verified as TCP 5432 from only the dedicated Helivanta
  runtime security group; no CIDR ingress exists. Shared network resources and
  Mark8ly resources were not changed by either plan.

Hosted evidence: [initial exact-backend validation](https://github.com/tesserix/helivanta/actions/runs/47963316367)
passed all five mocked-provider safety runs with signed provider installation.
The first hosted attempt exposed a missing Linux `h1` package hash; signed
macOS/Linux hashes were added with `terraform providers lock`, then hosted
checks passed. No cache removal or checksum-verification bypass was used.

The first post-apply platform plan exposed metadata drift: AWS reports the
already-enforced `rds.force_ssl=1` with apply method `pending-reboot`; the source
had relied on Terraform's `immediate` default. The source now explicitly matches
AWS's reported apply method. No parameter value was changed and no reboot was
requested. Both post-apply `terraform plan -detailed-exitcode` checks returned
exit code 0 with no changes after the metadata fix.

There are no application schemas, migrated permissions/toggles, Cognito flows,
SNS/SQS adapters, Standard workflows, Lambda app runtimes or dev DNS acceptance
in this deployment. Existing-data versus synthetic QA, monthly runtime budget
and shared-onboarding versus Helivanta-owned identity remain unanswered inputs.
Keep the existing organization/onboarding owner authoritative until that choice
and its contracts are resolved; never mint synthetic successful owner proofs.
