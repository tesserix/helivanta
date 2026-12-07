# Retained GTIN concerns before matching

Wrong pack identity is a medication/stock hazard. #619 and the medicine identity
bulk-import specification require validated GTIN matching before structured/fuzzy
matching. Staging previously retained malformed GTINs without an explicit concern.
The change reuses `pkg/gtin.Normalize` for GS1 checks and preserves every original
cell, source position, parser issue and prior immutable preview. It adds no match,
classification, sign-off, product, stock or financial effect.

Plain text/numeric digit strings with valid GTIN-8/12/13/14 check digits pass.
Surrounding whitespace is ignored only for validation. Formatting, wrong check
digits/lengths and Unicode digits retain `invalid_gtin`; formula/error/date/boolean
cells retain `gtin_cell_type_requires_review`. Blank/missing optional GTINs allow
the required structured matching path rather than becoming a mandatory barcode.
Unmapped columns are ignored. No value is rounded, scaled, guessed or rewritten.

[RED47834010755](https://github.com/tesserix/helivanta/actions/runs/47834010755)
on9a59115e failed because invalid GTINs returned no concern, including bad checksums,
formatting and non-scalar cells. Valid/blank cases passed. Actual failure logs were
inspected. Tests also cover stable concern order across reordered mappings, raw
leading zeros, a missing mapped cell and preserved ragged-row evidence. The owner
API test checks persisted row/blocking counts, exact original-command replay and
foreign-scope denial through a scanned source and real owner persistence.

Hosted green acceptance and deployment are pending. No local Go compilation,
application, database or container runtime was started. No route/schema shape,
migration, permission, event or release flag changes. Retained-row concerns are
extensible v1 values; older previews are not reinterpreted. Complete deterministic
matching, qualified review, all-row validation/sign-off, atomic commit/recovery,
reconciliation and full Domain01/02 acceptance remain open.
