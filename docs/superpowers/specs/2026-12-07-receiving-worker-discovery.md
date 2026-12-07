# Current receiving outlet discovery

Domain 01 acceptance #2011, RET01-21. This candidate closes the known-link-only
navigation gap for the already implemented independent pharmacy receiving duty.
It does not establish full Domain 01 or hospital-owned pharmacy acceptance.

## Ownership and authority

IAM owns current duties, acknowledged snapshots, actor membership and credential
cutoff. Workforce owns the exact active Staff/account link. Pharmacy owns current
independent employer/outlet names, versions and all inventory records. The browser
consumes a bounded directory through Global API, never the owner registry or a
second outlet master. The supported actor has a separately prepared and reviewed
`pharmacy.inventory_receiver.v1` assignment for one outlet, with the published
`pharmacy.stock.read`, `pharmacy.stock.receive` and
`drugmaster.stock_reference.read` permissions. A job title, employer membership,
owner role or supplied identifier cannot create a choice. Existing maker/target
separation and approval rules remain unchanged (ORG-AC/ORG-AU, ADR 0064).

## Contract

Add `GET /v1/iam/me/pharmacy-receiving-locations`, requiring one exact expected
account/tenant header, current authenticated principal and no request body. Accept
only limit 1–20 and an optional sealed cursor. Scan acknowledged active receiving
candidates by immutable `(created_at,id)`, bounded by limit+1 and a four-second
request deadline capped by the session deadline. Revalidate the exact duty,
canonical permission set, current Staff/link, membership, credential, graph,
source versions and current names through the existing operating authorizer and
source interfaces. Audit before returning each name. No names survive an
unavailable dependency or failed audit. A denied candidate is filtered; an empty
page still retains continuation. Cursor scope includes route, tenant and actor.

Use one canonical `OperatingDutyLocationChoice` descriptor. Generate aliases for
the existing Go/TypeScript `StocktakeDutyLocationChoice` names without changing
its wire fields or stocktake route. Share the same scan/filter and SDK validation
for the two actual directory consumers, with fixed route-specific templates and
read permission. Preserve all existing stocktake admission and continuation
behavior. No database migration, event, permission or grant vocabulary is added.

Account mismatch is 409; malformed query/cursor 400; revoked credential 401;
unavailable current authority/source/audit 503. A current account with no admitted
duty receives an empty page, without disclosing denied outlet identities.

## Browser behavior and release

`/pharmacy/working-receiving` names each admitted employer/outlet/code and duty.
Each link selects the existing exact-outlet receiving route. Discovery and choice
do not create lots, receipts, movements, sales or any clinical effect. Hide names
and links while refreshing, on errors and immediately during account transition.
Support empty, loading, failure/retry and empty filtered continuation states.
Use an account-keyed dashboard shortcut only after the canonical destination is
available and the current directory contains admitted work or further candidates.
The new API, page and nested directory panel are explicitly `unreleased`.
Synthetic component fixtures do not establish production availability.

Rejected: broadening catalogue/registry grants (changes worker authority), trusting
snapshot names alone (stale source), using stocktake-only names for receiving wire
models (wrong owner vocabulary), or copying the entire authorization algorithm
(two implementations would drift). No professional, legal or clinical eligibility
policy is introduced or inferred.

## Acceptance boundaries

Observe missing SDK/route/UI regressions before implementation. Verify through the
actual Global API and real PostgreSQL fixtures: two reviewed named outlets,
unapproved/unrelated duties, foreign account/tenant/route cursors, bounded input,
current source/Staff cutoff, graph outage, revocation, audit failure and credential
cutoff, plus zero stock movement during setup/discovery. Preserve stocktake
integration tests and existing receipt effects/replay/isolation tests. Run SDK/UI
account, pagination, stale-refresh and navigation checks, no-emit typechecks,
lint, generators, release and architecture checks in their authorized environments.

Full native worker re-login/two-outlet receipt acceptance remains required after
this narrower directory slice. No source-level test can establish MFA, actual
browser-to-owner integration, production rollout or qualified coverage approval.
