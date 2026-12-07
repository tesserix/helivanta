# Retail domain 01 delivery

Epic #1989; acceptance #2011. The user requests continued implementation and
localhost validation with synthetic records. Local runtime/tests are explicitly
authorized for this work; no production operations or regulatory activation.

## Sequence and owners

1. #2011: rerun main's native signup, local mail proof, MFA, business/outlet setup
   and personal re-login. PR #1985 now supplies local provisioning; old 403 QA
   evidence is historical, not a current reproduced blocker.
2. #1965 / #418: finish sole-owner independent Staff/account links and verify
   personal identity, strict topology, independent review and revocation.
3. #1391 / #2034 / #19: licence evidence/review acceptance and current revocation
   enforcement. Each slice has its own PR and retained synthetic test results.
4. #2035: bounded current-account setup readiness and allowed next steps. A
   checklist cannot confer clinical or professional authority.
5. #418 / #169: professional source, reviewed policy and outlet coverage. Keep
   unresolved policy decisions and unreleased sources blocked, never inferred
   from licence text or a Staff job title.
6. #2011: complete the adverse/recovery case matrix with exact local revisions,
   persisted evidence and hosted results. Original hospital scope remains open
   separately; a retail pass cannot close unsupported wider requirements.

## Licence revocation correction (#2034)

Pharmacy owns licence declarations, retained reviews and revocations. Current
status selects approved/date rows without excluding revocations; sale uses a
retail-specific SQL predicate while trading's general predicate already checks
revocation. A synthetic real-Postgres regression observes status still in force
after revocation. This can permit a new sale on stale operating authority.

Add an append-only migration replacing the retail predicate. It bounds candidate
licences, acquires the same shared per-licence advisory locks used by the general
predicate, and excludes revocations effective on the outlet-local day. The
revocation command holds the corresponding exclusive lock through commit.
Status uses the general predicate for the same bounded locks and selects only
non-revoked effective declarations. Keep historical date semantics and allow a
separate eligible licence to qualify. No new endpoint, grant, clinical policy or
alteration of completed sale history is needed.

Rejected: UI-only hiding (does not protect commands), editing an old migration
(does not update existing stores), and deleting the original licence/review
(erases attributable evidence).

Evidence: fail before fix; real Postgres/API status, quote and sale denial;
unchanged stock on refusal; another valid retail licence and wholesale-only
cases; lock/race and actual localhost acceptance. Privacy/authority dependency
failures stay fail closed. Responsible Pharmacy/pharmacist reviewers own the
IN-PH-06/10 interpretation; this correction introduces no new legal rule.

## Retail workspace presentation (#2011)

The independent pharmacy overview must not present a hospital-wide patient queue,
even when its actor has broad dispense permissions. The existing Workforce-owned
workspace context verifies the current tenant and subject. Require its hospital
kind before mounting the hospital waiting tile or issuing its query. Missing,
loading, failed or mismatched context must not mount the tile. Preserve the
hospital view with no registered outlet. Restrict both ward navigation links to
hospital workspaces using the existing navigation metadata.

This is presentation filtering; existing Global API, product permissions and
object authorization remain authoritative. No clinical, licence or professional
policy changes. The hazard is misleading retail staff into a hospital workflow
or fetching unrelated hospital projections. Regression evidence covers retail,
unavailable/loading/mismatched identity, retained hospital behavior and ward
navigation with otherwise sufficient permissions. Direct-route/server acceptance
remains part of #2011; navigation tests alone do not establish it.

## Production availability requirement (2026-12-06)

The product owner requests completed deployed retail features to be enabled by
default in production. A release must prove actual UI and Global API availability,
including dependencies, using the production eligibility policy. The local
all-capabilities fixture does not establish this acceptance.

Implement default activation in the owning release catalogue and audited operator
workflow. Preserve explicit operator overrides and the existing independent staff,
tenant, outlet, professional and operating-authority checks. Previously created
false defaults cannot safely be interpreted as intentional operator disables or
silently overwritten. Their transition needs attributable reconciliation through
the existing owner. Incomplete pilot-only or unreleased capabilities remain work
to complete and accept before release. This requirement is pending implementation
and does not claim a production flag mutation or general retail readiness.
