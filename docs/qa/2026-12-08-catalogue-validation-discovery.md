# Latest validation discovery for browser recovery

A new browser lacks the earlier tab's retained validation command and cannot
safely guess the next expected version. Pharmacy now supplies a bounded original-
preview-actor read at `GET .../previews/:preview/validations/latest`. Its canonical
Go/Zod contract returns current tenant/outlet/batch/preview/actor, version zero
with null validation, or the latest immutable preparation receipt and version.
This is retained discovery, not current progress, source approval or new admission.

The transaction rechecks the authorized original preview, then reads one record
through the existing unique tenant/outlet/preview/version index. Actor and exact
outlet predicates plus forced RLS remain mandatory. It appends a preview-scoped
`catalogue_validation_head_read` audit before disclosure, including an empty head.
Audit/storage failure is unavailable, never an empty fabricated success. Query
selectors are refused. No migration, product, stock or professional grant is added.
The route remains compiled-unreleased alongside the other validation resources.

Failure-first owner run47871834522 on d061b14a reached the real prepared preview
and failed200-versus404 at the missing discovery handler. The preceding attempt
47871631017 was superseded after correcting fixture string identifier types;
it is not product failure evidence. The SDK's missing method also failed before
implementation; its39 local cases now pass (44 with adjacent wire/schema cases),
including empty/nonempty heads, exact receipts, actor/scope and version mismatches.

Candidate380bff6e owner run47873312618 passed the real head/empty/two-version,
actor/tenant/parent/query/audit-failure and no-product assertions plus the existing
validation owner suite and routed Global API source tests. Contract and scoped
lint jobs passed. The later architecture check failed because the new singleton
head needed its explicit unpaginated-read classification; its existing unique
version query is bounded to one immutable receipt. Added that specific rationale,
without removing the guard or changing any collection behavior. Contractdocs generated the expected new route, passed
its generation/check steps, then failed its unchanged-tree check. Its artifact
was copied byte-for-byte: README and inventory gain that route, events are
unchanged. Release parity then passed locally. Existing router authority hashes
were renewed only after removing the single new registration proved the prior
router byte-identical; no old registration/authority chain changed. The updated
inventory has1417 surfaces/1246 unclassified and asserts no runtime acceptance.

Local no-emit, scoped ESLint/format and diff checks passed. No local Go build/test,
application, database or container ran. Hosted b63eb102 run47874466576 passed the strict preparation input suite,
both preparation/discovery release-lock tests and the singleton pagination guard.
Updated contractdocs run47874154504 on9c76ca15 passed with committed generator
outputs. Actual logs and Go/pnpm cache restoration were inspected. Runtime source
is byte-identical to380bff6e; the later changes are generated references,
classification, tests, workflow checks and documentation. Contract/SDK Node24
validation in47873312618 passed218 cases across11 suites.

Broad main CI47868596876 separately failed `TestOnlyTheBlockRuleReadsSafetyIncidents`:
the earlier validation chunk admission trigger duplicates Drug Master's
`Asia/Kolkata` date calculation inside Pharmacy. That separate ownership regression was corrected through the
[owner admission binding](2026-12-08-catalogue-source-admission.md), retaining the
original timezone assertion and SQL integrity checks. Its focused correction does
not establish broad-CI success or release this read-only discovery change. Browser orchestration, native browser/Global
API acceptance, migration0088 application, licensed/qualified content, complete
importer budgets/sign-off/effects and Domains01/02 remain incomplete.
