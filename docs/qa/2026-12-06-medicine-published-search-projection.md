# Published medicine search keys

Status: merged with native stack #2060 into main `64f07008`. Final heads
`27af34a5`, `af2dbcd1` and `9c158a82` passed focused and all five required
hosted checks after both fixture corrections. Actual source, migration,
contract-generation/no-drift, UI, browser and Go/coverage logs were inspected.
The integrated browser suite passed 137 main cases plus idle/renewal phases;
one opt-in live-issuer security-key case was skipped. Main's final tree matched
the validated stack exactly. No production migration or rollout was performed.
The measured failure and unchanged acceptance bound are recorded in the
[runtime-reader baseline](2026-12-06-medicine-catalogue-plan-baseline.md).

## Boundary and ownership

Drugmaster remains the sole owner of source identity, publication and facts.
Pharmacy consumes its current published pack contract through the Global API;
the outlet editor, source-version check and publication lock remain unchanged.
Approximate spelling provides candidates, not equivalence or clinical authority.
No route, permission, event payload or licensed-content right changes.

Two derived owner tables contain only published search keys and identifiers:

| Table                                  | Columns                                              | Meaning                                                    |
| -------------------------------------- | ---------------------------------------------------- | ---------------------------------------------------------- |
| `drugmaster_published_product_search`  | `version_id` primary key, `product_id`, `search_key` | Key copied from an immutable published product version     |
| `drugmaster_published_molecule_search` | `molecule_id` primary key, `search_key`              | Key copied from a molecule used by a published formulation |

These tables contain no stock, price, patient data, clinical classification or
independent master record. They preserve all previously published keys; current
date, version, active status, formulation, ingredient strength and name matching
are still rechecked against the protected owners before ordering and the 21-row
lookahead. A superseded name can nominate an ID but cannot satisfy current-name
matching. Filters must precede the limit; arbitrary candidate caps are refused.

## Publication and security

The release's existing one-way `staged` to `published` transition populates the
keys with an invoker-rights trigger in the same transaction. A publication or
outbox failure rolls back both facts and keys. Rejected/staged content contributes
no keys. A molecule introduced by a different release becomes searchable only
when published ingredients reference it, matching the existing read policy.

The application can select published keys but cannot insert, update, delete or
truncate them. The stager cannot write them. The existing approver needs insert
for publication; an insert guard verifies each identifier/key against the actual
published source row or published ingredient use. The guard rejects fabricated
and unpublished entries before uniqueness checks. Updates, deletes and truncation
are forbidden. Public privileges are revoked. No definer helper, role elevation,
new bypass role or leakproof declaration is introduced.

Both projections enable and force RLS, preserving the all-catalogue invariant.
Their SELECT policies are true for the application and approver because every
stored key is already published. Only the approver has an insert policy, and
source-validating guards still apply. Their exact names join the existing global
reference classification; the tenant-isolation audit itself is unchanged.
Declaring either as a tenant-directed write destination remains refused. All
authoritative tables retain their existing forced RLS and policies. Publication's
source lock and immutable release rules continue to protect adoption.

## Query and migration

Only approximate candidate lookup changes to the derived tables. Default prefix
and GTIN candidate queries retain their existing paths. Prefix and trigram indexes
belong to their copied keys; the runtime reader must use these indexes under the
unchanged actual-query EXPLAIN and owner-tuple bound. Exact GTIN remains exact.
Threshold 0.4 remains transaction-local and is restored on success and failure.

Backfill must run transactionally from already published versions and published
ingredient use. The migration owner is also bound by forced RLS: any temporary
read policies must be limited to that role and removed in the same transaction.
Backfill cannot use disabled RLS or an application-accessible privileged helper.
Verify upgrade from the shipped 0001–0003 state with already published content,
not just fresh schema creation. Historical shipped migrations remain unchanged.

Fetched main has only shipped migrations 0001–0003; they are unchanged. Draft
0004 installs the extension, draft 0005 now creates/backfills the published-key
tables, and draft 0006 builds their GIN indexes concurrently. This replaces the
ineffective, unmerged raw-table GIN targets before the similarity PR can merge;
no duplicate unused GIN indexes are introduced. No production migration is
authorized or performed. Canonical registry output must be regenerated in hosted
validation. Any production migration still needs the separately required concrete
preflight and named approval.

## Evidence required before acceptance

- New regression-first cases: empty projections after staging, rollback after
  publication update, atomic successful publication, rejected-content exclusion,
  fabricated/unpublished-key denial and application/stager write restrictions.
- Upgrade/backfill preserves already published keys without exposing drafts;
  invalid writes and rollback cannot leave partial or writable projections.
- Existing current/stale name, date, recall, GTIN, same-ingredient strength,
  version-pinned adoption, foreign-scope and source-lock tests remain green.
- The unchanged 100,000-pack reader plan uses the intended derived-key trigram
  indexes and visits at most 1,000 tuples per large owner node. The same bound
  additionally covers the derived product-key table, so moving a full scan cannot
  satisfy acceptance. Approver plans remain diagnostic only. Do not relabel
  individual timings as p95 acceptance.
- Actual Global API/component/browser checks and protected required checks pass
  on the current stack heads. Full clinical, import, licensed dataset and
  supported-model acceptance remains separate and open.

The original hosted 100,000-row scan supplies the observed failing regression
for this performance implementation. New publication/ACL/backfill tests were
committed before implementation; their passing results below came from actual
subsequent hosted execution, not design, SQL inspection or that plan failure.

The first projection source run (47542598034/job 145744007089) stopped during
schema audit: the two new global table names were not classified as tenantless
reference data. The correction adds those exact names and forced RLS/policies on
the projections. The existing catalogue security test expands from seven to all
nine tables while retaining each forced-RLS/SELECT-only assertion. The new
boundary test also checks directed-write classification denial. These corrections
were subsequently verified as scoped below; no audit or acceptance check is relaxed.

Subsequent source job 145749756634 passed the corrected parent Global API/source
and wire suites. Child job 145749656801 passed the publication/rollback/ACL,
directed-write denial, upgrade/backfill and nine-table forced-RLS/read-only cases.
Its similar-brand plan passed; similar ingredient still hashed all 100,000 owner
versions at the redundant outer `pv` join. The current query correction reuses
release ID, status and search key from the same version already selected by the
date/sequence owner query, removing that duplicate join. Public models, source
policies and all existing selection/authorization conditions remain unchanged.
Corrected plan job 145753933508/run 47545772625 passed all four unchanged
100,000-pack runtime-reader assertions; the maximum large-node tuple count was 51. Integrated source job 145754331664/run 47545901001 also passed the full
Global API/source/wire suite, publication/rollback/ACL, directed-write denial,
shipped-schema upgrade/backfill, nine-table forced-RLS/read-only and pooled
threshold-restoration cases. Contract generation/check/no-drift passed in jobs
145753239139 and 145754331548. Actual logs were inspected. See the linked
baseline for individual synthetic timings and their limits.

Broad Go job 145759940596/run 47545547642 then correctly failed the existing
privileged-pool architecture guard: the new threshold failure fixture called
the application database's administrative method. Commit `27af34a5` moves only
the fixed table-privilege revocation into isolated container test infrastructure,
restricted to harness database names. The real application reader still proves
SELECT is absent, reports unavailable and restores the same pooled session's
threshold. The guard and its allowlists are unchanged, and both privileged-pool
guards now also run in focused acceptance. Fresh exact-head acceptance subsequently passed in runs 47551154902,
47552764003 and 47552805269, including both unchanged privileged-pool guards
and all strict reader bounds. Broad aggregate jobs 145797282716, 145797388248
and 145797600606 also passed with the unchanged 70% owner coverage floor.
Earlier green suites alone did not establish these fixture corrections.
