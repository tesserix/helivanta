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

Exact6903dcc8 [input47834521255](https://github.com/tesserix/helivanta/actions/runs/47834521255)
passed all22 GTIN cases, mapping-order/missing-cell/source-retention assertions,
existing CSV/XLSX/mapping/storage suites, bounded CSV fuzzing and wide-record
allocation evidence. It also passed174 SDK contract cases and static/generator
checks. [Owner47834527323](https://github.com/tesserix/helivanta/actions/runs/47834527323)
passed the real scanned-source GTIN persistence/replay/foreign-denial test, full
focused import suite, Global API/privacy/route checks, existing hospital/operating
seals, contract documentation and scoped lint with zero issues. Actual logs and
Go/pnpm cache restoration were inspected. Signed [Release47835593841](https://github.com/tesserix/helivanta/actions/runs/47835593841)
deployed6903dcc8 without a new migration or flag change. Kargo verified at14:04:43 UTC;
all seven deployments reached2/2 ready and all14 running containers matched the
approved image IDs with zero restarts. Argo was Synced/Healthy and public login200.
See the [release record](../deployment/releases/2026-12-07-catalogue-proposals.md). No local Go compilation,
application, database or container runtime was started. No route/schema shape,
migration, permission, event or release flag changes. Retained-row concerns are
extensible v1 values; older previews are not reinterpreted. Complete deterministic
matching, qualified review, all-row validation/sign-off, atomic commit/recovery,
reconciliation and full Domain01/02 acceptance remain open.


## Broad CI findings and correction

Broad CI47834520782 found pre-existing lint issues in the proposal browser helper
(two browser `document` globals under the Node script config) and an unnecessary
regex hyphen escape in the release test. The helper now obtains the document from
the actual evaluated element; the focus assertion remains identical. Scoped script
ESLint, Node syntax and all15 release-contract tests passed locally under Node26.14
(the repository requests Node24; hosted verification remains separate). No application
behavior or release availability changes.

Gitleaks8.30.1 also reproduced one historical finding in2f425a07's price QA note:
the public phrase `Global API, privacy/route checks` was parsed as an API key.
The redacted report identified the literal check name `privacy/route`, not a
credential. Added an anchored exact-value exception to the existing generic rule,
without path exclusions or rule disabling. Full-history scanning then reported
zero findings. Stdin probes confirmed an unrelated synthetic key and prefixed/
suffixed variants still fail detection while only the exact public prose passes.
The earlier broad result remains failed; a newer exact-head result is required.
