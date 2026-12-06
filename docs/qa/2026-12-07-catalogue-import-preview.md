# Retained catalogue preview candidate

This development stack builds on source candidate PR #2098. No preview route,
preview migration or enabled importer is shipped by this checkpoint.

The canonical additions in `contracts/pharmacy.json` define source-versioned
column bindings, an immutable staged receipt and paginated row payloads. Raw
cell text/kind, physical source-row number, parser issues and mapping concerns
are separate from clinical identity, professional review and stock commands.
The receipt only permits `staged`; it cannot advertise approval or stock readiness.
Rows retain invalid local-code candidates up to the parser's cell bound so that
rejected values are not silently truncated or invented. Source input remains
bounded to 64 columns, 10,000 rows and the existing 5 MiB admission.

Hosted run 47695063219 proved the missing route: expected 201, actual 404. The
new SDK contract tests failed before generation, then all 20 preview/existing
import contract tests and API no-emit typecheck passed after canonical generation.
Hosted run 47696828846 reproduced permissive Go decoding of duplicate/unknown
properties, absent/null expected revisions, missing local-code binding, unsafe
revision, controls and oversized input. All strict decoder cases pass in 47697322226 on 8cd76629; the overall owner job
retains the expected 404 for the still-missing preview handler. The first fixture-only attempts failed
to compile; corrected them before using the actual 404 as behavioral red evidence.

Persistence must read the admitted released generation through existing
`attachments.GCS.ReadReleased`, check size/hash/inspector version, stage with the
catalogue owner's parser/mapping rules, then reauthorize and check source version
again before atomic admission. Retain actor-bound command input/receipt and every
row; duplicates recover the original outcome, while changed body/actor, stale
preview/source version and lost grants fail closed. Rows use the standard scoped
cursor page envelope. Preserve original source receipts and all older previews.
No medicine, formulary, stock or financial records may change in this stage.

The handler, durable preview schema, retry/concurrency/withdrawal cases and maximum
file persistence performance remain unfinished. A new production preview
migration will need its own concrete review and named approval; source migration
0084 approval does not authorize a future migration automatically. Import-duty
and independent qualified review authority remain IAM-owned acceptance gates.
