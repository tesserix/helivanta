# Development database authorization

Status: applied and read back on AWS development; application Lambda wiring
remains pending. The owner explicitly approved this exact policy/index migration.
The existing 408 application migrations and independent release migration remain
unchanged. Runtime account discovery needs the separately reviewed migration
`0001_iam_database_authorization` before deployment.

## Exact approval scope

Target: AWS development account `737498657979`, region `ap-south-1`, shared RDS
`development-shared-postgres` / `db-3JVMXNZ43HN2PRVLUOVJWQSAQU`, logical database
`helivanta_development`. No other product database or shared network changes.

SQL SHA256:
`a9cf190089668e036116390ed05d10413c76ab616a6c7050154ee6473b78426d`.
Expected sorted 409-ID ledger SHA256:
`57b2406f6afe6d8920652b48efc0df024f6bd2ce5e650a6f86450f0bc8df59ca`.
The checkpoint has 543 relations. Success adds exactly one ledger entry (410)
and retains 543 relations.

The [IAM-owned SQL](../../../../backend/internal/modules/iam/database_authorization_schema.sql)
adds one SELECT-only policy on `iam_members`, scoped by the transaction-local
verified subject and granted only to the existing `hms_app` role. It also adds
the `(subject, tenant_id)` discovery index. No roles, logins, memberships, owner
privileges, BYPASSRLS, DML grants, business records or flag changes are created.
FORCE RLS and the existing tenant write policy remain enabled. No data is copied.
The index uses the existing migration lock and bounded lock/statement deadlines
on fresh dev; this is not a production index rollout. There is no automatic down
migration or rollback. Stop and inspect a partial or changed checkpoint.

## Runtime behavior and authority

`iam.NewDatabaseAuthorization` uses current IAM membership IDs, roles and subject
epochs before and after permission resolution. It derives the same declared
role grants from the canonical registry, without remote graph service calls.
Removed or replaced memberships cannot survive through an old binding. The old
graph constructor retains its behavior for callers that still use it.

Pre-tenant discovery accepts only a subject supplied by the verified identity
flow, never a browser tenant/role assertion. It returns at most 100 tenant
candidates and fails on overflow; each candidate is then independently checked
through the tenant-scoped current membership reader. Its subject setting lasts
only for the discovery transaction, and confers no write authority. This is a
trusted server capability: possession of the database credential alone is not
an end-user authentication proof.

The schema checker recognizes only the exact policy name, table, role, SELECT
command and normalized subject predicate. A missing/broadened predicate, public
role, write command or other additional permissive policy fails validation.
No table is exempted from RLS checking. One synthetic IAM test-file exception
allows owner-only policy mutation to prove those adverse cases; no production
request caller is added to an owner or cross-tenant allowlist.

`tenantdb.OpenRequestConfig` retains a caller's verified pgx TLS/dial settings,
uses one connection (30-second idle expiry, two-minute lifetime) and rejects
owner, BYPASSRLS, superuser, replication, role/database/schema administration,
role memberships and owned user tables. It exposes neither owner nor system
pools. Connection errors remain static and credential-free. Existing worker
pool construction is unchanged.

Route permission is still only one admission condition. Current hospital,
department, outlet, governed assignment, professional, object and consent
checks remain separate; no clinical or management template is broadened.
This follows [the access model](../../../../docs/domain/organization/access-model.md)
and [ORG-AU authority rules](../../../../docs/domain/organization/authority-and-roles.md),
including ORG-AU-02, ORG-AU-04 and ORG-AU-09. No open ORG decision is resolved.
Existing 403/404/503 contracts remain unchanged; no HTTP routes or wire models
are added. Scoped assignment/operating adapters and Cognito owner/session/factor
integration remain required before full AWS runtime acceptance.

## Operator and approval gate

The task binds the exact frozen schema and release sources, verified development
SSO/account/region, immutable RDS resource, pinned CA/hostname and existing
product secrets. Its default mode uses server-enforced read-only sessions.
It never creates credentials or resets an existing schema. Mutation requires the
separate named approval and exact SQL digest; the checkpoint is rechecked under
the session-affine schema lock. Run only the clean reviewed artifact:

```sh
aws-dev-authorization --manifest-only
aws-dev-authorization --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem
# Only after explicit approval of the named policy/index migration:
aws-dev-authorization --apply \
  --expect-schema a9cf190089668e036116390ed05d10413c76ab616a6c7050154ee6473b78426d \
  --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem
```

Local race-enabled suites passed: tenantdb, AWS PostgreSQL 17.9 bootstrap,
schema operator/guards, authorization CLI, direct database IAM and existing
current-authorization tests. They cover isolation, immediate role removal,
context cancellation, scoped read-only discovery, transaction scope cleanup,
all four policy-broadening mutations, incorrect approval and completed-checkpoint
replay refusal. Vet and affected lint passed (zero issues). Hosted checks and a
real read-only target plan are recorded separately; none of this establishes a
working browser sign-in, product runtime or public application.


## Approved live execution

Applied with clean-source native artifact `1670e7ab` (same reviewed Go/SQL as
`f80e1377`, explicit VCS revision and modified=false). Native artifact SHA256 and
safe before/apply/after reports are retained in the private `helivanta-authority`
evidence directory. The real default read-only inspection matched 409 entries
and 543 relations before the owner's separate approval. Apply then verified
410 entries, FORCE RLS, the exact policy and valid subject/tenant index; a fresh
read-only inspection also passed. The old initializer and this completed
checkpoint must not be replayed. All database and SSM sessions are closed after
inspection. No application/HTTP readiness is inferred from this execution.
