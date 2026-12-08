# AWS development migration continuation

The user requested full AWS dev migration. It is **not complete**. The target is
`https://dev.helivanta.app`, account `737498657979`, region `ap-south-1`. Use the
SSO profile `tesserix-development`; no static keys are needed.

## Source locations and preservation

- Helivanta: `helivanta-aws-development-20261208`, branch
  `feat/aws-development-migration`. Original `helivanta` has unrelated dirty
  changes; do not reset or broadly stage that checkout.
- Foundation: `aws-foundation-shared-development`, branch
  `feat/shared-development-postgres`, latest infrastructure source `13bbb2e`.
  Original `aws-foundation/accounts/main.tf` has unrelated changes.
- Mark8ly: `mark8ly-shared-development`, branch
  `feat/shared-development-postgres`, source `ff9eccc`.

Commits/pushes on migration branches were authorized. No main merge, PR or
production change has been performed. Helivanta must remain public. Resolve git
identity from origin before each commit; preserve the root hosted-only rules.

## Live progress and evidence

The original Helivanta state/data infrastructure remains deployed: 8 bootstrap
and 34 product platform resources. It includes the redundant dedicated RDS,
which is still protected and must not be recreated or retired without its named
approval. Its KMS key is also used by S3/ECR and must survive DB retirement.

Foundation's shared Postgres metadata stack is applied: five non-secret SSM
Strings under `/platform/postgres/*`, five creates, no changes/deletions. Its
post-apply plan returned exit code 0 with no drift. State key:
`platform/development/postgres-contract.tfstate` in the existing retained bucket
`helivanta-development-tfstate-737498657979`. AWS verified versioning/SSE-KMS.

[Foundation validation at ad8d514](https://github.com/tesserix/aws-foundation/actions/runs/47976000147)
passed 11 mocked Terraform cases and nine ownership-verifier cases. Mock checks
do not prove live database isolation or application behavior.

[Mark8ly hosted preview at ff9eccc](https://github.com/tesserix/mark8ly/actions/runs/47976588577)
passed six summary tests, built the real SST preview, and correctly stopped with
`unsafe=true`. New references read the same DB and security group, but old
managed secret/version, password generator, subnet and parameter groups would
be deleted by an uncoordinated deployment. Nothing was deployed. Include
`DbPassword` in the state-only release sequence in addition to the previously
listed children. The supported SST command removes state, not physical objects.

The live foundation verifier still returns `released=false`; SST remains the
owner. Do not import/apply the shared owner stack until supported release,
authoritative read-only source persistence and a fresh safe hosted preview.

Foundation source `13bbb2e` adds the isolated protected development DNS stack.
[Hosted DNS validation](https://github.com/tesserix/aws-foundation/actions/runs/47977545903)
passed both mock cases, and the reviewed saved plan was applied: three creates,
zero changes/deletions. AWS confirms public zone `Z02669133AFNK6NM985YO` and
versioned SSE-KMS state at `products/helivanta/development/dns.tfstate` in the
retained shared state bucket. Its four public name servers are recorded in the
foundation DNS README and product-specific SSM metadata. Public NS lookup still
returns no delegation. No parent/apex DNS record was changed. Certificate,
runtime and application HTTPS remain pending.

## Pending named actions and access

An asynchronous approval request is pending for the named dev ownership handoff:
freeze Mark8ly dev auto-deploys, capture SST state, remove only database state,
persist/deploy reviewed read-only references, and import the same resources into
foundation Terraform with backups/protection/TLS/restricted ingress. No schema
migration, password rotation or DB deletion is included. The working agreements
require this specific approval; elapsed time is not approval.

Cloudflare was checked through native Chrome. It is signed out. A request asks
the user to sign in to the account owning `helivanta.app` and reply “Cloudflare
ready”. Passwords/codes stay in the browser. Do not claim parent DNS access from
the local AWS filesystem or saved profile names.

Protected captures and saved plans are under
`~/.local/state/tesserix-shared-dev-rds/2026-12-08/`. Never print/commit their raw
SST state or secret fields. All previous SSM tunnels are closed. The existing
read-only catalog/probe proof and verified RDS endpoint are documented in the
foundation shared-development README.

## Remaining migration

Follow the [implementation plan](../superpowers/plans/2026-12-08-aws-development-migration.md)
and [shared database decision](../aws-shared-development-rds.md). Physical
ownership, restricted Helivanta database/role/schema setup, true cross-product
denial, redundant-RDS snapshots/retirement, all native application adapters,
Cognito/onboarding, runtime delivery, dev DNS and live UI/API acceptance remain.
No native application adapter code was changed in this continuation. Discovery
confirmed `CurrentAuthorization` still requires OpenFGA and Transit is a concrete
client; changing URLs or adding empty Lambda handlers cannot complete migration.

Database/source migration and redundant DB retirement require separately named
actions. No production data copy, real notification, broad admin grant, release
activation or clinical acceptance is authorized by infrastructure progress.
