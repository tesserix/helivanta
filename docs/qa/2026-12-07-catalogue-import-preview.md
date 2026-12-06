# Retained catalogue preview candidate

This development stack builds on source candidate PR #2098. The candidate adds
retained preview routes and append-only migration 0085. Neither migration 0084
nor 0085 is approved for production; no importer availability is enabled.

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

Hosted run 47700361945 on 464c0410 proves the first real owner/database happy
path: clean released-source provenance, immutable retained receipt, recovery and
bounded rows, with the original source revision unchanged. The run failed only
generated documentation parity; copied the exact hosted artifact and regenerated
release capability outputs. CSV retains an empty sheet selector; XLSX requires an
exact scanned worksheet name. Parser date cells and malformed unmapped-row
concerns are preserved without an invented empty-cell kind.

Run 47701595644 on 68fbab9a reproduced a live IAM withdrawal during the released
file read: expected 403, actual 201. Candidate 5fcefd53 refreshes the original
credential/current membership and catalogue-write permission after parsing and
before the final transaction. The database transaction still checks current
outlet access and source version. Test-only successor 7d5c7de1 adds simultaneous
identical commands, replay after a newer preview, changed intent and stale version.
Focused run 47702517931 is fully green: contracts, lint, generated documentation,
real owner/Global API tests, event privacy, bounded routes and existing authority
seals all pass.
The cancelled predecessor 47702431763 was superseded by the same fix plus those
additional assertions; it is not recorded as passing validation.

Candidate 7e4c38a1 adds private-read scope refusal, audit outage rollback/recovery,
10,000-row near-limit CSV persistence and bounded cursor pages, and a controlled
cross-batch command-ID race. These cases have not executed at this checkpoint.
A final green hosted run and deeper direct SQL/RLS integrity cases remain required.
The migration keeps immutable parent/row history, same-transaction row admission,
forced outlet RLS and deferred exact row/blocking counts. Existing purpose and
hospital authority seals must continue passing.

SDK HTTP functions, mapping reuse, UI, matching/proposals, independent qualified
review and row commit/reconciliation remain unfinished. No medicine, formulary,
stock or financial effect is claimed by staged receipts. A new production preview
migration needs its own concrete review and named approval; approval of source
migration 0084 would not authorize 0085. Import duties and independent qualified
review authority remain IAM-owned acceptance gates.
