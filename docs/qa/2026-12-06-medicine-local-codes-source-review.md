# Local medicine-code source review — 6 December 2026

Scope: #159/#619 and draft #2069 under epic #1990. This is source review,
not clinical, deployed-revision or full import acceptance.

The existing version-pinned adoption command adds optional `sku` in canonical
`contracts/stock-products.json`. It is an outlet-owned local item code; the
source product/formulation identities and facts do not change. Null/omitted
input retains the existing automatic DM-{product-id} code. A supplied value is
trimmed/uppercased and checked against the existing 1–40 ASCII-character SKU
rule; empty/invalid values are refused. Case/whitespace normalization is part of
the command, not a new matching or drug-equivalence rule.

The preflight and commit still require the current exact outlet editor. The
source publication lock remains held through the owner commit. The first
revision's normalized SKU joins the existing version, formulation, currency and
MRP replay comparison: same normalized command recovers the original receipt;
changed content conflicts even after commercial edits, recall or source refresh.
The existing outlet SKU uniqueness constraint remains authoritative. There is
no new route, grant, migration, classification, stock or clinical action.

The shared SKU regex literal moves into the canonical generator. Its bytes are
identical to the previous private pattern; registry, inventory and catalogue
normalization/authorization behavior is unchanged. The 18 affected source-review
records retain their authority kind, resource scope, permissions and all
remaining requirements. The catalogue source read handler is unchanged. Refreshing
a whole-file hash does not establish reviewed Staff or professional authority.

## Evidence and limits

Regression-first Global API job 145710635068 in run 47531866646 failed exactly at
the first valid local-SKU adoption: expected 200, actual 400 invalid_request.
That happened after the existing source search/filter checks passed. The source
implementation now accepts and normalizes the optional code, compares immutable
receipts and retains automatic-code compatibility. Added API assertions cover
normalization replay, invalid codes/no effect, changed/omitted custom codes,
SKU collision across different source versions, and null/omitted defaults.
Their passing results remain pending. Hosted component job 145733364929 in run
47539185256 then failed exactly because the optional local-code field was absent;
19 existing tests passed. The field is now implemented after deliberate pack
selection with React Hook Form and canonical SKU validation. Blank UI input omits
the property, preserving the automatic-code command; explicit input is trimmed
and uppercased. Invalid values show an associated inline error before any adoption
request; codes are not truncated. Added cases cover invalid characters, an invalid
initial character, overlength input, no request on failure and successful
correction. The existing default-code component path is retained. Browser cases
check custom codes in desktop/390px similar-search journeys and default codes in
prefix journeys, through command, response, readback and displayed product.
New-head component/browser passing evidence and foreign-scope acceptance remain
pending. This UI change does not change the parent catalogue's authorization,
route, capability, stock or clinical gates.

Only canonical Node generation/drift checks, gofmt, scoped Prettier, the source
ledger generator/static check and diff checks ran locally. No local Go build,
test application, database, container or live grant change ran. Full bulk-file
upload/mapping/review, qualified sign-off, durable row commit/reconciliation,
licensed content, live revision acceptance and the remaining stories stay open.
