# Medicine adoption recovery — source review and acceptance

Scope: #2072, a continuation of #159/#1683/#2012 under #1990. The prior search,
pack, plan and local-code stack #2060 merged into main `64f07008`. This change
adds mounted-form recovery and an existing actor-expectation guard to adoption;
it does not complete restart recovery, bulk imports, clinical qualification,
licensed content or the 22-case supported-model acceptance.

## Ownership and command boundary

Drugmaster retains publication/version/fact ownership. Pharmacy retains the
private outlet product and immutable first-revision adoption receipt. The
registered route and `pharmacy.catalogue.write` permission are unchanged.
`importDrugProduct` now calls the existing `stockCommandScope` helper before
its unchanged editor transaction and source lookup. The helper checks optional
expected-subject assertions against verified authentication; tenant expectations
remain with `pharmacyPrincipal`. It neither selects an actor from a header nor
adds a grant. Missing optional assertions retain the legacy API contract.

Wrong, empty or repeated supplied subjects return 409 `session_changed` before
adoption. Matching expectations still fail for a reader or foreign tenant.
Source eligibility, held publication lock, outlet authorization and first-receipt
replay continue to run. Search code and read authorization do not change. The
two existing source-review records retain their authority kinds, resource scopes,
registered permissions and every remaining Staff/clinical/runtime obligation;
only their changed-file pins/rationales and adoption's direct guard pin change.

## Mounted UI behavior

One validated command freezes its resource ID/path, canonical JSON bytes and
verified tenant/subject expectations. Pending/uncertain fields are locked,
including MRP. Explicit retry uses that original command. Initial definite
refusals permit correction; once uncertain, even a later refusal retains the
original. Unknown outcomes never display success. The alert explains that
leaving does not cancel the command.

The picker is keyed by actor/tenant/pharmacy/outlet and ignores old completion
callbacks after unmount. The catalogue pane also remounts on actor change. No
persistent browser request or credential storage is introduced. In-memory
mutation retention is bounded to the mounted picker; durable restart, bulk
row receipts and reconciliation remain separate open work.

## Observed red evidence

- UI job 145801854991/run 47560953241 at `5b865dce`: six failures demonstrate
  editable pending MRP, missing original-command retry after network/gateway
  uncertainty and retained old state across actor/tenant/outlet changes. The
  existing cases and definite-refusal correction case passed (24 pass, 6 fail).
- Real Global API job 145809150512/run 47563230281 at `4ae36f2a`: wrong, empty
  and repeated subject expectations returned 200 and adopted a synthetic outlet
  product instead of 409. Wrong/repeated tenant cases already passed. Each case
  has an isolated outlet to avoid a prior adoption masking a missing guard.

These are synthetic hosted fixtures; no live hospital data or production
migration was used. Only formatting, generation/static checks and source review
ran locally; no local build, behavioral test, application, database or container
runtime was started.

## Required acceptance and limits

PR #2072 records the current-head run/job links and actual log review. Acceptance
requires the full picker/catalogue suite, typechecks/lint, real Global API actor
mismatch/no-effect and ordinary authorization cases, owner/wire/migration suites,
and unchanged publication/RLS/performance boundaries. The browser case must let
the real owner commit, lose the response, verify persistence directly and retry
the same command to recover one receipt. Protected checks remain mandatory.

Hosted fixtures do not prove live Zitadel sign-in, licensed Indian source rights,
qualified clinical approval, full restart/import recovery or production/p95
performance. No source-review pin or passing check waives those obligations.
