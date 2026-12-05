# Independent employer Staff and account identity

Unreleased candidate for supplier collaboration. Workforce owns the Staff directory and reviewed account links. SupplyConnect owns an independent supplier's legal organization and premises; PharmaConnect owns a pharmacy and its outlets. These records confer neither hospital employment nor clinical/professional authority.

## Sole-owner provisional account links — development candidate (#1965)

The accepted ADR-0044 D3 account-link path now also covers a single independent
pharmacy or supplier employer with no hospital and exactly one current owner.
It admits only the owner's proposal for another person's account, retaining
`single_owner_provisional` and presenting `provisional_active` at version 2.
An owner linking their own account remains on the strict pending path. Additional
employers, any hospital, two owners, or unverifiable topology do not qualify.

The IAM owner/source and Workforce topology gates remain locked through the
local command. Workforce rechecks exact employer kind/ID, Staff version, current
owner proof and expiry in its database guard. The link, admission, review-queue
notice, audit and outbox commit together. Admission does not create an operating
duty, professional registration, clinical policy or dispensing permission.

Existing proposal PUT/GET and command receipts remain authoritative. A second
independent person must approve or reject a provisional link; maker, linked
account and known aliases remain excluded. Rejection ends the active link, with
source/history retained. The owner/auditor inbox now returns optional
`employer_kind` (`hospital`, `pharmacy`, `supplier`); omission remains valid when
reading an older server. This is a compatible response addition from the
canonical `staff-governance.json`, not a copied wire model.

Candidate migrations are `0126_workforce_independent_provisional_links` and
`0066_iam_independent_link_reviews`. Existing source, authorization/audit failure,
RLS and immutable receipt guards remain required. No live migration or clinical
activation is implied by this source change.

## Ownership tree

```text
Verified tenant
├── Hospital employer → departments → hospital Staff/postings
│   └── hospital-owned recipient teams → independently accepted partner scope
├── Independent pharmacy employer (PharmaConnect pharmacy ID)
│   ├── private Workforce Staff directory
│   ├── reviewed Staff/account identity
│   └── outlet-scoped operating duties → PharmaConnect-owned stock
└── Independent supplier employer (owned SupplyConnect party ID)
    ├── private Workforce Staff directory
    ├── reviewed Staff/account identity
    └── premise-scoped operating duties → SupplyConnect-owned stock
```

The last operating-duty and partner-consumption edges require the remaining Shared IAM implementation. A directory access level or reviewed account identity is insufficient authority for them.

## Employer and directory

`PUT /v1/workforce/suppliers/{supplier}` registers a supplier employer from the current SupplyConnect-owned organization. The request is `{}`; callers cannot supply its name, ownership or country. `workforce.supplier.manage` is TenantAdmin-only by default and grants no operating permission. The registry row and initial caller's manager access commit atomically. Counterparties and foreign-owned IDs are refused.

The supplier family mirrors the pharmacy directory with a typed `supplier_id` in its wire DTOs:

| Method       | Path relative to `/v1/workforce/suppliers`       | Authority                                                                   |
| ------------ | ------------------------------------------------ | --------------------------------------------------------------------------- |
| GET          | empty                                            | current tenant membership; bounded discovery of caller-accessible employers |
| GET / PUT    | `/{supplier}`                                    | `workforce.supplier.manage`; current owner registration checks on creation  |
| PUT / DELETE | `/{supplier}/access/{subject}`                   | `workforce.supplier.manage`; typed employer                                 |
| GET          | `/{supplier}/staff`                              | private reader/manager; bounded keyset page                                 |
| GET / PUT    | `/{supplier}/staff/{staff}?directory_context=v1` | private reader/manager for GET, current manager for PUT                     |

Staff updates require `expected_version` and `directory_context_version:v1`. Supplier records cannot enter hospital/pharmacy route families. Hospital child workflows, including clinical employment, payroll and professional credential review, remain unavailable under an independent supplier root.

## Reviewed account links

The following paths are relative to `/v1/workforce/{suppliers|pharmacies}/{employer}/staff/{staff}/account-links`. Proposal, withdrawal and revocation keep their separate manage permission and current private manager access. Manage defaults to supplier owner/admin and pharmacy owner; TenantAdmin remains implicit.

Approval/rejection now requires current `GovernanceAccountLinkReview` authority from IAM: an actual current tenant owner membership or an effective independently governed account-link reviewer grant for that exact employer. Coarse review permissions and private manager rows cannot substitute for that source. The managed governance role receives coarse hospital/independent review admission only; the owner enforces the source again under locks. Existing supplier/pharmacy role defaults are coarse admission, so non-owner reviewers require a governance grant before rollout.

A governance reviewer needs no fabricated employment or directory manager row. Review/read purpose exposes the selected Staff member's link records, plus private actor/maker alias relations needed by independence checks. It cannot edit Staff, create links or update another link. Retained reads still require current source or separately authorized private manage access. Missing source returns 403; unavailable source dependencies return 503. Refreshed identity, current tenant membership and expected tenant/subject headers remain required. These rights confer no physical operating, professional or clinical authority.

| Method    | Path                         | Result                                                                             |
| --------- | ---------------------------- | ---------------------------------------------------------------------------------- |
| GET       | empty                        | bounded private page of typed link views                                           |
| PUT       | `/{link}`                    | proposal bound to exact Staff version, target account membership, reason and maker |
| GET       | `/{link}`                    | current retained link state and its original Staff basis                           |
| GET       | `/{link}/proposal-receipt`   | immutable proposal receipt reconstructed from retained source facts                |
| PUT / GET | `/{link}/commands/{command}` | independent review/change and exact actor-bound command recovery                   |

Link and command IDs are UUIDv7. Proposal input is `{expected_staff_version, subject, reason}`. Command input is `{expected_version, decision, reason}`; decisions are `approve`, `reject`, `withdraw` and `revoke`. Review requires the review permission; withdrawal/revocation requires manage. The maker, target account and known historically approved aliases of the same Staff cannot supply independent review. Only the maker withdraws a pending proposal.

The lifecycle is `pending → active|rejected|withdrawn|revoked`, followed by `active → revoked`. Staff inactivation revokes pending/active links atomically. A new approval must still match the original Staff version. A directory edit invalidates that identity basis for operating consumers even when the historical link still says active. Reactivating Staff or relinking never restores an old assignment basis.

Creation answers 201; identical actor/intent retry answers 200. Changed intent, stale versions and independence violations answer 409. Out-of-scope resources answer 404, missing action permission 403, and unavailable current identity/authorization 503. Reads remain audited and require current authority. Immutable proposal/command recovery survives later target membership removal, link revocation or Staff edits; recovery grants no new authority. Audit/outbox failure rolls back the associated link/history/command changes. Identical decision PUT replay, like GET recovery, requires a transactional receipt-read audit before disclosure. If that audit fails, the existing database-error response contains no private receipt; after recovery, the original command ID returns its unchanged actor, intent and result. This does not re-authorize a new decision or revive a revoked source.

Independent link changes publish `helivanta.in.workforce.independent_login_link_changed.v1`, carrying employer kind/ID, Staff/link IDs, status and version only. Hospital links preserve their existing event contract. An independent employer ID is never published as a hospital ID.

## Internal current identity boundary

`CurrentIndependentStaffGuard` returns only Staff ID/version and reviewed link ID/version, within an existing guarded tenant command. It checks the immutable employer kind, current active Staff, exact Staff basis and current active reviewed account link. It locks the source through the consumer's commit and restores private database purpose settings before invoking the consumer. The boundary requires an attributable caller and records sensitive source use in Workforce audit.

This reference is source evidence. The consumer must separately enforce current Shared IAM duty, exact source location, credential/membership epochs, legal operating scope, applicable licence/qualification and reviewed activity/category policy. It cannot satisfy `CurrentStaffActorGuard` or a hospital clinical employment generation.

## Retained observation independence candidate

`authz.IndependentStaffHistoryGuard` is a separate, callback-only source fact for
reviewing an already accepted nonclinical observation. PharmaConnect's reviewed
Stocktake consumer separately holds current IAM review authority and supplies its
verified reviewer scope/current source reference plus a retained
`IndependentStaffObservation` (subject and exact Staff/link reference). This
interface grants no operating permission and exposes no directory or link history.

Workforce rechecks the current reviewer and exact expected source, holds the
existing employer identity lock, verifies the participant's exact historically
active link version and immutable Staff/version/subject binding, and excludes
same-Staff and historically shared-account aliases. Retired participant accounts
remain historical facts; they receive no restored access. Missing or inconsistent
history refuses, unavailable source/audit refuses, and callback failure rolls back
source-use audits with the product command. Current reviewer changes still cut
off the action. Private source settings are restored before invoking the callback.

The implementation uses the existing owner-only source purposes, immutable link
history and subject discovery index; no Workforce DDL or new client endpoint is
introduced. Consumers page their own immutable participant evidence rather than
query Workforce tables or copy its history. Native Workforce and actual Global
API/IAM acceptance are under development; this candidate is not activated.

## Canonical inputs and release boundary

[workforce-establishments.json](../../contracts/workforce-establishments.json) derives supplier directory models from the existing canonical pharmacy directory fields. [workforce-independent-identity.json](../../contracts/workforce-independent-identity.json) declares typed independent identity envelopes and derives common link fields/statuses from [workforce-login-links.json](../../contracts/workforce-login-links.json). Run `node scripts/generate-workforce-establishments.mjs` and `node scripts/generate-workforce-independent-identity.mjs`; each supports `--check`.

Candidate Workforce migrations are `0093_workforce_supplier_staff` and `0094_workforce_independent_identity`. They are forward-only expansions, with hospital generation and lifecycle protections retained. Production release needs the exact reviewed migration/image set and Kargo promotion approval. This document does not activate a real organization, licence, recipient grant or trade policy.

## Governed review provenance candidate

Unreleased migration `0103_workforce_login_review_authority` applies selected-resource
RLS purposes to hospital and independent links. Each new governed approval/rejection
retains an immutable `workforce_login_link_authorities` row linked to the exact
history version: employer kind/ID, target Staff version, actor, original session
times, owner/grant source, source version, membership epoch and owner count.
Owner source IDs are actual IAM owner-membership IDs; no Staff actor is invented.
Workforce retains references to IAM authority without querying or owning IAM tables.
History, source evidence, audit, independent command receipts and outbox changes
commit or roll back together. Known historical actor/target/maker aliases remain
excluded from independent review, including hospital links.

Current review commands refuse a missing provenance table or inactive recording
trigger with 503, so an old schema cannot report a governed approval without its
retained source evidence. Historical migration fixtures are prepared explicitly
under their old owner rules; they do not manufacture modern governance proof.

Public wire models and event payloads remain unchanged. Canonical generators do
not add private provenance to v1 responses. Focused Workforce/gateway fixtures use
an explicit IAM protocol double; bootstrap acceptance uses the actual IAM grant
and owner guards, FGA membership, PharmaConnect/SupplyConnect owner APIs and
Workforce employer registration. The independent Stocktake consumer passed core
history/command, focused read/failure and clean capacity acceptance. Hospital
admission and live acceptance remain separate gates. This evidence does not
establish first employment activation, unrelated consumers or live recipient
login.
