# Retail pharmacy reviewer scope

Refs #2059, #1965, #2035 and #2011. Reproduce: a newly onboarded independent pharmacy
opens Staff access; Reviewer appointments defaults to Hospital and requests an
empty hospital list despite a current registered pharmacy employer.

## Owners and existing contracts

Workforce owns the initial workspace context and employer/source directory;
IAM owns current ordinary membership, governance appointments, source grants,
validity and independent decisions. Browser traffic stays on the Global API.
Use the existing account-bound `GET /workforce/workspace-context` response
(`tenant_id`, `subject`, `kind`), derived from the retained initial onboarding
record. Permissions, later employers, client hints and product flags cannot
redefine the workspace kind. Unknown context is unavailable, never Hospital.

`contracts/staff-governance.json` already defines pharmacy scope for
`workforce.account_link_reviewer.v1`; `GovernanceGrantInput` already carries
subject, expected_membership_epoch, template_key, scope_kind, scope_id, reason,
valid_from and expires_at. Generated Go/Zod models remain canonical. No new
endpoint, duplicate model, migration or incompatible v1 field is needed.

## Intended behavior

In a verified pharmacy workspace, default the appointment to Pharmacy and offer
only the template's pharmacy or workspace scopes that are released. Exclude
hospital-only templates and hospital source calls. Use authorized pharmacy
employers and current member names from the existing owner projections. A
hospital workspace keeps its existing hospital/pharmacy capabilities. Context
loading/failure withholds domain selection and offers explicit retry. Tenant,
account or workspace-kind changes reset drafts and selected source evidence.

Pharmacy Staff access uses pharmacy wording and omits hospital assignment
preparation/review panels. Empty authorized pharmacy pages explain employer
registration/current Staff access; unavailable source calls remain errors.
Pagination remains usable when an authorized page is empty but has continuation.
No default selects a pharmacy ID, grants a role or changes server authority.

Current source validation, expected account/tenant checks, immutable command
replay, membership epochs, independent review and expiry remain server-owned.
Keep temporary licence QA authority separate and restore it after testing.

## Acceptance

Reproduce the wrong Hospital default before implementation. Assert default
Pharmacy, no Hospital choice/request, named pharmacy payload and original
membership epoch, empty/unavailable source recovery, disabled pharmacy release,
context failure/transition reset, and preservation of hospital behavior. Run
component, SDK/schema checks, typecheck, lint and shell build. Rebuild the local
shell and exercise the native pharmacy reviewer form with screenshots, alongside
personal setup/MFA, independent Staff review, licence byte download/review,
self-review denial, wrong scope, exact replay and authority cleanup. Stories and
PR remain open/draft while other epic acceptance gates remain incomplete.

The shared Staff appointment form also prefers Pharmacy when that scope is available, including legacy hospital-kind QA workspaces. Role changes preserve a supported explicit choice, then prefer Pharmacy. This presentation default never changes the verified workspace kind or grants authority; hospital scope remains an explicit option only in hospital workspaces.

## Hospital browser fixture prerequisite

Hosted run 47524013291 on the original source head failed hospital assignment
browser discovery after the Staff page correctly withheld controls for unverified
workspace context. The isolated hospital fixture had no retained initial
onboarding audit anchor. Seed the existing canonical registration in that
fixture only, after asserting the real owner returns 503 without it. Require
200, no-store and the exact hospital/tenant/actor context for both browser actors;
assert the same real Global API response in the browser before discovery. Keep
proposal/decision response-loss recovery and all scope assertions intact. This
changes test setup only; production authorization and unknown-context refusal
remain unchanged. Hosted current-head rerun is required before readiness.
