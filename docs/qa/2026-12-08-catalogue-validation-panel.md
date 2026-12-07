# Compiled-unreleased catalogue identity panel

Retained previews now mount the identity-check controller behind canonical panel
`pharmacy.catalogue_identity_validation`, classified `unreleased`. The proposal
page's released capability cannot expose it. Neither Console desired values nor
any product eligibility, route, role or production availability changes here.

The panel checks current tenant/subject bindings, Catalogue Read, original preview
actor and exact outlet/batch/preview before mounting. Write controls additionally
require Catalogue Write and the current source preparation version. Losing read,
release or account context removes the panel/results; losing write authority or
current source preparation aborts waiting and preserves any uncertain reference.
Read-only original actors can load status and retained rows without creating work.

Pharmacy owns the private workflow and audit; Drug Master owns source identity.
UI checks remain advisory. Actual `catalogueScope`, `catalogueValidationParent`,
registered Read/Write permissions and owner transactions retain authority. Foreign
scope/original actor is404, absent permission403, unavailable authorization/storage
503 under existing contracts. A client header or cached permission is not a grant.
No administration/management role gains clinical review or stock authority here.

Actor mapping: the nonclinical preparation/read process fits target Administration
(ORG-AU-01/03), using the existing Catalogue Read/Write permission and legacy
outlet reader/editor assignment. No new IAM template, grant vocabulary, scope
assignment, credential exception or self-approval is introduced (ORG-AU-07).
Existing outlet assignments remain owner-controlled through `PermAccessManage`;
this panel exposes no assignment operation. Template/independent-approver and
employment/professional mappings are not accepted by these UI tests and remain
subject to the organization index's current-implementation gaps and domain gates.

A completed identity run says Review required. Empty/unavailable status, source/
input changes, last confirmed counters, unknown original results and definite
refusals are separate states. No approval/commit/import action is offered. Result
pages preserve physical source rows and display only the owner's minimal identity
projection; raw mapped values remain in retained source rows, with no local-code
or clinical master copied into this view. Pagination refuses duplicate/reversed
rows, inconsistent counts and unavailable responses instead of a fabricated report.
Source candidates and missing/incomplete lookups are not clinical qualification.

Failure-first tests observed the missing panel and missing results display, then
verified the complete UI/controller flow. Actual captured synthetic owner matched
and invalid row wires are reused.21 panel cases and62 with parent/controller suites
pass locally. They cover the independent compiled release lock with other MVP
flags on, loading/transition/read/current-account/original-actor guards, mismatched
resource IDs, read-only/history access, prepare/process/review, unavailable status,
duplicate pagination, source changes, permission withdrawal and late row responses.
The original retained-preview integration test proves the panel is attached to its
actual entry point. SDK I/O is mocked; this is DOM integration, not a native/live
browser or customer/qualified-data acceptance result.

Local shell no-emit, scoped lint/format, release generator parity, staff inventory
check, actionlint and diff checks passed. The release canonical JSON was edited
and its output generated, never hand-edited. No API payload/event/permission/schema
migration changed; no local app, database, container, Go test or build ran. Local
Node26 differs from required Node24. Exact candidate4e014460 passed
[hosted47890262441](https://github.com/tesserix/helivanta/actions/runs/47890262441):
227 importer UI cases across15 suites,218 API/contract cases across11 suites,
shell/API no-emit, scoped/full lint and format, generators and release parity.
Actual workflow logs and pnpm cache restoration were inspected. Branch image
checks47890261889 also passed; this is not signed production publication or a
native browser acceptance result. Broad main CI47879229895 on the prior backend correction1b78e17a passed.

Next: inspect hosted UI/build results and exercise the new flow through actual
browser/Global API fixtures with scope/duplicate/uncertain/dependency cases. Full
normalization, classification, qualified review/sign-off, commit/reconciliation,
licensed-content acceptance, migration0088 application and Domains01/02 are open.
