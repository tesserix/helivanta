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
