# Medicine catalogue source review — 5 December 2026

Scope: #159/#1683 outlet source search and version-pinned adoption, within
subdomain 02 and epic #1990. This is source classification, not live acceptance.

## Exact-search review

The existing GET `/v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/drugmaster`
retains `pharmacy.catalogue.read`. `catalogueScope`, `pharmacyPrincipal`,
`transaction` and `outletAccess` still require the verified tenant and the exact
pharmacy/outlet before resolving the published reference. Parsing the optional
form/strength/denominator filters occurs after that guard. Unknown, repeated,
empty, incomplete or unsupported filters are refused. Bound values remain SQL
parameters. The source owns matching and current published composition; one
ingredient cannot borrow another's strength or denominator. Search creates no
catalogue, stock, prescription, policy or financial effect.

The PUT `/catalogue/products/:id/from-drugmaster` retains
`pharmacy.catalogue.write` and the current outlet editor grant. Its command,
immutable first-revision replay, changed-content conflict and version-pinned
identity are unchanged. Current published product/formulation authority stays
locked through the existing outlet commit callback; clients cannot provide
source identity fields or legal classifications as authority.

The two source-review records keep their `mixed` classification, resource scope,
registered permissions and all remaining obligations. Only the changed source
pins and their rationale are refreshed. No route, role, release capability,
reviewed Staff employment or professional authority is created by this review.

## Evidence and limits

Exact-search focused run 47526180707 passed at `2fec8401`: the real Global API
owner-persistence/race case, complete drugmaster suite, stock-reference wire
models, contractdocs checks, 16 catalogue tests, five shared-select tests and
affected type/lint checks. Logs and restored caches were inspected. Those are
pre-ledger-fix results; the new head still requires its hosted checks. The broad
web check had passed all 15 inventory-verifier tests and then correctly refused
the old handler pins; no check is disabled or relaxed here.

Current deployed-revision acceptance, employment enforcement, professional and
dispensing authority, licensed-content rights/publication, clinical review and
supported-model end-to-end evidence remain open. Do not activate or close the
stories from this source-review ledger.

## Similar-name and migration review

Explicit similar-name mode and response mode/truncation metadata retain the same
GET registration and current outlet read guard. Default prefix search remains
explicit; valid GTINs remain exact. The source rechecks current published names,
keeps matching strength and denominator on the same ingredient, bounds output to
20 and confines trigram settings to its read transaction. Search metadata does
not become part of immutable medicine identity.

Adoption still requires one exact current active source version/formulation and
holds the existing publication lock through the authorized outlet commit. The
extra fetched search row only detects truncation; it cannot admit multiple
versions into that callback. Import command, editor grant and immutable replay
remain unchanged. The stock-reference route/handler and its minimized published
projection are unchanged; its module source only adds extension/index migrations.

The three affected records retain their classifications, scopes, permissions and
remaining obligations. The additive public extension and concurrent GIN indexes
confer no app role, grant or operating authority. A named live migration approval
and deployment/runtime evidence remain separate gates. Source run
47528267329/job 145699542388 passed the API/persistence and full source suites at
`7c5178b2`; later UI, session-failure and migration fixture changes still require
fresh exact-head validation.

## Pooled-reader failure fixture

Native-head source job 145710632589 in run 47531866074 passed the Global API
owner-persistence/race case and all other drugmaster checks, but correctly
rejected the session test's ineffective failure setup: revoking execution from
PUBLIC did not make the read fail. The fixture now revokes SELECT on its own
scratch `drugmaster_product_versions` table from `hms_app` and asserts the
privilege is actually absent before expecting an unavailable read. It then
checks restoration on the same pooled backend PID. The successful-read setting
restoration already passed. This fixture changes no live grants, runtime roles,
source policy or production behavior; fresh exact-head hosted validation remains
required.

## Hosted contract generation

Contract-doc job 145710635296 in run 47531866646 ran both canonical Go
contractdocs commands successfully and retained artifact 15938646253 before
correctly failing the committed-output drift gate. Its checkout
`c828747b32bdc38d19e82973b32fad2011628472` has the same backend generator inputs as
`12943544` after excluding Go test files, verified against the fetched commit.
The retained README, inventory and event-payload outputs are copied unchanged.
Only the two append-only drugmaster migration registrations/concurrent GIN
metadata differ; routes, permissions and event payloads do not. The dependent
source ledger is regenerated for this registry snapshot. No local Go build or
live migration was run, and fresh exact-head hosted checks remain required.

## Published-key performance continuation

Hosted source job 145726376028 measured the runtime application's forced-RLS
similarity query scanning 100,000 product versions; the existing approver used
the trigram index for the same SQL. This is the failing performance regression
for the continuation. New publication/ACL/upgrade regressions were committed
before implementation and remain pending hosted execution; no security-test
passing claim is made from inspection or from the plan failure.

Only approximate candidate lookup now uses source-owned published key/ID tables.
Protected owner queries still recheck current names, active status, effective
versions, exact form and same-ingredient strength before the output bound.
Default prefix and exact GTIN paths retain their existing candidates. The source
lock, exact outlet editor, version-pinned adoption and immutable replay bodies
are unchanged. The source module's routes and permissions are unchanged.

Invoker-rights publication triggers populate only actual published product keys
and molecules used by published ingredients. Inserts validate exact canonical
source keys; application/stager writes are denied, and updates/deletes/truncation
are forbidden. Rollback includes both publication and keys. Backfill uses only
already published facts, with temporary migration-owner read policies removed
in the same transaction. No authoritative RLS, role or leakproof flag changes.
The plan regression retains the original 1,000-tuple owner bound and additionally
applies it to the derived product-key table; it cannot pass by moving a full scan.

Fetched main still contains only shipped drugmaster migrations 0001–0003.
Those files/registrations remain unchanged. Unmerged draft 0005 is reconciled to
create/backfill the published-key tables, and draft 0006 builds their GIN indexes
concurrently, replacing the ineffective draft raw-table GIN targets before the
similarity PR can merge. No production migration has been run or authorized.
Hosted contract generation must refresh the registered migration metadata.

The same three source-review records retain their classifications, scopes,
permissions and remaining obligations. Updated pins cover the module's migration
registration and the unchanged adoption guard's whole file. These changes confer
no Staff employment, professional, clinical or licensed-content authority.
Full reader-plan, publication/rollback/backfill, Global API and browser evidence,
required checks and complete supported-model acceptance remain open.

The first hosted projection run (47542598034/job 145744007089) stopped at the
schema audit, before API assertions: the two new global tables were not in the
explicit tenantless reference list. They are now classified by exact table name,
with the same global published-reference rationale as their owners. The audit
implementation and unrelated table checks are unchanged; declaring either table
as a directed tenant-write destination remains refused by the existing checker.
Both projections also enable and force RLS, preserving the existing all-catalogue
invariant. Published-key reads have a true policy because every stored row is
already published; only the existing approver has an insert policy and the
canonical-source insert guards still apply. The migration owner's temporary
projection backfill policies are removed in the same transaction. The catalogue
read-only test now checks all nine tables, retaining every forced-RLS and app
SELECT-only assertion. Fresh hosted execution is still required.

Projection contract generation ran successfully in job 145749756799/run
47544433752 before its committed-output gate refused the expected migration
metadata drift. Artifact 15942997647 is copied unchanged. Its actual checkout
`e49a5c3bbd67721292da896aa591bca825389a46` has byte-identical non-test backend
generator inputs to native parent head `0dda9d4d`; the published-search SQL digest
also matches the generated 0005 entry. Only Drugmaster migration metadata changes
in the registry; event payload output is byte-identical. The source ledger's
registry digest is regenerated, retaining all review records and obligations.
Fresh hosted no-drift verification and runtime acceptance remain required.

## Reuse the selected current version

After the schema correction, parent source job 145749756634/run 47544433752
passed the real Global API, complete source suite and stock-reference wire tests.
Child job 145749656801/run 47544402572 additionally passed publication/rollback,
rejected-key/write denial, directed-write classification, upgrade/backfill and
the nine-table forced-RLS/SELECT-only assertions. Its similar-brand plan passed
in 17.916 ms; similar ingredient returned bounded output in 59.075 ms but still
failed the unchanged work bound. The actual plan hashes all 100,000 active
`drugmaster_product_versions` rows for the redundant outer `pv` join. The
published-key candidate lookup itself is indexed and bounded. These are single
synthetic observations, not production or p95 acceptance.

The shared current-product query now also selects that same version's internal
release ID and search key. Catalogue output, status/name checks and ranking reuse
those facts, removing the second version-table join. The date/sequence selection,
publication policies, exact version, active status, ingredient filters, editor,
publication lock and immutable receipt conditions remain the same. Product and
stock-reference response structs are unchanged; the extra internal columns do
not become response fields. The three affected reviews additionally pin this
direct shared-query dependency, retaining all remaining obligations. Fresh
runtime-reader plans and all source/API/wire checks remain required; no planner
flags, role/policy changes, candidate caps or weaker assertions are introduced.

## 2026-12-07 template continuation (observations in UTC on December 6)

The template APIs and reader/editor panels remain classified `unreleased`.
Canonical inputs consulted are `contracts/pharmacy.json`,
`contracts/stock-products.json` and `contracts/release-capabilities.json`; the
medicine identity specification records the current source, revision and recovery
contract. No live availability value or qualified clinical/operating policy was
changed. Template creation/revision remains administrative intent, with exact
local item or canonical formulation versions and inventory quantities.

The shared Pharmacy principal now checks an optional expected subject after the
verified tenant, including when a matching expected tenant is supplied. Local
and published catalogue lookups use this guard. Immutable template recovery binds
the current outlet, original command/template, actor, expected version and digest
of the complete normalized intent. Browser storage retains only the scoped opaque
reference and hash; drafts and chosen descriptions stay in memory. Source-scope
refusal hides the workspace, and late unmounted results preserve recovery refs.
Generic choices preserve composition/form/route and require explicit issue units;
no branded adoption, pack conversion or clinical equivalence is inferred.

Validation actually obtained:

- [47650157699](https://github.com/tesserix/helivanta/actions/runs/47650157699):
  account-source refusal and existing owner persistence/replay/race checks passed
  at `040666fb1643d6d40a0aa795e46bfd23f6884809`.
- [47651759313](https://github.com/tesserix/helivanta/actions/runs/47651759313):
  all seven focused medicine jobs passed at
  `242bed7dc55c867c27f96b523e9673ca0a05f3b1`, including owner/race, singleton versus
  paginated registration, published source/Global API, migration, generated
  metadata, SDK and shell checks. This run is separate from broad main CI.
- Local unit/component evidence used Node 26, while hosted validation pins Node
  24. The four template SDK/contract files passed 70 tests. The template editor,
  recovery hook, reader and existing catalogue checks passed; the separate
  workspace suite passed all 57 cases after correcting its missing canonical
  availability/dependency fixture. TypeScript no-emit checks and scoped ESLint
  passed. No local app, database, container runtime or application build ran.
- Earlier broad run
  [47646763721](https://github.com/tesserix/helivanta/actions/runs/47646763721)
  exposed two workspace fixture failures and the missing singleton route audit
  entries. The failures remain in that run; source corrections do not turn it
  into a pass. Broad validation of the later revisions remains separately due.
- Release
  [47650705330](https://github.com/tesserix/helivanta/actions/runs/47650705330)
  selected exact signed revision `040666fb1643d6d40a0aa795e46bfd23f6884809`.
  Read-only runtime observation verified API, Global API and shell on that
  revision with observed generations current and 2/2 updated, ready and available
  replicas; its migration job succeeded. Editor release
  [47651977444](https://github.com/tesserix/helivanta/actions/runs/47651977444)
  succeeded for `242bed7d`; its running rollout was still under observation.

The native runtime's old stage detector missed the actual Makefile migration
and seed invocations, so `identity_bootstrap` alone did not identify the failed
operation. The detector now recognizes those commands and emits only fixed,
allowlisted failure categories. Seventeen privacy/runtime-policy tests passed;
[47652154232](https://github.com/tesserix/helivanta/actions/runs/47652154232)
retries native acceptance with the corrected detector. This is diagnostic work,
not evidence that the native failure is fixed. Native identity, browser/mobile,
restart/recovery and template-consuming workflows remain unverified, alongside
licensed current Indian source rights and qualified domain policies. Domains 01
and 02 and their acceptance epics remain open.
