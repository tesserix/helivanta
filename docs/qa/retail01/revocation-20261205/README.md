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
ESLint passed. Full commands and timings are in `validation-results.json`. Native localhost acceptance is
prepared against the retained distinct owner/reviewer accounts and two isolated
TEST outlets; its results and screenshots are not yet claimed. Required hosted
checks and story closure remain pending until actual evidence is attached.


The first native attempt completed independent upload/scan/review, then failed
on a test locator that omitted the rendered `(Recorded)` suffix. Cleanup also
used an incorrect 204 expectation for the existing 200 outlet-grant DELETE;
the actual delete and role cleanup were still executed. Both expectations were
corrected against source without changing server behavior. No passing native
revocation result is claimed from that attempt.
