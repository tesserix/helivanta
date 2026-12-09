# Helivanta AWS development migration

Status: legacy persistent infrastructure retired; shared client allocation applied.
Application migration and dev-domain deployment remain pending. Current target:
[continuation](../../handoffs/2026-12-08-aws-development-continuation.md).

## Requested outcome and decisions

Run Helivanta at `https://dev.helivanta.app` in development account `737498657979`,
with Terraform-owned, independently rebuildable infrastructure. Use Mark8ly's AWS
migration as a reference. The user explicitly selected AWS replacements for
Temporal, NATS and OpenBao, and Helivanta's own Postgres database for authorization
and feature toggles. Preserve the healthcare domain behavior and release gates.
Cognito is the owner-selected replacement for Zitadel, following Mark8ly; its detailed
account, recovery, session and staff-onboarding compatibility must be demonstrated.
The owner subsequently removed MFA from AWS development: use simple Cognito/Google
sign-in, without TOTP or passkey setup. This supersedes earlier development MFA
or native-factor parity requirements. Keep tenant/resource authority and signed
session/revocation checks; never fabricate a factor proof or alter production
assurance rules through this development override.

All workload and protected data stays in `ap-south-1`. Identity Center is in
`us-east-1`. Public edge certificates and CloudFront are global-service exceptions;
do not put clinical attachments behind CloudFront. Do not infer production
migration, production data access, release activation or clinical approval from
this development request. Until the data-source question is answered, no existing
data is copied and no database migrations are executed.

### Shared development database update

The user's later 2026-12-08 decision supersedes this document's original dedicated
RDS topology: all dev products share one foundation-owned RDS instance, with a
separate Helivanta logical database and scoped roles. The [shared RDS decision](../../aws-shared-development-rds.md)
is authoritative for client isolation, product teardown and approval. The active
shared instance is `development-shared-postgres` in `vpc-0bdd0f13b1cb22fdd`.
Both legacy instances are retired; their recovery material is retained. No new
dedicated dev instance may be created.

## Evidence and review limits

Inspected on 2026-12-08:

- Helivanta checkout `64f07008`, registry in `backend/internal/bootstrap/modules.go`,
  entrypoints under `backend/cmd/`, API startup, Global API configuration, document
  storage, transit cryptography, authorization model/client and release provider.
- Existing generated [runtime inventory](../../api/reference/inventory.json): 17
  modules, 1,273 module route entries, 173 publish declarations, 75 consumer
  declarations, one broadcast subject and 389 module migration declarations.
  These are declaration counts, not unique subjects, released endpoints or live
  workflows. Eight platform migration declarations are listed separately.
- One Next.js shell (95 `page.tsx` files in this checkout), shared API/UI/config
  packages and AmbulanceConnect Expo application. UI routes use Global API;
  route segments are not independently deployable services.
- `Dockerfile.api`, `Dockerfile.shell`, CI, release and image workflows, plus local
  `tesserix-k8s` Helm/Argo manifests as historical deployment evidence. These local
  manifests have not been reconciled with a running GKE cluster in this task.
- `aws-foundation` commit `8a74b247a97065961e85c22f71a9de38d75b7daf`:
  all migration docs, account/network resources, human identity configuration and
  region guardrails. The older management-profile instructions differ from the
  current direct SSO assignments; use verified current identity.
- `mark8ly` commit `957320adc00f4f6c26f0288ddb2330f59e7d42bb`: AWS README,
  SST configuration, Lambda/Fargate split, SSM access, private media, Cognito and
  Postgres authorization transition. Mark8ly uses SST, not Terraform, for product
  resources. Its auth and media adapters are not present in Helivanta.
- Read-only AWS discovery verified the development principal and shared VPC
  `vpc-00fc458c02b82ce74` (`10.20.0.0/16`), two foundation private subnets and the
  `/platform/network/*` SSM metadata. Initial discovery found no Helivanta Route 53
  zone or state bucket. The first slice subsequently created the product state
  bucket; DNS remains pending. See the live migration record.

This is a complete module/dependency inventory and targeted migration design,
not a line-by-line review of every frontend component, every issue or every
clinical journey. Regenerate contract evidence in hosted validation before any
application-contract claim; the checked-in inventory may lag subsequent changes.

## Ownership and deployment boundary

`helivanta/infra/aws/` owns only Helivanta resources. Never put its resources in
Mark8ly's SST state or import shared foundation resources into product state.
`aws-foundation` retains the VPC, NAT, S3 endpoint, org guardrails and delegated
public DNS zones. Read the VPC/subnet IDs through published SSM metadata.

Keep three Terraform states:

| Stack                                  | State                                                                                          | Teardown behavior                                                                     |
| -------------------------------------- | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| Product state bootstrap                | `helivanta/development/bootstrap.tfstate`, migrated into its own bucket after initial creation | Retained; separate recovery action                                                    |
| Development platform/data              | `helivanta/development/platform.tfstate`                                                       | Retain database, keys and document versions unless an exact data teardown is approved |
| Development runtime (subsequent slice) | `helivanta/development/runtime.tfstate`                                                        | Rebuild compute, queues and orchestrators after draining/reconciling accepted work    |

Bootstrap uses a short-lived local state only for the first state-bucket creation;
migrate it to the encrypted S3 backend immediately. Never commit a state or plan
file. The first infrastructure slice creates persistent prerequisites only; it
contains no placeholder Lambda handlers or synthetic successful business APIs.

## Target flow

```mermaid
flowchart TD
  Browser[Browser on dev.helivanta.app] --> Edge[CloudFront and WAF]
  Mobile[AmbulanceConnect] --> Edge
  Edge --> Web[Next.js OpenNext Lambda]
  Edge --> Gateway[Global API Lambda with approved AWS ingress]
  Gateway --> API[Private owner API Lambda]
  API --> DB[(Shared dev RDS: Helivanta database)]
  API --> Identity[Cognito identity]
  API --> Files[Private S3 quarantine and released versions]
  API --> KMS[KMS encryption and MAC]
  DB --> Dispatcher[Bounded outbox dispatcher]
  Dispatcher --> SNS[SNS topics]
  SNS --> Queues[SQS per durable consumer and DLQ]
  Queues --> Consumers[Consumer Lambda or bounded Fargate task]
  Consumers --> DB
  Consumers --> Steps[Step Functions Standard]
  Steps --> Activities[Owner activities and file scanner]
  Activities --> DB
  Activities --> Files
```

This is a target, not an implemented topology. Choose the AWS ingress integration
only after cookie/header, payload, streaming, trusted-client-IP and private
upstream tests. Global API currently supports HTTPS or declared Istio upstreams;
it has no SigV4 client. A bare IAM function URL cannot be substituted for its
existing upstream URL. Add signing at that transport seam and exercise both
`lambda:InvokeFunctionUrl` and `lambda:InvokeFunction`, or use an approved private
HTTPS ingress. The shell's build-time `API_URL` must point at Global API.
No public direct product URL and no `HELIVANTA_ENV=dev` bypass for deployed AWS.
Use explicit development session issuer, origin, callback and WebAuthn RP scope;
production cookies, signing keys and identity subjects are never dev fixtures.
RDS clients must verify the server certificate and hostname using the RDS CA
(`sslmode=verify-full` or equivalent); test wrong-host/untrusted-CA denial and
IAM-auth credential refresh before enabling a runtime connection.

## Component and data-owner coverage

All existing business tables remain in Helivanta's dedicated logical Postgres database on the shared dev RDS,
with module ownership, forced RLS and narrower resource checks unchanged. These
counts are from the generated inventory referenced above.

| Owner         | Route entries | Publish declarations | Consumers | Migrations |
| ------------- | ------------: | -------------------: | --------: | ---------: |
| iam           |           103 |                   12 |         9 |         66 |
| reference     |             3 |                    2 |         2 |          3 |
| emergency     |            54 |                    7 |         2 |          7 |
| drugmaster    |             5 |                    4 |         0 |          6 |
| practitioner  |            68 |                    8 |         1 |         16 |
| medicore      |            35 |                   10 |         2 |          9 |
| mediconnect   |            17 |                    5 |         1 |          7 |
| privacy       |            13 |                    1 |         1 |          2 |
| pharmacy      |           307 |                   26 |        15 |         82 |
| payments      |             2 |                    5 |         4 |          2 |
| billing       |            70 |                    7 |        12 |         16 |
| supply        |           125 |                   21 |         9 |         21 |
| lab           |             3 |                    1 |         1 |          3 |
| patientmaster |            50 |                    9 |         5 |         15 |
| workforce     |           398 |                   50 |         8 |        126 |
| workspace     |            11 |                    1 |         0 |          3 |
| organization  |             9 |                    4 |         3 |          5 |

| Runtime component                                                | Existing responsibility                                                                                           | AWS target and acceptance                                                                                                              |
| ---------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `cmd/api`                                                        | Owner HTTP APIs, boot migrations/RLS lint, consumers, broadcasts, outbox, payment/identity reconcilers, retention | Split request serving from continuous/scheduled work before Lambda; app role never gains migration/system privileges                   |
| `cmd/global-api`                                                 | Explicit owner routing and transport boundary                                                                     | Separate gateway runtime; preserve same-origin paths, binary responses, cookies and fail-closed routing                                |
| Next.js shell/shared packages                                    | Protected pages, login/callbacks, dashboard capabilities, documentation, scoped client state                      | OpenNext on Lambda and private asset bucket; hosted build and browser tests for all affected route families                            |
| AmbulanceConnect                                                 | Native caller/access UI                                                                                           | Same Global API boundary; dev-specific API/deep-link configuration; no live dispatch acceptance inferred                               |
| `document-worker`                                                | Workforce private evidence and scan/release                                                                       | Step Functions and owner activity runtime; preserve scan receipt and exact version provenance                                          |
| `supply-evidence-worker`                                         | Supplier evidence                                                                                                 | Separate owner activity identity and scoped DB role                                                                                    |
| `pharmacy-evidence-worker`                                       | Licence and prescription image evidence                                                                           | Separate owner activities and owner-specific authorization                                                                             |
| `practitioner-evidence-worker`                                   | Professional evidence                                                                                             | Preserve currently unreleased classification and reviewer gates                                                                        |
| `emergency-worker`                                               | Dispatch and receiving waits/expiry                                                                               | Standard workflows with durable, versioned notification bridge; no clinical/dispatch action inferred from AWS task success             |
| `privacy-worker`                                                 | Acknowledgement/resolution deadlines                                                                              | Standard workflows or versioned Scheduler commands with owner DB-time revalidation and replay identity                                 |
| `migrate`                                                        | Canonical module/platform schema changes and lints                                                                | One-off restricted Fargate task from the same reviewed artifact as API; explicit migration approval                                    |
| `emergency-retention`                                            | Restricted retention command                                                                                      | EventBridge Scheduler to restricted task; preserve legal holds and deletion audit                                                      |
| `drugmaster-release`, `pharmacy-schedule-review`                 | Operator-approved catalogue/schedule work                                                                         | Explicit operator tasks; migration does not confer approval authority                                                                  |
| `bootstrap`, `manual-person-source`, `session-key`, `tallycheck` | Operator setup/import/signing/validation tools                                                                    | Restricted one-off use; never package key minting as an HTTP API                                                                       |
| NATS JetStream                                                   | Transactional outbox dispatch, durable consumers, cache broadcasts                                                | SNS/SQS adapters with inbox transaction and AfterCommit retry parity; authoritative revocation replaces lost broadcast dependence      |
| Temporal                                                         | Durable activities, human/state waits and timers                                                                  | Per-workflow Standard state machines; preserve retries, cancellation, duplicate recovery and bounded execution history                 |
| OpenFGA                                                          | Permission/role and scoped-assignment graph                                                                       | IAM-owned relational authorization in Helivanta Postgres; no separate graph service or duplicated role master                          |
| GrowthBook                                                       | Desired release values and bounded snapshots                                                                      | Helivanta-owned DB flags and immutable change history; canonical compiled eligibility remains authoritative                            |
| OpenBao Transit                                                  | Derived-context encryption and stable HMAC fingerprints                                                           | KMS encryption context plus dedicated KMS HMAC keys; new versioned formats and approved data conversion                                |
| OpenBao secret delivery                                          | Runtime secrets and Kubernetes login                                                                              | Per-runtime SSM/Secrets Manager grants through workload IAM; no Kubernetes tokens, shared PAT or dumped secret environment             |
| GCS attachments                                                  | Private immutable generations, CRC32C/SHA and scan promotion                                                      | Separate private versioned S3 buckets; typed opaque version references, not an integer cast/hash of S3 VersionId                       |
| Valkey rate limits                                               | Shared distributed counters                                                                                       | Preserve shared rate-limit semantics; evaluate ElastiCache Valkey against budget and measured demand before choosing DynamoDB counters |
| ClamAV                                                           | Fresh signature evidence and content verdicts                                                                     | Private Fargate scanner activity; evaluate GuardDuty S3 malware result/provenance parity before replacing the scanner                  |
| Onboarding/organization identity                                 | Account proof, signup/recovery, employer and staff identity, current authority callbacks                          | Dedicated dev owner integration with Cognito and signed workload IAM/OIDC; no hardcoded production owner URLs or fabricated success    |
| Razorpay and notifications                                       | Signed webhooks, reconciled financial commands, external notifications                                            | Dev/test accounts, verified callback URL and recipient allowlist; no live merchant/customer side effects                               |
| CI/images/release                                                | Build, scan, sign, contracts, migrations and promotion                                                            | GitHub OIDC roles and immutable ECR digests; narrowly scoped plan/apply, no automatic production deployment                            |

## Replacement contracts

### Postgres authorization

IAM keeps the existing membership incarnation, role/template, assignment,
revocation, independent-review, validity and scope-epoch records authoritative.
Read permissions through explicit IAM-owned queries/ports. Discovery before a
selected tenant needs a bounded authenticated-subject query with its own narrow
DB capability and audit; do not give browser requests a BYPASSRLS pool. Atomically
update owner authority and version evidence. Remove tuple synchronization only
once all caller paths use current owner state. Re-run graph-parity and adverse
cases against the real database: role grant/revoke, scope changes, expiry,
concurrent revoke versus action, stale membership incarnation and cross-tenant
and same-tenant/wrong-outlet denial. A Cognito group or employment row is not a
permission assignment. Do not substitute broad `tenant_admin` membership for
operating or clinical authority.

### Helivanta-owned feature toggles

Keep `contracts/release-capabilities.json` canonical for definitions, eligibility,
dependencies, route/page/panel classifications and baseline security. Add desired
values keyed by environment and canonical capability key, with optimistic version
checks and append-only actor/reason/before/after/command history. Keep explicit
pilot tenant/deadline records; never release an ineligible feature by setting a
row. Missing or stale snapshots fail business availability closed while baseline
security/recovery remains available. Snapshot refresh, account binding, dependency
evaluation and dashboard filtering must match the current contract.

Flag administration is platform authority, separate from hospital or pharmacy
roles. Implement an authenticated, audited Helivanta operator path; do not expose
SQL editing to ordinary users or silently reuse production Console/GrowthBook
configuration. Existing desired values are copied only through an approved,
versioned import; development starts disabled unless a reviewed dev definition
is explicitly activated. Operator documentation changes with the implementation.

### SNS/SQS event delivery

Keep business state and outbox enqueue in the same Postgres transaction. A
successful SNS publish settles the outbox publication, never the downstream
business outcome. Provision subscriptions from the registered consumer manifest;
each durable consumer has its own queue, retries and DLQ. Preserve envelope,
subject version, directed-destination allowlists and object/tenant provenance.

Keep consumer inbox claim and local side effect atomic. Delete an SQS message
only after its transaction and any required AfterCommit effect have succeeded;
redelivery must rerun that hook even after an existing inbox claim. Implement
bounded visibility extensions, poison-message handling and audited replay. Size
payload limits against the actual smallest AWS hop; use an owner-authorized
payload reference when required, never silently truncate. Do not assume FIFO
provides end-to-end exactly-once behavior. Choose ordering per existing subject;
reject stale aggregate versions regardless of delivery order. A single shared
SQS queue is not a broadcast to all API replicas. Use authoritative DB revocation
and version-bounded caches, with deny behavior tested during delivery failure.

### Workflow mapping

| Current workflow family      | Replacement requirement                                                                                                                            |
| ---------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| Workforce document scan      | Exact source/released version, current grant, content checksum, fresh scanner provenance, idempotent recorded verdict                              |
| Supply evidence scan         | Owner-specific activity and grant recheck; same retained evidence and retry identity                                                               |
| Pharmacy licence evidence    | Owner-specific legal-state validation; no scan-implies-licence-valid shortcut                                                                      |
| Pharmacy prescription image  | Exact image version and current prescription authority; no scan-implies-prescribing-authority shortcut                                             |
| Practitioner evidence        | Preserve independent review and unreleased activation boundaries                                                                                   |
| Emergency dispatch/receiving | Stable operation ID, offer/receiving deadlines, late state signals, cancellation and competing reservations; DB state wins over notification hints |
| Privacy case deadlines       | Pause/acknowledgement/resolution state, DB-clock observation, stale schedule rejection and one attributable escalation per owner command           |

Use Standard executions for waits, with IDs tied to owner operation/version.
Use IDs and minimal non-sensitive metadata in durable execution history. Encrypt
logs and disable execution payload logging. Persist notification/timer commands
transactionally before external delivery. Design restart/history rollover,
terminal failure recovery, duplicate start and payload-fingerprint checks; do not
translate Temporal signals into a lossy webhook. Queues, executions and retained
commands must drain/reconcile before a runtime teardown. Deployment is not
permission to enable emergency or clinical release flags.

### KMS, S3 and data compatibility

OpenBao ciphertext (`vault:v*`), derived keys and stable HMAC lookup values are
not readable by KMS. Use a new crypto format with provider/key-version/context
metadata; bind tenant/resource purpose in authenticated context without placing
PII in CloudTrail-visible fields. Use a dedicated non-rotating lookup-MAC key or
an explicit dual-index migration; storage-key rotation must not alter lookup
identity. KMS direct encryption has a bounded plaintext size, so use envelope
encryption where needed. Never replace stable fingerprints with plain hashes.
A data copy requires an approved decrypt/re-encrypt reconciliation job while
old keys remain available; never discard the only decryptor or rotate incidentally.

GCS numeric generations appear in persisted records and workflow inputs. S3
VersionId is opaque. Evolve the canonical storage-reference contract and database
provenance before wiring an S3 adapter. Preserve immutable conditional creation,
lost-receipt reconciliation, version-pinned reads, checksums, bounded content,
scan-to-release binding and reauthorized downloads. No public document bucket,
CDN URL or fabricated integer generation. File version/lifecycle deletion needs
an approved owner retention policy; this foundation expires only incomplete
multipart uploads, not retained evidence or export versions.

## Principal hazards and acceptance

Wrong identity or a stale grant can disclose healthcare records; authorization
parity is a prerequisite to enabling domain routes. Lost or duplicated event
handling can repeat stock/financial actions; preserve inbox/outbox and original
operation identities. A mismatched file version can release unscanned bytes;
fail closed without attributable matching evidence. Changed crypto can make data
unreadable or merge lookup identities; fresh synthetic data is preferred until
a separate conversion is approved. Lost timers can hide emergency/privacy
escalations; exercise restart, late-event and competing-command recovery.

The accountable product/domain/security reviewers remain required by existing
release contracts. This design introduces no treatment, legal, scheduling,
clinical eligibility or regulatory policy and makes no readiness certification.

## Alternatives

- An unchanged lift to Lambda is rejected: API startup still migrates and starts
  continuous loops, and several integrations require Kubernetes identity.
- Mark8ly's SST code copied verbatim is rejected: the user requested Terraform,
  and its simplified auth model does not prove Helivanta's scope semantics.
- Keeping Temporal/NATS/OpenFGA/OpenBao as sidecars is outside the user's selected
  AWS-native target. Compatibility adapters remain in the source only while
  existing production stays deployed; the dev target cannot depend on them.
- One state holding all products is rejected: it couples teardown and ownership.
- A placeholder app on the target domain is rejected as migration evidence.

## Open operational inputs

The owner selected fresh dev with a retained backup: no production patient/staff
records are copied to AWS dev. Retain an encrypted, verified recoverable CNPG
backup before the conditionally approved GKE retirement. Monthly budget remains
unspecified; use the shared development connection/network and cost limits.
Public DNS delegation is applied; application DNS/TLS remains pending.
No permission change to a different product or production rollout is implied.
Commit/push authorization was received for the isolated migration branch, and
hosted infrastructure validation passed. A complete new-schema migration plan
needs explicit approval before run.
