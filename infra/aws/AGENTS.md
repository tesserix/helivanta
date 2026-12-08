# Helivanta AWS development continuity

Use the human SSO profile `tesserix-development`, account `737498657979`, workload
region `ap-south-1`. Verify `aws sts get-caller-identity` before cloud work. Never
commit credentials or print secret values, private state or environment dumps.

All dev products share one foundation-owned RDS instance. Helivanta keeps its
own logical database, roles and credentials for business data, authorization and
feature flags. Do not create a new per-product dev RDS. The existing
`helivanta-development` instance is transitional and remains protected until its
named retirement is approved and recovery captures are verified.

The owner now requires a parallel new foundation VPC and one new shared dev
RDS for Roamie, Mark8ly and Helivanta. Keep the existing Mark8ly stack running
until the replacement is verified; do not retire it during the parallel build.
Its retained RDS resource ID is `db-INTIDZYQMZQ65HSYHGPVRMOYII`, now renamed to
`development-dbinstance`. Existing metadata remains under `/platform/postgres/*`.
Publish the parallel target under a separate namespace so existing consumers
remain on their current VPC/RDS until their reviewed cutover. Shared ownership
and product-specific database/role isolation remain required.

Product runtime teardown must retain shared RDS, state, DNS, network, backup
material and Helivanta's persistent data/storage keys. Use separate product
Terraform states and keep shared ownership in `tesserix/aws-foundation`.

Use AWS replacements for NATS, Temporal and OpenBao, and Helivanta-owned
Postgres authorization/flags. Adapters must preserve owner contracts,
authorization, tenant/resource isolation, audit, retries and recovery. Do not
deploy stub handlers or infer completion from infrastructure tests.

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
