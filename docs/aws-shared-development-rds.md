# Shared development RDS decision and consolidation

User decision, 2026-12-08: all products in development account `737498657979`
share one RDS Postgres instance to reduce steady-state costs. This supersedes
the dedicated Helivanta instance in the initial AWS migration design.

Current status, 2026-12-09: foundation owns `development-shared-postgres`, resource
`db-3JVMXNZ43HN2PRVLUOVJWQSAQU`, in `vpc-0bdd0f13b1cb22fdd`. Mark8ly and
Roamie are migrated. Both legacy RDS instances and the old VPC were retired.
Helivanta's new client group, `helivanta_development` logical database,
twelve product roles and three scoped Secrets Manager credentials are applied.
The DB enforces eight connections; active role limits total five and nine worker
roles cannot log in. All 408 application migrations are applied; live forced-RLS
and directed-write provenance checks passed. Runtime remains undeployed. See the
[continuation evidence](handoffs/2026-12-08-aws-development-continuation.md).
The older discovery and consolidation sequence below is historical; it is not
an instruction to import, rename or restore either retired database.

## Target ownership and isolation

The AWS foundation owns the shared RDS instance, its persistent network access,
parameter/subnet groups, backup/restore, deletion protection and administrative
credential lifecycle. The active Terraform owner is the independent
`aws-foundation/shared/development/parallel/` stack; `postgres-contract/` publishes
canonical metadata. The older `postgres/` stack retains legacy recovery
references only. Product code must consume the active shared contract.

Each product owns its own logical PostgreSQL database, schema migrations,
runtime/migration roles, scoped credentials and business records. Helivanta
keeps authorization, release flags and other owner tables in its own logical
`helivanta_development` database on the shared instance for the owner's fresh-dev
choice. Sharing a host does not merge data
masters, schemas, permissions or tenant/resource scope.

Use the existing product role names required by canonical migrations only after
checking for cluster-wide name collisions. Do not reuse another product's login,
admin credential or system/BYPASSRLS role. Runtime roles must not be superusers,
DB creators, role administrators or members of other products' roles. Revoke
PUBLIC database CONNECT/TEMP and schema CREATE only after explicit grants for all
existing authorized clients have been inventoried and preserved. Verify actual
cross-database connection denial and table/role restrictions, not merely distinct
connection strings. In-database tenant RLS and hospital/outlet scope still apply.
Do not introduce FDW/dblink or cross-product SQL as a shortcut.

On 9 December, a TLS-verified, read-only catalog query on the exact shared
resource found no `helivanta%` databases and no `hms_owner`, `hms_app`,
`helivanta` or `helivanta_%` roles. It retrieved the shared administrator
credential only in memory through Secrets Manager and a temporary SSM tunnel;
no credentials or business records were printed, copied or changed. The tunnel
was closed afterward. This establishes a fresh-name baseline, not schema or
managed-RDS role acceptance. Prepare the complete role/migration artifact and
verify effective privileges before the separately approved schema application.

Proposed non-secret foundation interface:

- `/platform/postgres/instance-id`
- `/platform/postgres/endpoint`
- `/platform/postgres/port`
- `/platform/postgres/resource-id`
- `/platform/postgres/security-group-id`

On 8 December, read-only AWS discovery found all five parameters published. They
identify `mark8ly-development-dbinstance-ddaaokfm` in Mumbai, resource
`db-INTIDZYQMZQ65HSYHGPVRMOYII`. Parameter availability alone does not establish
foundation state adoption, product database/role setup or application acceptance.
No Helivanta-specific Secrets Manager/SSM application configuration was found in
that discovery. Product application credentials remain
in product-scoped Secrets Manager/SSM paths and are never published in shared
metadata. No application gets the shared master secret. Shared DB ingress is an
explicit list of approved product/migration security groups, not whole-VPC trust.
Replacing Mark8ly's existing VPC-wide ingress requires a current client inventory
and verified replacement grants before removing that rule.

Product teardown removes only its runtime, files and explicitly approved
product-owned data. It cannot destroy the shared instance, keys, shared state,
backups or another product's roles/data. A Helivanta rebuild must reuse the
shared service and must not allocate a replacement dedicated RDS.

## Historical read-only AWS discovery before consolidation

Verified through `tesserix-development` SSO in Mumbai (`ap-south-1`):

| Instance                                  | Resource ID                     | Class          | Engine        | Current owner                      |
| ----------------------------------------- | ------------------------------- | -------------- | ------------- | ---------------------------------- |
| `mark8ly-development-dbinstance-ddaaokfm` | `db-INTIDZYQMZQ65HSYHGPVRMOYII` | `db.t4g.micro` | Postgres 17.9 | Mark8ly SST                        |
| `helivanta-development`                   | `db-WCLJA66UK636ITMBQ23MAFBO5M` | `db.t4g.small` | Postgres 17.9 | Helivanta Terraform platform state |

Both are available, private, encrypted, single-AZ and have 20 GiB gp3 in the same
foundation VPC. Mark8ly currently has one-day backups and deletion protection off;
Helivanta has seven-day backups and deletion protection on. Mark8ly has IAM DB
authentication off; Helivanta has it on. No RDS proxies were returned by discovery.

Mark8ly's inspected source (`infra/aws/sst.config.ts`, commit
`957320adc00f4f6c26f0288ddb2330f59e7d42bb`) describes its marketplace DB and an
OpenFGA database created during an earlier data load. RDS `DBName` reports only
the initial database; it is not an inventory of all actual databases. No SQL
catalog, user data, role grants or activity was queried here, so data presence,
retirement of OpenFGA storage and permission compatibility remain unverified.

The survivor is the existing Mark8ly physical instance. The foundation's newer
[rename and consumer-cutover procedure](https://github.com/tesserix/aws-foundation/blob/main/shared/development/rename.md)
targets identifier `development-dbinstance`, superseding the earlier decision
to keep the old identifier. The physical resource ID, key, credentials and
compute class remain retained. Renaming changes the endpoint and can interrupt
shared dev connections; it requires the named apply and consumer hostname
cutover, with capture/snapshot readiness and client acceptance. Prepared source
and SSM metadata are not evidence that ownership or sharing has changed.
Do not promise that the current micro class can handle every product: measure
memory, connections and combined dev load and review any resize separately.

## Ordered consolidation and approval boundary

1. **Capture current management state and dependencies.** Record the exact SST
   resource URNs and Terraform addresses for the instance, subnet/parameter
   groups, DB security group, secret metadata and any other persistent dependency.
   Export state to a protected location without decrypting/printing secrets.
   Inventory actual databases, owner/runtime grants, active connection sources,
   extension needs and database creation/role capability on managed Postgres.
2. **Prepare a foundation adoption plan.** Keep the existing Mark8ly physical
   resources and credential values. Use explicit imports plus a reviewed SST
   retention/state-release procedure; no `sst remove`, blind state edit or
   RDS replacement. Never run two active owners against the same resource.
   Confirm no RDS create/delete/replace and no accidental password rotation.
   Protect the shared survivor against deletion and agree the shared backup policy.
3. **Publish non-secret metadata and product network grants.** Only after owner
   adoption is approved, publish the interface above and switch Mark8ly to consume
   it. Preserve its existing app and migration credential scopes. Validate its
   current workflows and the exact caller security groups before removing old
   ingress; do not use the shared master as an app fallback.
4. **Prepare Helivanta logical database/roles.** Submit the exact SQL/task,
   immutable artifact, grants and RDS role/RLS compatibility evidence for explicit
   database-migration approval. Verify certificate/hostname validation, current
   product credentials, connection refusal from foreign product roles and bounded
   pool/concurrency use. Do not copy existing data until the dataset/source is
   explicitly selected and approved. No existing instance is assumed empty.
5. **Cut over Helivanta configuration.** Use only its database and roles on the
   shared endpoint. Check startup/migration role separation, tenant isolation,
   permission and feature-toggle reads, dependency failures and recovery. There
   is no Helivanta app deployment to cut over in the current infrastructure slice;
   its AWS application adapters remain pending independently.
6. **Retire only the redundant Helivanta instance.** Obtain named approval for
   deletion of `helivanta-development`. Before deletion, capture a retained manual
   encrypted snapshot, recreate/state metadata and needed key/secret references,
   and record their protected location. Confirm the old instance has no remaining
   client or accepted work and the snapshot/key can support restore. Prepare an
   exact Terraform retirement plan with a unique final-snapshot identifier.
   Deletion guards are changed only for this approved retirement. Inspect the
   plan to preserve S3/ECR/state resources and their keys. Helivanta's current
   storage KMS key is also used by its buckets and ECR, so it must remain retained.
7. **Verify the result and savings.** RDS inventory must show exactly one dev
   product instance after approved retirement. Check both products, isolation,
   backup/restore readiness, connection budgets and Terraform convergence. Record
   actual charges after retirement rather than claiming savings at plan time.

`AGENTS.md` requires specific approval for database migrations, deletion and other
hard-to-recover actions. This architectural decision is not that named execution
approval. No ownership handoff, schema migration, deletion, resize, credential
rotation, shared-secret disclosure or production change was performed here.

The latest foundation read-only verifier returned `released=true`, indicating
SST's managed database resources have been released independently. The
foundation Postgres remote-state object was not present at the subsequent read.
Do not repeat state release or infer that Terraform adoption has already run.
See the [application migration record](deployment/2026-12-08-aws-application-migration.md)
for the protected saved-plan location, hash, exact changes and pending named
execution approval. The foundation runbook records a rolled-back BYPASSRLS
capability probe; Helivanta's actual schema, role grants, foreign-product denial
and tenant RLS still need their own hosted/live acceptance.

## Guard during transition

Helivanta's existing dedicated RDS definition stays managed and deletion-protected
until the approved retirement. A read of the existing instance now binds it to
its verified physical resource ID. A missing instance/read failure, blank ID or
replacement under the same identifier fails planning; this code cannot silently
rebuild a new dedicated instance after it is deleted. The retention-only resource
and guard must be removed in the approved retirement change, alongside the
shared-service consumer wiring. Do not bypass the guard or add another dedicated
RDS to make a new dev deploy succeed.

The guard is not an ownership transfer and does not stop current billing. Two
instances continue running until the approved consolidation finishes. Retiring
the small Helivanta instance would avoid roughly USD 33.28/month of its current
730-hour compute plus initial storage, before retained backups, burst credits,
shared capacity changes and other usage. Product storage/encryption remains.

## Shared failure and recovery

All products share instance failure, maintenance, CPU, memory and connection
capacity. Reserve operational connections, cap pools and worker concurrency by
measured server capacity, monitor per-product use and reject overload predictably.
Sharing an instance does not authorize a restore that rolls back other products.
Document and test per-product recovery; an instance-wide restore impacts every
product. Any temporary restore instance or destructive reset needs its own named
approval and cost/recovery record. Do not claim cross-product isolation, restore
readiness or shared capacity acceptance from mocked Terraform tests.

## Validation for the retention-only guard

The new replacement-ID case first failed with `Missing expected failure`, proving
that the previous configuration had no such guard. With the physical-ID
precondition added, `terraform -chdir=infra/aws/development validate -no-color`
and all five mocked-provider runs passed, including replacement and blank-ID
rejection. These tests establish Terraform planning behavior only, not database
access isolation. No application builds/services or SQL tests ran locally.
