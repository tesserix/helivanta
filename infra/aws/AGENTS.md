# Helivanta AWS development continuity

Use the human SSO profile `tesserix-development`, account `737498657979`, workload
region `ap-south-1`. Verify `aws sts get-caller-identity` before cloud work. Never
commit credentials or print secret values, private state or environment dumps.

All dev products share the foundation VPC `vpc-0bdd0f13b1cb22fdd` and RDS
`development-shared-postgres`, resource `db-3JVMXNZ43HN2PRVLUOVJWQSAQU`.
Mark8ly and Roamie have moved; both legacy RDS instances and the old VPC were
retired. Canonical `/platform/network/*` and `/platform/postgres/*` metadata
identify the new target. Helivanta's client group is `sg-04bd446d22b9175eb`
and its shared connection budget is eight. Verify these live before mutation.
Helivanta keeps its own logical database, roles and credentials for business
data, authorization and feature flags. Do not create a per-product VPC or RDS.

Product runtime teardown must retain shared RDS, state, DNS, network, backup
material and Helivanta's persistent data/storage keys. Use separate product
Terraform states and keep shared ownership in `tesserix/aws-foundation`.

Use AWS replacements for NATS, Temporal and OpenBao, and Helivanta-owned
Postgres authorization/flags. Adapters must preserve owner contracts,
authorization, tenant/resource isolation, audit, retries and recovery. Do not
deploy stub handlers or infer completion from infrastructure tests.

The owner explicitly confirmed Cognito for AWS identity and Helivanta-owned
database feature flags. Do not deploy Zitadel or GrowthBook as AWS dependencies.
The owner explicitly deleted the Helivanta GKE deployment and its GCP backups on
9 December 2026. Do not recreate it. AWS application acceptance is still pending;
its absence is an outage, not evidence of a successful migration.

The dev host is `https://dev.helivanta.app`. Foundation owns its delegated DNS
stack under `products/helivanta/development/dns`. Parent DNS is Cloudflare;
verify actual authenticated access and delegation before claiming the host works.

Read [the migration record](../../docs/aws-migration.md),
[shared RDS decision](../../docs/aws-shared-development-rds.md) and
[continuation evidence](../../docs/handoffs/2026-12-08-aws-development-continuation.md)
before resuming. Development permits local builds, tests, application runs,
databases and containers, plus commit/push and direct deployment to verified dev
targets for fast iteration. Run affected local checks and record the evidence;
follow the root development delivery rule. Named ownership handoff, schema
migration, deletion, rotation and rollback retain their specific approval gates.


## Approved legacy retirement, 8 December 2026

The owner explicitly requested deleting all legacy Helivanta AWS development
resources. Recovery snapshots/state were captured; `development/` now retains
only snapshot decryption/recovery assets. Do not recreate the dedicated RDS,
old network, buckets or ECR repositories. The shared state bucket/key are owned
by `tesserix/aws-foundation` and remain required by other products. The obsolete
product bootstrap configuration was removed; never run product teardown against
that shared backend. This supersedes earlier retain-the-legacy-instance wording.

The owner's subsequent request reactivates a fresh Helivanta application on the
shared target, with its own Lambda runtime and `https://dev.helivanta.app`.
It does not restore dedicated database/network ownership or authorize copying
production patient/staff data. Recovery keys/snapshots remain retained. Complete
real application adapters and acceptance before claiming the host works.
