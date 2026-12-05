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
