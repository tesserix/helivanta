# 02 — Medicine identity and formulary

[Pharmacy atlas](README.md) · [Epic #1990](https://github.com/tesserix/helivanta/issues/1990) · [Closure #2012](https://github.com/tesserix/helivanta/issues/2012)

Baseline: `d770e492`, 5 December 2026. This document describes verified source
foundations and the remaining complete business journey. Source presence is not
hosted, deployed, licensed, pharmacy-reviewed or end-to-end acceptance evidence.

![Medicine identity and formulary: journey, owners, dataset and API boundaries](medicine-identity-formulary.svg)

[Full diagram](medicine-identity-formulary.svg) ·
[tldraw page](https://www.tldraw.com/f/KQmhYndo8qv7HvqGWyRsO?d=v0.0.1468.857.Jl4ooTUMg0btLbXNkP2vu) ·
[editable technical handoff](https://www.tldraw.com/f/KQmhYndo8qv7HvqGWyRsO?d=v-1165.-1108.4253.2483.DdI8GVNcMYX2Yy7R82C1q) ·
[Technical specification](../../superpowers/specs/2026-12-05-medicine-identity-formulary.md) ·
[Implementation and acceptance plan](../../superpowers/plans/2026-12-05-medicine-identity-formulary.md)

The tldraw page contains the rendered diagram as an image with an accessible
description, visually verified on 5 December 2026. The committed SVG above is the
editable diagram source; the overview page does not contain individual editable
shapes for each card. Update the source and board snapshot together.

## Where it fits

Subdomain 01 establishes the verified tenant, pharmacy, exact outlet/premise,
current assignment and operating authority. Subdomain 02 establishes **which
medicine and pack version an actor means**, its exact unit basis, and the
approved local use of that reference. It feeds procurement (03), receiving (04),
inventory (05), transfers (06), storage (07), prescription intake (09),
verification (10), dispensing (11), hospital supply (12), charges (13),
reconciliation (14), recalls (15) and safety (16). Identity alone authorizes none
of those acts.

India is the existing implemented country boundary, not approval of every Indian
state/service policy. Independent retail and chains use exact outlet scope;
hospital OPD/IPD/satellite users additionally need the applicable current hospital,
department and employment authority. Public/private funding or hospital ownership
does not change canonical medicine identity. Different approved formularies may
select or restrict the same reference without editing it.

## User journey and recovery

| Step                         | Actor and task                                                                                                                                        | Durable outcome / safe failure                                                                                                                          | Owning story                    |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------- |
| 1. Acquire source            | Procurement and responsible pharmacist establish Indian coverage, source version, licence, retention, automated access and redistribution rights      | Named approval evidence; no scraping or clinical defaults when missing                                                                                  | #476, #1683                     |
| 2. Stage and review          | Steward stages canonical release; independent approver checks exact retained bytes, effective dates, classifications and source                       | Sealed staged release → published or rejected; duplicate checksum recovers original; no self-approval                                                   | #476                            |
| 3. Find and compare          | Pharmacist searches brand, ingredient, strength, form or barcode in the current outlet context                                                        | Explicit manufacturer, ingredient strengths/denominators, form, route, pack, issue unit and source version; ambiguous results need deliberate selection | #159, #1683                     |
| 4. Adopt one pack            | Outlet editor selects exact product/formulation versions and enters permitted commercial fields                                                       | Immutable source link plus outlet record; recheck publication through commit; same command replays, changed content conflicts                           | #1683                           |
| 5. Import existing formulary | Consultant uploads bounded private CSV/XLSX, maps columns, validates and resolves ambiguous rows                                                      | Durable row-level preview; no catalogue/stock effects during dry run; duplicate local codes and pack discrepancies stay visible                         | #619                            |
| 6. Review and commit         | Qualified pharmacist resolves classification concerns; separately authorized reviewer signs off/commits the exact reviewed input                      | Sign-off binds file, mapping, source versions and decisions; stale review invalidates commit; row effects and receipts recover after interruption       | #619                            |
| 7. Govern local use          | Authorized formulary reviewer records preferred/restricted/not-stocked policy and effective dates; configuration owner maintains categories/templates | Versioned policy with actor/reason and explicit scope; restrictions do not rewrite source identity, stock or historical orders                          | #159, #476, #988                |
| 8. Use downstream            | Owner of procurement, receiving, prescribing or dispensing revalidates its current authority and medicine/policy eligibility                          | Owner-specific accepted operation and acknowledgement, or explicit refusal/unavailable state; catalogue add is not dispensing approval                  | #476, #2012 and consumer owners |
| 9. Handle change             | Source steward publishes a new classification/status version; local reviewer resolves affected use                                                    | History retains original versions; current unsafe supply is denied; newer pack/unit basis never reinterprets existing stock                             | #476, #1683, #2012              |

The UI must distinguish empty approved catalogue, valid no-match, insufficient
scope, unavailable owner, stale selection, pending review, rejected rows and an
unknown command result. On an account/outlet switch, hide old private results and
invalidate in-flight responses. On timeout, recover the original command before
offering a new effect. Preserve field values on recoverable errors; announce
errors, restore focus and make comparisons usable on narrow screens and keyboard.

## Records and ownership

| Record                                                 | Single owner / canonical source                                                                                                        | Consumer meaning                                                                                                       |
| ------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Molecule and coded composition                         | `drugmaster`; `release.go`, immutable release tables                                                                                   | Stable identity; never match by brand alone                                                                            |
| Formulation version                                    | `drugmaster`; ingredient decimal values/units and optional denominator, form, route, classification, NDPS and teleconsult flag         | Prescriptions retain exact version; missing safety data is unavailable, never OTC/false                                |
| Branded pack version                                   | `drugmaster`; brand, manufacturer, formulation, pack size, issue unit, GTIN, HSN, effective date/status                                | Pack and issue unit remain distinct; GTIN validates and normalizes to GTIN-14                                          |
| Release and review evidence                            | `drugmaster`; sealed file checksum/provenance, staged/decision actor, publication sequence                                             | Independent custody and qualified source review remain operational prerequisites                                       |
| Outlet product and revisions                           | `pharmacy_catalogue_products` / revisions; `contracts/pharmacy.json` plus `contracts/stock-products.json` for source projection/import | Local identity/commercial revision with immutable exact source link; no second shared medicine master                  |
| Local formulary decision                               | Proposed pharmacy-owned scoped/effective/versioned policy                                                                              | Preferred/not-stocked selection differs from an enforceable clinical restriction; policy cannot loosen source controls |
| Import batch/mapping/rows/decisions/receipts           | Proposed pharmacy-owned private tenant/outlet records                                                                                  | Original file/row lineage, matching evidence, review state and reconciled effects                                      |
| Category/discount/template/indent configuration        | Pharmacy owner, existing category and related contracts; missing #988 scope remains proposed                                           | Configuration versions cannot silently modify issued transactions or create stock                                      |
| Batch, quantity, location, supplier and purchase facts | Pharmacy or SupplyConnect inventory/procurement owner                                                                                  | Never stored as medicine-master stock facts                                                                            |
| Prescription, verification, administration and charges | Clinical, pharmacy and billing owners respectively                                                                                     | Separate authorized acts with original medicine/policy references                                                      |

Clinical knowledge requested by #476 (allergy classes, interaction pairs,
dose constraints, substitution groups) remains in scope and unfinished. It needs
licensed per-record provenance, effective versions and qualified review. An empty
knowledge set does not mean no allergy, interaction or dose risk. This document
supplies no dose, equivalence, tax rate or legal drug classification.

## Current APIs versus proposed contracts

All application business requests use Global API. The backend paths below are
`/v1/...`; the browser proxy is not another public product authority.

Let `O = /v1/pharmacy/pharmacies/{pharmacy}/outlets/{outlet}`.

| Status   | Operation                                                                               | Current semantics / remaining work                                                                                                                                                                        |
| -------- | --------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Existing | `GET /v1/drugmaster/search?q=&form=&class=`                                             | Bounded formulation typeahead, brand/ingredient prefix candidates and confusable-result metadata; not full fuzzy or outlet-ranked search                                                                  |
| Existing | `GET /v1/drugmaster/formulations/{id}?at=`                                              | Published formulation at India calendar date; before first version is 404                                                                                                                                 |
| Existing | `GET /v1/drugmaster/products/{id}` and `/products/by-gtin/{gtin}`                       | Published pack including non-active status; read does not grant supply                                                                                                                                    |
| Existing | `GET /v1/drugmaster/products/by-gtin/{gtin}/stock-reference`                            | Purpose-limited current stock reference under its separate permission                                                                                                                                     |
| Existing | `GET O/catalogue/drugmaster`                                                            | Up to 20 current active packs; explicit prefix/similar mode or exact GTIN, canonical form/strength/denominator filters, actual mode and truncation metadata; read permission plus current outlet access   |
| Existing | `PUT O/catalogue/products/{id}/from-drugmaster`                                         | Strict product/formulation versions, INR MRP and optional local SKU; optional expected tenant/subject assertions; write permission/editor; immutable receipt replay; publication lock spans outlet commit |
| Existing | `PUT/GET O/catalogue/products/{id}`, product lists/revisions and barcode links          | Local catalogue commands retain source identity; no generic replacement of a linked product                                                                                                               |
| Proposed | Scoped formulary policy read/change/history                                             | Versioned preferred/restricted/not-stocked semantics, effective date, independent authority where required and write-time consumer enforcement                                                            |
| Proposed | Catalogue-import upload/mapping/validate/row-resolution/sign-off/commit/recovery/report | #619 journey; current routes, auth model and canonical Go/Zod schema must be implemented before publishing an API promise                                                                                 |
| Proposed | Clinical knowledge and in-app stewardship                                               | #476 remaining slices, platform-level steward authority and exact licensed content contract; no existing app write route claimed                                                                          |

Current import returns 200 for success/replay; bad fields 400; invisible scope 404;
missing route permission 403; stale/ineligible source or conflicting command 409;
unavailable catalogue 503 `catalogue_unavailable`. Adoption rejects a provided wrong,
empty or repeated actor expectation with 409 `session_changed`, before outlet
authorization or effects; matching expectations do not authorize the caller.
Headerless legacy callers keep their existing contract. Other catalogue errors keep the
owning handler's contract. See [operations](../../drugmaster.md),
[HTTP conventions](../../api/http-contract.md),
[Global API boundary](../../api/global-connector.md) and
[technical contract decisions](../../superpowers/specs/2026-12-05-medicine-identity-formulary.md).

The pack-comparison candidate in PR #2051 displays the source's structured
ingredient strengths and concentration denominators, dose form and route beside
each search choice before selection. Screen-reader descriptions bind those facts
to the corresponding choice, and long choice labels can wrap. It uses the current
source payload without calculating dose, converting units or changing import
identity. Hosted final-head and browser acceptance remain separate evidence.

`e2e/tests/medicine-pack-identity.spec.ts` exercises desktop and 390px layouts,
same-brand pack/manufacturer distinction, exact combination/concentration facts,
accessible choice descriptions, keyboard selection, the version-pinned import
request, and a separate owner API read of the retained source snapshot and issue
units. Its packs are explicitly synthetic additions to the existing owner-staged
clinical browser fixture, not a licensed medicine dataset. This is test coverage
in source until the exact hosted revision executes it successfully.

PR #2053 adds a server-side candidate for optional form and exact
strength/unit/denominator filters on the existing search route. The canonical
query model and existing source vocabularies derive from
`contracts/stock-products.json`. Filters apply to the current formulation before
the result bound, and an ingredient-name query cannot borrow another ingredient's
strength or denominator. The detailed proposed wire and precision contract is in
the technical specification. The first real Global API assertion failed with
400 instead of 200 before implementation (run `47519654164`, job `145672907192`).
The UI candidate now includes canonical form/unit choices, exact decimal fields,
value/unit-pair and positivity errors, and hides previous results/selection while
the edited draft differs from the submitted query. Component coverage includes
correcting incomplete filters without sending invalid requests. The desktop and
390px browser cases now verify the actual filtered API response excludes a
different-form pack, no product is created by
search, and exactly one selected pack is retained by the owner after adoption.
Exact-filter, similar-spelling, runtime-reader plan and local-code slices merged
in native stack #2060 into main `64f07008`. Each final PR head passed all five
required hosted checks. The integrated browser suite passed 137 main scenarios
and idle/renewal phases, including the four desktop/mobile pack/code cases; one
opt-in live-issuer security-key scenario was skipped on the isolated origin.
Synthetic executions do not establish licensed data rights, production latency,
full account-switch acceptance, formulary governance or linked-story closure.

## Adoption recovery (#2072)

The recovery continuation freezes one validated request path, JSON body and
verified tenant/subject expectations before sending it through the Global API.
Pending and uncertain additions lock search, selection, local code and MRP.
Network failures, invalid success JSON and server/gateway errors do not establish
failure. Explicit retry resends the original command and recovers its immutable
first receipt; a later refusal cannot erase a previously uncertain outcome.

A definite first refusal (400/401/403/404/409/413/415/422) permits correction and a
new command. Actor, tenant, pharmacy or outlet changes remount the picker, hide
its private draft and suppress old completion navigation. Leaving the form does
not cancel an in-flight command. This mounted-form slice does not provide durable
restart or bulk-import recovery and does not close `MI-04` or #619. No credentials,
private requests or pending commands are added to browser storage.

The owner reuses its existing actor-expectation guard; claims still come from
verified authentication, not headers. Current outlet-editor access, source
eligibility, publication locking and immutable first-receipt semantics remain
required. See the [source review and acceptance evidence](../../qa/2026-12-06-medicine-adoption-recovery.md).
Current-head acceptance is recorded in PR #2072; no production rollout or
migration is part of this continuation.

## Dataset contract and acquisition gate

Existing `ReleaseFile` is a strict **delta**, not a vendor response format. It
names country `IN`, source name/licence/version, molecules, formulations and
products. Source codes are stable identities; effective versions append rather
than mutate. Unknown fields, missing required safety booleans, invalid GTINs,
invalid units, incomplete denominators and unsupported values are rejected.
Commercial prices, stock and patient data do not belong in this source file.

The source procurement evidence must answer all of these before live release:

1. Coverage and identifier stability for Indian branded packs, multi-ingredient
   formulations, strengths including concentration denominators, form and route.
2. Rights to automated retrieval, private archive, local processing, display,
   downstream consumption and any redistribution; retention and termination rules.
3. Provenance/effective dates for classification, NDPS, teleconsult, HSN and
   recall/discontinuation; qualified reviewer and applicable state/service scope.
4. Update/freshness SLA, full versus delta semantics, corrections/tombstones,
   missing-field behavior, checksum/replay and identity collision policy.
5. Clinical-knowledge coverage and source versions for the remaining #476 scope;
   absent fields remain unavailable rather than filled from model memory.
6. Reviewed vendor-to-canonical mapping, size budget, private archive/backup,
   independent stewardship credentials and approved exact release/image revisions.

No vendor or licensed release has been supplied for this work. A read-only
production metadata probe on 6 December 2026 (Melbourne; 5 December UTC) found
zero published release rows under `hms_app`; the forced-RLS SELECT policy for
that role admits all rows whose status is `published`. This does not establish
whether staged/rejected content exists or validate source rights. The deployed
API image remained `7be6a403`; no publication, migration or rollout was performed.
Existing #1683 documentation also records the historical empty catalogue on
19 November. RxNorm/openFDA do not establish
complete Indian pack or regulatory coverage. Synthetic fixtures are for isolated
hosted tests only, visibly labelled, and cannot close licensed-content acceptance.

## Story completeness and evidence

| Story                       | Verified source foundation                                                                            | Work/evidence still required                                                                                                                                             |
| --------------------------- | ----------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| #159 Medicine catalogue     | Versioned outlet products, composition, categories, price and source import                           | Full search/matching, formulary policy/private-item scope, import, withdrawal and consumer acceptance; retain every original criterion                                   |
| #476 Drug master            | Immutable published references, independent release decisions, historical reads, source guards/events | Licensed/current content; clinical knowledge, substitution data, in-app stewardship and governed local status; current consuming-write gates and all original acceptance |
| #619 Catalogue import       | Reusable single-product command and platform import patterns                                          | Complete CSV/XLSX mapping/staging/review/commit/reconciliation UI/API/persistence and recovery, non-drug/private-item paths, real 5k-row hosted performance evidence     |
| #1683 Source integration    | Canonical HTTPS fetch/archive/stage, outlet picker, exact source import                               | Approved licensed Indian dataset, release custody/publication and complete live acceptance; no invented vendor adapter                                                   |
| #988 Pharmacy configuration | Categories, basic counter discounts/service charges                                                   | Full versioned category/discount/template/indent scope; pharmacy/finance decision on ambiguous precedence and acceptance                                                 |
| #2012 Closure               | This traceability foundation                                                                          | Supported-model UI → Global API → owner persistence → downstream acknowledgement, adverse/recovery evidence and qualified review                                         |

All six stories remain open. #988's broader financial/template work stays with
its original owner even when only part of it is a subdomain-02 dependency.
The implementation plan retains the full linked scope, not only the current routes.

## Hazards and acceptance invariants

- Wrong brand/strength/form/denominator/pack: show distinguishing fields, keep
  stable version references, reject ambiguous matches and verify exact units.
- Stale classification/recall: re-resolve at the consequential owner command;
  event delivery or a successful import cannot authorize old eligibility.
- Unsafe local override: canonical facts stay immutable; local decisions may not
  weaken source controls. Classification, professional policy and stock release
  are separate decisions, with current qualified authority.
- Lost/duplicated import: durable command/row receipts, source fingerprint,
  concurrency guards and recovery lookup; no stock or financial side effects.
- Cross-scope leak: verified tenant plus exact current outlet/resource authority;
  foreign tenant/outlet, revoked membership and account-switch tests.
- Misleading absence: unavailable source, clinical knowledge, audit or authority
  stays explicit; no fabricated no-risk, zero-stock or success state.

Responsible review roles: pharmacist/clinical owner for medicine meaning and
clinical restrictions; source/procurement/legal owner for licence and coverage;
pharmacy/finance for local commercial rules; IAM/security for actor authority;
owning consumers for write-time validation and acknowledgement.

Use IN-PH-01, 02, 03, 06 and 07 with the
[source register](../india/sources.md#medicines-and-supply).
No diagram, issue state, green fixture or catalogue permission constitutes a
professional licence, clinical approval or production activation.

The separate **02 Technical handoff — contracts & evidence** page contains native
editable text for owners, dataset rights, API/receipt boundaries, current PR
status, the proposed bulk-import journey and remaining acceptance gates. It was
visually verified after reopening; the original journey overview is preserved.
This handoff records in-review/proposed behavior explicitly and does not replace
the canonical contracts or establish a deployed/clinically approved integration.
