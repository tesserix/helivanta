# Retained commercial price concerns

The importer must not reinterpret a fractional or formatted price as whole minor
units. Existing `StageSource` checked local codes but left mapped commercial
values without explicit price-format concerns. This change adds concerns to newly
staged previews, preserving every original cell/kind/row and existing receipts.

Contracts consulted: #619, the medicine-identity/formulary bulk-import specification,
Pharmacy's preview contract and canonical `contracts/pharmacy.json` catalogue MRP
and batch purchase-cost bounds. Accepted minor-unit representations are unsigned
whole integers within0–1,000,000,000,000. There is no float conversion, major-unit
scaling, guessed currency/tax, price policy, classification or professional approval.
This does not complete commercial/unit normalization, sign-off or row effects.

[RED47824744026](https://github.com/tesserix/helivanta/actions/runs/47824744026)
on c796dedf reproduced missing price concerns for all three mapped price fields:
fractional/exponent/separator/currency-prefixed/negative/overflow and non-scalar
inputs returned no concern. Valid zero, leading-zero, whitespace-trimmed and
numeric whole-unit inputs passed. Actual logs were inspected. The additional
ragged-row test initially used an unsupported parser issue name; corrected it to
the existing `column_count` issue while retaining the missing-price assertion.

Implementation additionally tests bounded4096-byte overflow, non-ASCII digits,
stable concern order across reordered mappings, missing mapped values and ignored
unmapped columns. Owner tests require retained rows/blocking counts and identical
original replay receipts.

## Hosted acceptance and production

Exact d9611479 [input47826259856](https://github.com/tesserix/helivanta/actions/runs/47826259856)
passed all63 per-field cases, missing-mapped-price and stable-order assertions,
the existing CSV/XLSX/mapping/storage suite, wide-record allocation check and
bounded CSV fuzzing. [Owner47826265626](https://github.com/tesserix/helivanta/actions/runs/47826265626)
passed all three actual scanned-source/owner preview persistence cases, original
replay, the complete focused import suite, Global API, privacy/route checks,
existing hospital/operating seals and scoped lint with zero issues.
[Selection47826342075](https://github.com/tesserix/helivanta/actions/runs/47826342075)
passed proposal recovery/current-source boundaries, release dependency tests and
full architecture. Actual logs and Go/pnpm cache restoration were inspected.

Hosted `go run ./cmd/contractdocs` and `-check` passed; all three downloaded
reference files are byte-identical to the committed versions. Release generator
and Staff inventory parity passed (1410 surfaces,1239 unclassified). Local checks
were gofmt, Node syntax, actionlint and diff checks; no local Go compilation or
runtime was started.

Signed [Release47827190294](https://github.com/tesserix/helivanta/actions/runs/47827190294)
deployed d9611479 without a new migration or flag change. Kargo verified at
13:15:53 UTC; all seven application deployments reached2/2 ready and all14
containers matched approved image IDs with zero restarts. The13:15 catalogue job
preserved28 definitions. See the
[release record](../deployment/releases/2026-12-07-catalogue-proposals.md).
No production source/price command was executed for this acceptance.

No route, schema shape, event, database migration or feature eligibility changes.
Older previews remain historical evidence rather than proof of price validation.
Current preview/source/outlet authorization, audits, publication and proposal
admission remain independent. No product, stock, price posting or ledger is written.
