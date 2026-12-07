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
original replay receipts. Hosted green acceptance is pending.

No route, schema shape, event, database migration or feature eligibility changes.
Older previews remain historical evidence rather than proof of price validation.
Current preview/source/outlet authorization, audits, publication and proposal
admission remain independent. No product, stock, price posting or ledger is written.
