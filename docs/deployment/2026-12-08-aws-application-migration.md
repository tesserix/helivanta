# AWS development application migration record

Current continuation, 2026-12-09: both legacy RDS instances and old VPC are
retired. A fresh Helivanta app is requested on foundation VPC
`vpc-0bdd0f13b1cb22fdd` and RDS `development-shared-postgres`. The product client
group/budget are applied. The original unapplied `infra/aws/runtime` was removed
during retirement; references below describe historical validation. See the
[current state and remaining work](../handoffs/2026-12-08-aws-development-continuation.md).

Target: account `737498657979`, profile `tesserix-development`, Mumbai
`ap-south-1`. Released GCP baseline: `3004ce2b`. Runtime preparation was merged
in [#2103](https://github.com/tesserix/helivanta/pull/2103), followed by owner
ingress in [#2104](https://github.com/tesserix/helivanta/pull/2104), main revision
`b6eb3a24b3035a85e0181f91fcd47ba229b60ed6`. Unrelated changes in the original
checkout are preserved. The full application migration is incomplete. No Helivanta app
traffic, GCP workload or data was moved by the changes recorded here.

## Implemented request runtime

`cmd/global-api-lambda` runs the existing Global API handler on the official AWS
streaming HTTP runtime. The deployed entrypoint refuses local-development
bypasses. Ingress validates the function's account/region and authoritative
source address, restores Lambda's cookie array and preserves raw query/body
semantics and separate response cookies. Invalid metadata, malformed encoding,
header injection and oversized decoded bodies are refused before application
execution. Binary responses stream without a JSON/base64 reconstruction step.

`aws-lambda` upstream transport signs regional HTTPS owner Function URLs with
the default AWS workload credential provider. It never falls back to unsigned
HTTPS, retrieves current credentials per request through the SDK provider,
preserves caller cookie/command identity and body bytes, and keeps credential
provider failures private. `lambdahttp.NewOwner` verifies the Function URL IAM
authorizer account, immutable gateway role ID and matching assumed-role session
before restoring the optional bounded bearer relay. It rejects ambiguous or
malformed credentials and removes workload credentials from HTTP headers and
the SDK event context. Terraform exports the gateway's immutable role ID.
Owner Lambda wiring and original user-session verification remain required
before deployment. Public
CloudFront bearer and viewer-IP provenance also require their own acceptance;
the Function URL's direct peer address alone is not a verified viewer address
behind a CDN.

`infra/aws/runtime` defines the private gateway resource in a separate retained
state namespace. It requires a real hosted deployment ZIP/hash and explicit
regional owner origin. It uses ARM64, a published alias, IAM-only streaming URL,
private foundation subnets, concurrency 2 and a 45-second limit. The gateway
gets no database/master secret access. Logs are scoped to its own group; the
application cannot use Lambda's ENI-management grant to call EC2. No anonymous
invocation, public DNS, new VPC/NAT or shared database lifecycle is introduced.
This stack has not been applied; its owner/API and edge prerequisites remain.

## Evidence

- [RED 47980725032](https://github.com/tesserix/helivanta/actions/runs/47980725032)
  failed because the Lambda HTTP implementation was absent.
- [RED 47982295992](https://github.com/tesserix/helivanta/actions/runs/47982295992)
  failed because the signed transport was absent. An earlier entrypoint compile
  failure used `lambda.Start` with options; this was corrected to the SDK's
  `StartWithOptions` and passed in the final run.
- [Application 47983100123](https://github.com/tesserix/helivanta/actions/runs/47983100123),
  runtime source `f59dca171a286e14b71ec2830ae6fcd0bb7cc1ae`, passed ingress and
  signing race tests, Global API HTTP/contract regressions, vet and the hosted
  Linux ARM64 build/package.
- Hosted ZIP SHA256:
  `c894e1634a3ce00c405555b47765e209af374d3a3918abc3f018dbe2b32f08b8`.
  The downloaded artifact was hash-checked and inspected as a statically linked
  ARM64 ELF without execution. Local copy:
  `/private/tmp/helivanta-aws-artifacts-f59dca17/global-api-lambda.zip`.
- [Infrastructure 47983100050](https://github.com/tesserix/helivanta/actions/runs/47983100050)
  passed mocked provider checks for bootstrap, persistent development and runtime
  stacks. Runtime tests pass 4/4, including wrong account, public subnet and
  changed artifact rejection. The non-executable mock artifact is test-only.
- Local Terraform formatting/schema/mock tests and Go dependency resolution/
  formatting ran. No local Go build/test, application, database or container ran.
- No live Lambda invocation, deployed IAM/network parity, application database,
  Cognito login or browser acceptance is claimed by these unit/IaC results.
- Owner ingress [RED 47988207123](https://github.com/tesserix/helivanta/actions/runs/47988207123)
  failed for missing `NewOwner`. An unused import in the first implementation
  was caught by hosted compilation and removed. Merged main revision `b6eb3a24`
  passed [application 47989114015](https://github.com/tesserix/helivanta/actions/runs/47989114015)
  (race tests, HTTP regressions, vet and Linux ARM64 artifact) and
  [infrastructure 47989114043](https://github.com/tesserix/helivanta/actions/runs/47989114043)
  (all three Terraform stacks). Broader CI remains pending; fast-track merging
  is not evidence that those checks passed.

## Live discovery and prerequisites

### Owner ingress trust boundary

The owner ingress adapter is a separate prerequisite from IAM-owned business
authorization. Its protected assets are user sessions and tenant-owned data;
untrusted clients and other AWS workloads must not impersonate the Global API.
Only AWS Function URL `AWS_IAM` authorizer metadata can identify the gateway.
The configured immutable IAM role ID, authorizer account and assumed-role ARN
must agree. A recreated role with the same name must fail closed until the
owner's reviewed configuration is updated. No request header supplies this proof.

After this workload check, restore the optional bounded bearer relay to the
normal HTTP Authorization header. Refuse ambiguous or malformed relays; remove
SigV4 credentials and the internal relay from both HTTP headers and the SDK
request context. Cookie-only and public authentication routes still reach their
existing application guards. This adapter does not validate user sessions or
grant tenant, membership, professional or object authority; the existing owner
middleware remains responsible for those decisions.

The deployed owner must use this adapter, prohibit direct function invocation
except an explicitly separate operator path, and restrict its Function URL to
the gateway workload. Unit events cannot establish that live AWS policy. The
owner Lambda boot, IAM-owned Postgres authorization, public edge viewer address
and end-to-end authentication remain required before activation.

The shared Postgres SSM metadata now exists. It identifies
`mark8ly-development-dbinstance-ddaaokfm`, resource
`db-INTIDZYQMZQ65HSYHGPVRMOYII`, Postgres 17.9. Read-only discovery found it
available, private and encrypted, with IAM database authentication disabled and
deletion protection disabled. No setting was changed. Do not modify that
other-product-managed survivor or reuse its master as an application credential;
complete the foundation adoption/client-role process in the
[shared RDS plan](../aws-shared-development-rds.md). Parameter presence does not
prove ownership adoption, logical database isolation or RDS role/RLS compatibility.

No Helivanta-specific Secrets Manager/SSM application configuration or Cognito
pool was found. The existing Mark8ly user pools are not Helivanta identities.
No secret values, database records or existing contacts were read/copied. The
fresh-dev versus explicitly selected GCP dataset question was subsequently
resolved: the owner selected fresh dev with a retained encrypted backup.
Do not use this migration as consent to copy production patient/staff records.

The foundation checkout has advanced to `efa37790d95dd08bf94ec959c90e3288738f4348`.
Its adoption stack and endpoint-cutover procedure are implemented, and its
documentation records a rolled-back managed-RDS role-capability probe. That
evidence does not establish Helivanta schema, grant or isolation acceptance.
The latest read-only ownership verifier returned `released=true`; the earlier
`released=false` baseline in the foundation runbook is historical. No foundation
Postgres remote state object was present at the subsequent read. Avoid repeating
SST state release or racing another operator's adoption.

A fresh saved foundation adoption plan was prepared without applying it:
SHA256 `b561ad1509a733cf031e71f7aacae882f7fd497888ca73fe3f06fc0fc403b63b`.
Protected local plan/logs/summary:
`~/.local/state/helivanta-aws-migration/20261208-foundation-plan/`.
It imports five existing resources; updates them in place; creates a retained
Roamie client group, its SSM metadata and a Terraform-local ownership gate; and
contains no deletes or replacements. The RDS physical resource ID, engine 17.9,
private/encrypted status, KMS key and passwords remain unchanged. It renames the
instance to `development-dbinstance`, enables deletion protection and increases
backups from one to seven days. This rename changes the endpoint and requires
the foundation's Mark8ly SecureString hostname update and reference-only dev
deployment, plus bounded readiness and client checks. It can interrupt shared
dev connections. The plan, snapshot/capture readiness and current ownership
must be rechecked before an explicitly approved apply. No shared foundation
setting, connection parameter, app deployment or data schema was changed here.

## Full component exit checklist

| Component | AWS target and remaining evidence |
| --- | --- |
| Global API | Native Lambda source, signed transport, owner-ingress role binding and Terraform implemented; owner wiring, edge viewer identity and live acceptance remain |
| Owner/product API and all registered modules | Request-only Lambda boot; remove migration/system credentials and long-lived startup loops; retain current domain owners, sessions, RLS and exact-scope authorization |
| Next.js Shell | Lambda package and asset delivery, same-origin Global API path, secure cookies, PKCE/callbacks, CSP, account switching and live browser parity |
| IAM/OpenFGA | IAM-owned Postgres permission/current-authority adapter and narrow subject discovery; real revocation/concurrency/object-scope parity before removing tuple dependence |
| Release flags/GrowthBook | Owner-controlled Postgres definitions/desired state/audit, dependency and pilot/deadline rules, operator path and unavailable-state parity |
| Identity/Zitadel | Helivanta Cognito integration with subject mapping, verified contacts, MFA/security-key/session/revocation parity; no broad group or admin-role substitute |
| Postgres | One foundation-owned shared instance; separate Helivanta DB/roles/credentials, explicit migration approval, TLS, managed-RDS privilege proof, bounded pools and tenant isolation |
| Documents and private file transfer | S3/KMS compatibility, owner-authorized quarantine/release/download, disclosure audits, canonical checksums and retained version/key recovery |
| File scanning/ClamAV | Bounded Lambda scan with current signature policy, duplicate/outage handling and fail-closed file release; no fabricated clean scan |
| NATS/outbox/consumers | SNS/SQS owner queues, original envelope/directed destination rules, atomic inbox/effect, AfterCommit replay, DLQ and audited recovery |
| Temporal and evidence workers | Step Functions/Lambda activities with opaque history references, durable waits/retries, original business identity, revoked continuation and restart parity |
| Supply/pharmacy/practitioner evidence | Complete each worker's real state transitions, renewal/review deadlines and current source/actor gates, including binaries not currently deployed |
| Emergency worker | Preserve consent, calling/dispatch/crew/receiving states, durable timers/leases, current role checks and uncertain-command recovery |
| Privacy worker | Preserve approved case execution, consent/disclosure/retention authority, immutable evidence and partial-failure recovery |
| Payment/background reconcilers | Separate bounded triggers/roles, original payment identity, webhook/replay authentication and uncertain-settlement recovery |
| Staff unlock/invitation reconcilers | Bounded authorized jobs, no duplicate contacts, expiry/revocation and current recipient checks |
| Valkey/cache/rate controls | Explicit AWS backing contracts, bounded cache staleness and current authoritative denial/revocation behavior; no fabricated availability |
| Public dev edge | Product-owned DNS/TLS/CloudFront, IAM-only origins, private owner routing, bearer/cookie/IP provenance and origin bypass denial |
| Secrets and cryptographic state | Per-function IAM and product secret/key scope; no master/admin credentials in HTTP or Terraform values; fresh versus existing-key/data continuity decision |
| Operations/rebuild | Sanitized logs, dependency failure/backlog alarms, retained data/state/key ownership, saved-plan rollout and authorized restore/rebuild reconciliation |

Neither GCP deletion nor production DNS/cutover is part of the applied work.
Keep the current production revision and public repository intact until the
complete AWS dev application passes its supported-model and adverse acceptance.
