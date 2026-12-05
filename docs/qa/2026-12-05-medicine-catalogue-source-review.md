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
