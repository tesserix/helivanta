# Story #2034 — current revocation command acceptance

Next incomplete story after #2037. This record supplements the original
[licence revocation evidence](../2034-licence-revocation.md) and the consolidated
22-case ledger, preserving earlier results and limits.

## Source and contract review

Pharmacy owns the immutable outlet licence, review, revocation and receipt.
Commands and recovery require the verified account/tenant, current IAM source
administration and exact private pharmacy/outlet scope. The original command
actor and intent remain bound; another actor cannot recover its receipt.
Consumers are current licence status, setup readiness, retail quote/new sale and
trading-source eligibility. Canonical inputs remain `contracts/pharmacy.json`
and the existing supplier-trade contract. No wire model, route, permission,
event or migration was added. Consulted `docs/api/supplier-trade.md`, the Pharmacy
domain specification, HTTP/global/integration/schema contracts and delivery
review gates. Supplier/professional/clinical policy boundaries remain unchanged.

Hazard: a stale account or unaudited receipt replay can disclose retained
withdrawal evidence. Prevention: account preconditions, current source authority,
actor-bound recovery and a transactional audit on GET and identical PUT replay.
An audit outage returns the existing 503 without receipt data; an original write
rolls back and recovers under its original command ID. Account drift returns 409
before parsing input. Tests use isolated synthetic records and real PostgreSQL,
IAM/OpenFGA and Global API; they do not activate a pharmacy policy.

## Reproduced failures and corrections

1. `TestLicenceRevocationReplayRequiresAnAuditedReceipt` failed on original
   source: with a receipt audit outage, GET refused but identical PUT returned
   200 and the receipt instead of 503. GET and replay now share the same audit
   consequence. Focused red reproduced; first green passed in 27.723s.
2. `TestLicenceRevocationReceiptRechecksActorScopeAndCredential` reproduced a
   same-tenant expected-account mismatch returning 200. Only the two revocation
   handlers now validate this optional precondition before input handling.
   Blank/ambiguous supplied headers fail; an omitted header retains v1
   compatibility. The expanded three-test matrix passed in 37.447s before the
   final malformed-header and dependency checks were added.

Current-source authority, exact outlet scope and immutable history were retained.
Eight existing source-review hash references were rechecked; no classification,
permission or outstanding review obligation was broadened. Inventory remains
1,382 surfaces / 1,218 unclassified.

## Execution status

Final command matrix passed (57.387s Go execution), including actual source
administration/trading-source and credential checks. Core retail cutoff/lock,
changed-tenant and missing-authority tests passed (15.860s). Scoped vet,
contractdocs check and 15 inventory-tool tests passed. E2E TypeScript and scoped
ESLint passed. Full commands and timings are in `validation-results.json`. Native localhost acceptance results are recorded below. Required hosted checks
and story closure remain pending until their actual results are attached.


The first native attempt completed independent upload/scan/review, then failed
on a test locator that omitted the rendered `(Recorded)` suffix. Cleanup also
used an incorrect 204 expectation for the existing 200 outlet-grant DELETE;
the actual delete and role cleanup were still executed. Both expectations were
corrected against source without changing server behavior. No passing native
revocation result is claimed from that attempt.


The native runner was accidentally invoked from `e2e/` once; the existing
root-relative private-state path was absent, so it failed before business work.
The same config is executed from the repository root as documented. After the
API-only rebuild, an immediate authenticated probe returned 502 while the
upstream was restarting. A later direct read using the exact retained owner
session returned 200; no credential or permission was reset. The first response
was not an authentication denial and no product success is claimed from it.

Original implementation branch #2036 now includes the same handler and regression
sources in `380fc70e`; its focused real Global API race tests passed in 83.183s.
The three changed Go source/test files were byte-compared with the consolidated
source before normal ancestry-preserving integration merge `f72e7344`.
API/Global runtime is `d89ddfea`; shell stays `b2aa2d59`; identity owner stays
`a9a377b7`. No production deployment or migration was performed.


## Native acceptance completed on the rebuilt API

Command from repository root:
`pnpm exec playwright test --config e2e/playwright.local-revocation.config.ts --reporter list,json`.

- First verified command/consumer run: **1 passed (18.6s runner time)**.
- Extended alternate-licence case: **1 passed (44.4s)**.
- Fresh isolated fixture repeat: **1 passed (36.5s)**. A completed fixture is
  archived privately before the next independent run; an incomplete/uncertain
  fixture retains its original IDs and intent for recovery.
- Same retained native owner and separately signed-in reviewer; two named
  isolated outlets under the independent pharmacy. The reviewer temporarily
  held the existing nonclinical product role and only the target outlet grant;
  both were removed through the owner APIs after each run.
- Real local binary upload/scan and second-person licence review preceded
  revocation. Current licence status was in force before withdrawal. Original
  PUT returned 201; GET recovery and identical PUT replay returned the exact
  original receipt; changed content under that ID returned 409.
- Status/readiness blocked the withdrawn licence, and actual quote/new-sale
  routes returned the current-licence conflict. Native requests exercise denial
  before catalogue/payment work; the successful pre-revocation quote/sale and
  unchanged real stock are separately proved by the PostgreSQL core regression.
- GET and PUT with a switched expected account returned 409 `session_changed`.
  Another actor/tenant and wrong exact outlet could not recover the reasoned
  private receipt. Original records and decisions remained retained.
- A second, separately uploaded/scanned/independently approved retail licence
  restored eligibility while the first withdrawal receipt stayed identical.
  Professional authority stayed explicitly unknown throughout.
- Additional real PostgreSQL/race wholesale-only, outlet-calendar and licence
  input/scope checks passed (13.443s). Controlled worker/fault logs do not change
  their passing assertions or establish production scanner acceptance.

The runtime API/Global image is `d89ddfea29514077690ab9cb321d761d3a976eab`;
shell `b2aa2d59` and identity owner `a9a377b7` are unchanged. Source PR #2036
head `380fc70e4df05cf9ed6ae350db3ab4939066ff05` has byte-identical changed
handler and Go test files; its own focused race run passed (83.183s).
Integration ancestry merge `f72e7344` contains that implementation commit.
Test/evidence-only follow-ups do not imply another running application revision.

| Evidence | Screenshot |
| --- | --- |
| Independently approved licence before withdrawal | [Before](screenshots/01-reviewed-licence-before-revocation.png) |
| Current setup blocked after retained withdrawal | [Blocked](screenshots/02-revocation-blocks-current-retail-setup.png) |
| Separate eligible licence, original withdrawal unchanged | [Alternate](screenshots/03-alternate-licence-qualifies-original-revocation-retained.png) |

Screenshots were visually reviewed; they contain only synthetic app content.
[Step ledger](steps.json) retains failed attempts and later passing corrections.
[Validation commands/results](validation-results.json) records actual boundaries.
All six scoped story criteria have local evidence; exact-head required CI still
controls merge. Live migration/deployment, every wider consumer, clinical/legal
suspension/resumption and the full domain-01 matrix remain separate open gates.

Previous completed local identity evidence PR #2045 also passed its rebased
required checks (including 133 E2E tests and two isolated follow-ups); actual
logs/cache restoration were inspected. It merged without bypass as
`0a4a969c8a9f624fb8c461d9ce660fa4d0d5cf31`. Story #2037 remains completed.


Native harness source/config and its retained-account setup prerequisites are in
[consolidated test revision c2100a83](https://github.com/tesserix/helivanta/tree/c2100a8334f9539dc67616844a3f57c75ceb42d2/e2e/local-qa).
Run the native command from that repository checkout with its task-owned private
QA state and active local evidence provider. This story evidence layer retains
documents/screenshots/results; it does not duplicate recipient credentials or
claim the harness prerequisites are deployed production integrations.
