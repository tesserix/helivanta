# Fresh shared-development database task

**Approved and initialized on 9 December 2026.** The initially empty logical
database subsequently received all 408 separately approved canonical migrations;
see [the schema execution record](../schema/README.md). Runtime remains pending.
The owner selected
fresh dev with retained encrypted backup. No patient/staff records were copied,
and no GKE, CNPG, backup, DNS, shared VPC or physical RDS resource was changed.
Do not rerun initialization to reset this database: existing names are rejected.

Apply automatically runs the rollback-only capability probe before any credential
creation or initialization; it cannot skip a failed probe. The separate probe-only
mode is available for inspection under the same named action approval.

The executable source is
[`cmd/aws-dev-database`](../../../../backend/cmd/aws-dev-database/main.go), with
the exact SQL/phase implementation in
[`internal/awsdevdb/bootstrap.go`](../../../../backend/internal/awsdevdb/bootstrap.go)
and AWS/credential guards in
[`cloud.go`](../../../../backend/internal/awsdevdb/cloud.go).
The owning repository is `tesserix/helivanta`; no Terraform or GitOps reconciler
currently owns these new logical roles or product secret names. The versioned
bootstrap owns initialization and tags secret metadata accordingly. Future
Terraform adoption must import the existing metadata without secret values or
credential replacement; do not create a second owner for these names.

## Approval scope and phases

Approve the exact reviewed revision/artifact for the following **development-only**
actions, in order. First run the managed role probe and stop if it fails. The
probe creates one random non-login BYPASSRLS role inside a transaction, always
rolls it back and verifies the role is absent. It changes no persistent roles,
database, tables or credentials. Managed-RDS compatibility is not yet proven by
the local PostgreSQL test.

Only after that proof, initialize one empty logical database
`helivanta_development` on `development-shared-postgres`, immutable resource
`db-3JVMXNZ43HN2PRVLUOVJWQSAQU`, account `737498657979`, region `ap-south-1`,
VPC `vpc-0bdd0f13b1cb22fdd`. The task pins the exact human SSO development
administrator role, available PostgreSQL 17.9 target, ARN, private endpoint,
encryption and deletion protection. It does not resize/replace RDS or edit any
existing product grants. Discovery and apply both refuse existing Helivanta
databases or reserved roles; apply also refuses another product's PUBLIC CONNECT.

Initialization creates these exact roles, all `NOSUPERUSER NOCREATEDB
NOCREATEROLE NOREPLICATION NOINHERIT`:

| Role | Login | RLS bypass | Connection limit |
| --- | --- | --- | --- |
| `helivanta` | yes, migration owner | no | 2 |
| `hms_app` | yes, future request runtime | no | 2 |
| `helivanta_outbox_dispatcher` | yes, future publisher | yes | 1 |
| `helivanta_system` | **no** | yes | 1, inactive |
| `helivanta_privacy_worker` | **no** | no | 1, inactive |
| `helivanta_emergency_worker` | **no** | no | 1, inactive |
| `helivanta_document_worker` | **no** | no | 1, inactive |
| `helivanta_practitioner_evidence_worker` | **no** | no | 1, inactive |
| `helivanta_supply_evidence_worker` | **no** | no | 1, inactive |
| `helivanta_pharmacy_evidence_worker` | **no** | no | 1, inactive |
| `helivanta_drug_stager` | **no** | no | 1, inactive |
| `helivanta_drug_approver` | **no** | no | 1, inactive |

The active product login limits sum to five, below the product's eight-connection
budget. Unused workers have no password/login and must not be activated until
their exact grants and a combined worker concurrency allocation are reviewed.
The database itself has `CONNECTION LIMIT 8` to cap the combined product budget.
The bootstrap uses one shared-administrator connection and at most one owner
connection, not an unbounded connection pool. Runtime deployments must also
respect these limits; the role caps do not replace deployment pool/concurrency
acceptance.

Three independent 256-bit credentials are created only in these Secrets Manager
objects, tagged `Product=helivanta`, `Environment=development` and
`ManagedBy=helivanta-development-bootstrap`:

- `helivanta/development/database-owner`
- `helivanta/development/database-app`
- `helivanta/development/outbox`

Each encrypted secret contains the pinned endpoint, port 5432, logical database,
exact username and generated password. AWS-managed Secrets Manager encryption is
used; there is no new custom KMS key or compute/network resource. Three separate
secret storage charges are intentional so a request runtime can never retrieve
the schema-owner or publisher credential. No credential is printed, passed on
the command line, stored in an environment variable or committed. PostgreSQL
receives SCRAM verifiers derived by pinned `xdg-go/scram`, not plaintext password
DDL. Provider/SQL error bodies are not returned by the task. Existing managed
credentials are reused without rotation only if their tags, ARN/account/name,
AWSCURRENT version and embedded target/role match exactly; unknown credentials
are never adopted or overwritten.

The role transaction commits first. The empty database is then created from
`template0` with `ALLOW_CONNECTIONS false`. Before enabling connections, a short
owner-scoped transaction revokes all PUBLIC database privileges and grants
CONNECT only to the named product roles. Public schema privileges are revoked;
named roles receive USAGE, while the non-bypass `helivanta` role owns the database
and schema. Canonical owner defaults grant app DML/sequence access for subsequent
reviewed module migrations; protected module migrations retain their own revokes.
Temporary administrator membership in the owner role is removed on exit.

This initialization **does not apply module schemas**, grant the publisher table
access, enable a worker, expose an HTTP runtime or change release flags. The next
schema and publisher activation tasks must apply the canonical registry, run
RLS/directed-provenance lints, grant publisher SELECT/UPDATE on the committed
outbox only, verify both directions
of actual cross-product denial and respect bounded migration pools. Do not boot
an incomplete app against the empty database.

## Inspection and approved execution

The native operator binary and Linux CI ZIP are separately hashed artifacts of
the reviewed source revision. The ZIP includes the CLI, official regional RDS
CA and `SOURCE_REVISION.txt`; verify its checksum and exact revision before use.
It does not run automatically or receive cloud credentials in CI. The default
mode is catalog discovery, with `default_transaction_read_only=on`.

Start the approved development SSM remote-host forward from NAT instance
`i-08f00ced94e55a24f` to the exact RDS endpoint on port 5432, using local port
16444. The task pins RDS's real certificate hostname while dialing only the local
forward. It has no plaintext TLS fallback and verifies the official CA bundle
SHA256 `ca4a9dc14e06c3f84274eff3ffed0e5d4d3463141593e1159eb4a0904df6cd74`.
The tunnel and administrator connection must be closed afterward.

From `backend/`, with the **reviewed, hashed native binary**, the modes are:

```sh
aws-dev-database --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem
# Only after named approval, and stop unless the probe reports success:
aws-dev-database --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem --probe-roles
aws-dev-database --rds-ca ../infra/aws/certs/rds-ap-south-1-bundle.pem --apply
```

The safe report records account, immutable target, proposed role/connection
counts, collision/PUBLIC-CONNECT counts, probe success and whether initialization
was applied. It contains no credentials, role hashes or business data.

## Partial failure and recovery

There is no automatic destructive rollback, database adoption or password reset.
If credential creation is uncertain, stop; no SQL is applied until all three
credentials are available. Stable managed credentials can be reused on a later
approved attempt while the SQL target remains fresh. Role-transaction failure
can leave an uncertain commit; inspect metadata and do not replay blindly.

CREATE DATABASE cannot share the role transaction. Failure after role creation
retains named roles; failure after database creation retains the new database
(initially with connections disabled until access setup commits). The task stops
and refuses a subsequent reset. Capture its safe phase report and role/DB/secret
metadata and prepare a separately approved forward repair or deletion of only
the newly created empty resources. Never reset shared RDS, another product,
source CNPG or retained backups to recover this task.

## Evidence before approval

Local PostgreSQL 17.9 integration exercises the real SCRAM password (including a
wrong-password refusal), production-named non-bypass owner, FORCE RLS, actual
connection denial in both product directions, preservation of unrelated data,
role-collision/concurrency/repeat refusal, rolled-back role probing, inactive
worker identities and the complete registered migrations with both RLS and
directed-provenance lints. AWS SDK adapter tests cover target replacement,
public/unencrypted/unprotected/wrong-VPC targets, trusted TLS, foreign/unmanaged/
old-version secrets, scoped credential creation and private provider failures.
These are local proofs, not managed-RDS or clinical/application acceptance.

Before approval, real default-mode discovery on 9 December verified the pinned AWS target
over TLS: zero existing Helivanta databases, zero reserved roles, zero foreign
product PUBLIC CONNECT grants, and `applied=false`.

## Approved execution record

The owner explicitly approved the probe and fresh database initialization for
source `10bb55fc1fc005f0986615cea646614b44071379`. The native Darwin ARM64
operator artifact had clean VCS metadata at that exact revision and SHA256
`776b94e07bcc30e6ef2d42c8525cf153903a5c9595e79a16af01c7cf778eba81`.
Its standalone managed-RDS role probe passed and verified rollback. Approved
apply reran that guard and returned `applied=true` on the exact shared resource.

Read-only live verification confirmed database/schema owner `helivanta`, twelve
roles, nine inactive worker logins, active role connection limits totaling five,
database limit eight, no residual temporary memberships and successful verified
TLS authentication with all three product credentials. The app credential
received actual permission denials from all three foreign product databases;
their CONNECT ACLs also deny it. Other non-administrative product login roles
have no CONNECT grant to Helivanta. No foreign credential or business record was
read. At this initialization checkpoint, public business-table count was zero;
schema acceptance was established later by the separately approved schema task.

The SSM tunnel and verification connections were closed. Protected evidence is
under `~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-database/`:
`before-approved-initialization.json`, `approved-role-probe.safe.log`,
`approved-initialization.safe.log`, and `after-approved-initialization.json`.
These safe reports contain no credentials. Hosted
[database tests/package](https://github.com/tesserix/helivanta/actions/runs/48201184060)
and [application regressions](https://github.com/tesserix/helivanta/actions/runs/48201183732)
passed at the exact source revision. This completes only the approved empty
database/role/credential initialization. The later schema continuation is recorded
separately; runtime and full AWS acceptance remain required before GKE retirement.
