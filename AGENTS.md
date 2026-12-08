# Helivanta shared agent rules

These rules apply to Codex, Claude and other coding agents across this repository.
Helivanta is an enterprise healthcare SaaS application: patient safety, customer
isolation, accountable clinical decisions and reliable integrations are part of
correctness. Read applicable nested instructions as well.

## Required reading before development

Before proposing a design, changing application code or reviewing healthcare behavior:

1. Read [engineering principles](docs/standards/engineering-principles.md), the
   [API contract index](docs/api/README.md) and
   [product ownership and coverage](docs/api/portfolio.md).
2. Read the affected domain specification linked from the contract index and the
   applicable backend/frontend standards. For API, event, schema or integration
   work, also read [HTTP contracts](docs/api/http-contract.md),
   [integration contracts](docs/api/integration-contracts.md),
   [Global API rules](docs/api/global-connector.md),
   [schema ownership](docs/api/schemas.md) and the relevant findings and review
   gates in the [delivery plan](docs/api/review-plan.md).
3. Identify the data owner, consumers, verified tenant and narrower resource
   scope, canonical schema source, current implementation and proposed changes.
   Check the actual handlers, migrations, registered contracts and relevant
   issues; documentation does not replace source verification.
4. For healthcare workflow design, implementation or review, load
   [hms-domain](.agents/skills/hms-domain/SKILL.md) and use the
   [domain knowledge index](docs/domain/README.md) to select affected references.
   For ambulance calling, dispatch, crew, receiving handover or scheduled patient
   transport, also load [hms-transport](.agents/skills/hms-transport/SKILL.md).
   Read these files explicitly if native skill discovery is unavailable; do not
   load every domain skill for unrelated tooling or purely visual changes.
5. For India-specific hospital workflows, read the
   [India HMS knowledge index](docs/domain/india/README.md) and use the relevant
   [domain skill](.agents/skills/hms-india/SKILL.md). Consult only the affected
   domain references and `IN-*` acceptance criteria. Verify consequential legal,
   clinical, tax, drug-schedule and payer rules against current primary sources,
   actual state/service scope and qualified review; do not invent them from model
   memory or mistake a research note for an activated production policy.
6. For roles, permissions, staff access, departments, approvals, tenant-configured
   workflows or public/private sector differences, read the
   [organization knowledge index](docs/domain/organization/README.md) and use the
   [organization access skill](.agents/skills/hms-organization-access/SKILL.md).

For pharmacy or pharma-supply work, always read the
[pharmacy domain atlas](docs/domain/pharmacy/README.md) and inspect its linked
diagram before scoping the affected subdomain. Use its ownership boundaries and
follow the linked contracts and India requirements; the atlas is a proposed domain
map, not evidence of implementation or an approved operating policy.

For release flags or pilot activation, also read the
[release capability contract](docs/api/release-capabilities.md) and
[operator runbook](docs/runbooks/feature-flags.md). A scoped acceptance pilot is
separate from a general release; verify the authenticated tenant, fixed deadline
and existing product authorization before relying on availability.

Proposed architecture and draft contracts are not implemented or approved APIs.
Do not infer a deployed service, FHIR compliance, clinical authority or a working
end-to-end integration from a document, route, event publication or passing schema
validator. Resolve discrepancies against source and accepted decisions, correct
stale documentation in the same change, and record unresolved domain decisions
before consumers rely on them.

## Enterprise acceptance criteria

- Route UI/app business API traffic through the Global API, with explicit product
  destinations and no direct client-to-product bypass. Product APIs retain data
  ownership and authorization. Apply the [onboarding and end-to-end gates](docs/api/global-connector.md)
  before exposing a new API or service; routing alone does not prove completion.
- Enforce verified tenant and hospital/outlet/premise/base/facility scope on the
  server, including object-level authorization. UI gating, shared ownership,
  affiliations, supplied IDs and client headers are not authority. Identity,
  authorization and data-isolation checks fail closed when unavailable.
- Preserve a single owner for patient identity, encounters, prescriptions,
  diagnostic results, stock and financial records. Use published contracts and
  authorized projections; do not introduce duplicate masters, cross-module table
  access or independently copied wire models.
- Define validation, legal state transitions, concurrency, durable retry/replay
  behavior and partial-failure recovery for commands. Clinical, physical stock
  and financial actions need attributable evidence; corrections and compensation
  preserve history rather than erase completed actions.
- Protect patient/staff/commercial personal data, credentials and private files.
  Minimize event, log and export payloads; reauthorize disclosure and file release.
  Preserve audit consequences for sensitive reads as well as writes.
- Keep data access bounded and use the owner's units, precision, currency,
  calendar/timezone and effective-version rules. Report unavailable or stale data
  explicitly; do not disguise missing integrations with fabricated success,
  production mock data or zero-valued reports.
- Deliver correct, bounded slices. Do not defer isolation, security, validation,
  audit, recovery or relevant tests as later hardening, and do not expand into
  speculative services or unrelated product work to claim enterprise readiness.
- Verify the actual changed behavior, including unauthorized scope, stale state,
  duplicates and dependency failures where relevant. Run applicable tests, builds
  and linters; report commands actually run and any remaining limitations.

## Keep contracts and implementation aligned

Update affected specifications, examples, errors, permissions, schemas, event
contracts and consumer expectations in the same change. Evolve breaking contracts
through the documented review and migration process; do not silently redefine v1.
Edit canonical inputs and regenerate their Go/Zod outputs instead of hand-editing
generated models.

When routes, permissions, published payloads, subscriptions or migrations change,
run from `backend/`:

```sh
go run ./cmd/contractdocs
go run ./cmd/contractdocs -check
```

Also run the affected canonical generators and checks described in the
[schema index](docs/api/schemas.md). Registry parity is not payload conformance or
consumer compatibility. Implementation summaries and PRs must identify the
contracts consulted or changed, validation evidence and unresolved review items;
do not claim enterprise, clinical or regulatory readiness beyond that evidence.

## Validation and development delivery

For development, local builds, tests, application runs, databases and container
runtimes (including Colima) are owner-authorized for fast iteration. Changes
needed for the requested dev task may be committed, pushed and deployed directly
to the verified dev target without waiting for hosted CI. Run affected local
checks before deployment, record commands/results and fix subsequent CI failures.
Keep the deployed configuration in its owning repository and preserve unrelated
work. This development exception supersedes earlier hosted-only restrictions.

Production delivery retains its hosted validation and approval requirements.
Use focused GitHub Actions builds and tests for affected release targets before
broadening checks. Inspect actual workflow logs and cache restoration evidence;
do not infer a cache defect from a timeout or assertion failure. Preserve
shared caches and dependencies. Required protected checks apply except for the
explicit prototype delivery exception below.

### Owner-authorized prototype delivery

The product owner authorizes `Sam123ben` (`samyak.rout@gmail.com`) and
`mahesh-sangawar` (`mahesh.sangawar@gmail.com`) to push normally or merge to
`main` without waiting for pull-request or status-check gates. GitHub enforces
this through the two-member `helivanta-main-fast-track` team with an `always`
bypass on the `main` ruleset. Other actors retain the existing gates. Use the
actual authenticated actor; never impersonate an account or widen team membership.
The separate `main-history-integrity` ruleset still blocks branch deletion and
non-fast-forward pushes for everyone.

For each module, implement its canonical feature gate across the API, pages,
nested panels, navigation and dashboard before exposure. Develop the slice,
commit/push or merge it, then release promptly through the existing signed-image
and migration pipeline. CI still runs and its failures must be recorded and
fixed; bypass permission is not passing-test evidence. Keep unfinished behavior
behind its gate and follow the owner's default-production-availability requirement
for completed features through the owning audited flag workflow.

Merge and production deployment are separate states. This exception changes only
`main`; it does not change `release/prod`, production environment approval,
artifact verification or migration recovery. Validate the actual deployed revision
through the production UI and Global API with labelled synthetic records, record
screenshots/results privately or in reviewed safe evidence, and fix failures.
Preserve tenant/outlet isolation, staff/professional authority and audit history.
Do not describe a module, story or epic as complete from a merge or rollout alone.

## Feature flags and MVP acceptance

Read [Manage Helivanta feature flags](docs/runbooks/feature-flags.md) before
changing release availability or testing an enabled MVP. The canonical input is
`contracts/release-capabilities.json`; regenerate its outputs instead of editing
generated code. Every business API, page and nested panel needs a classification.
Availability never replaces tenant, permission, employment, professional or
object-scope authorization.

Dashboard shortcuts must use the same canonical page classification, effective
account-bound capabilities and permission filtering as navigation and destination
pages. Keep the automated dashboard off/dependency/refresh/account-switch checks
aligned with the reviewed MVP. Baseline account security remains available.

Operators enable/disable reviewed features in Tesserix Console. New reviewed
definitions are created disabled by the chart-owned five-minute catalogue job or
Console's missing-definition command. Preserve existing desired values and audit
history. Do not use provider edits, database fixtures or broad administrator grants
to bypass release locks, independent review or recipient verification.

For acceptance, record the running revision and test enabled capabilities through
the UI and Global API, including cross-tenant denial and duplicate/uncertain
commands where relevant. Hospital-owned and independent pharmacies need separate
employer/tenant evidence. Keep credentials and real contacts private, label QA
records, preserve audit history and restore authorized temporary flag changes.
Report unexecuted checks explicitly; hosted fixtures do not prove live onboarding
or staff sign-in.

## AWS development CLI access

Verified on 2026-12-08 on Samyak's workstation: AWS CLI profile
`tesserix-development` uses IAM Identity Center SSO directly into development
account `737498657979`, permission set `Admin`. The workload region is
`ap-south-1` (Mumbai); Identity Center is in `us-east-1`, using SSO session
`tesserix` and start URL
`https://ssoins-7223cda4dc3f6833.portal.us-east-1.app.aws`.

Use `--profile tesserix-development` explicitly. Verify the current identity with
`aws sts get-caller-identity --profile tesserix-development` before account work;
the returned account must match the development account above. If the session
expires, run `aws sso login --profile tesserix-development` and complete browser
sign-in. Local configuration is in `~/.aws/config`; never copy SSO tokens or
credentials into this repository, notes or chat. Existing `default` and
`aws-sandbox` profiles failed authentication at verification; do not use them as
fallbacks or assume a future session is still authenticated.

The owning foundation repository is
[tesserix/aws-foundation](https://github.com/tesserix/aws-foundation), with the
migration playbook in `docs/migration/` and human access in `identity/main.tf`.
At verification, the identity configuration and portal supported this direct SSO
profile, while parts of the README and migration docs still described an older
management-account login chain. Recheck current source and live identity when
resuming. CLI access does not authorize deployment, migration or destructive
actions; obtain the specific approvals required by the cloud working agreements.

The user-selected AWS target replaces Temporal/NATS/OpenBao with AWS services
and keeps authorization plus feature-toggle state in Helivanta's own Postgres
database. Keep Helivanta Terraform under `infra/aws/` with product-specific state;
separate runtime teardown from retained data/keys/state and shared foundation
resources. Follow [the migration record](docs/aws-migration.md) and its linked
design/plan. These are target decisions, not evidence that adapters or the dev
deployment are implemented; verify the recorded status before continuing.

AWS development uses **one shared RDS Postgres instance for all products**,
per the user's 2026-12-08 cost decision. Keep separate logical databases,
product-scoped runtime/migration roles and credentials, plus existing tenant RLS.
The foundation owns shared RDS lifecycle; a product teardown/rebuild must reuse
it and cannot delete it or another product's data. Do not provision additional
per-product dev RDS instances. The existing Helivanta instance is retained only
pending approved consolidation/retirement; see the [shared RDS decision and
live transition status](docs/aws-shared-development-rds.md). This does not grant
approval for database migrations, ownership handoffs, deletion or production work.

## Repository visibility

`tesserix/helivanta` must remain public. Never make it private, including as
part of a temporary public/CI/private workflow. This is a persistent user
instruction. Verify visibility before release; do not change it back after CI.
