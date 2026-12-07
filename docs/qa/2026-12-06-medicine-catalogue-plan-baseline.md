# Catalogue runtime-reader plan baseline — 6 December 2026

Source job 145710635321 in hosted run 47531866302 measured the actual outlet
query on 100,000 synthetic published packs as `hms_app`, verified non-superuser
and non-bypass. Prefix and exact GTIN used their existing indexes and executed
in 0.924 ms and 0.478 ms respectively. Similar brand/exact-strength and similar
ingredient searches each visited all 100,000 product-version tuples, in 529.927
ms and 590.994 ms. Both failed the unchanged 1,000-tuple selective-pick bound.
These are individual synthetic executions, not production latency or p95 claims.
The full plans are retained in the hosted log and locally at
`/tmp/helivanta-pharmacy02-plans-baseline.log` for this working session.

Diagnostic job 145726376028 in run 47536942775 found `public.%` non-leakproof,
with product-version RLS enabled and forced. The application reader again scanned
all 100,000 product versions for both similar cases (513.999 ms and 564.515 ms).
The same SQL as the existing source approver used the installed trigram index
(48.501 ms and 98.303 ms). Prefix and GTIN remained indexed (0.826 ms and
0.434 ms). This identifies a runtime-role/planner barrier; adding the same GIN
indexes alone did not meet the reader bound. The corrected pooled success/failure
threshold-restoration test passed in this run.
Only the unchanged application-reader plan decides acceptance: no role,
permission, RLS setting, leakproof flag, owner bound or production query changes.
The already required similar-candidate index and bounded-owner assertions remain.

The source database still owns published facts; approximate spelling never
implies therapeutic equivalence or authorizes dispensing. A performance fix must
preserve current publication, exact same-ingredient filtering, scoped API
admission, source-version adoption and the source lock through the outlet commit.
The [published-key projection design](2026-12-06-medicine-published-search-projection.md)
is implemented in draft #2062. After the initial schema-classification failure,
the corrected parent source suite and Global API passed in job 145749756634/run 47544433752. Child job 145749656801/run 47544402572 passed publication/rollback,
rejected-key/write denial, directed-write denial, upgrade/backfill and all nine
forced-RLS/SELECT-only table checks. Similar brand passed at 17.916 ms. Similar
ingredient used bounded indexed candidates and returned 20/truncated at 59.075 ms,
but a hash join over the redundant outer `pv` relation still scanned 100,000
owner versions, failing the unchanged tuple bound. Both full logs were inspected.

Draft `b2fc99f7` carries the selected current version's internal release/search
keys through the shared owner projection and removes that second version-table
join. It retains current-date/sequence selection, source policies, active status,
name/ingredient filters, ranking and public response models. Hosted source job
145753933508/run 47545772625, with merge checkout `f441382` containing head
`131c44ee`, passed all four unchanged runtime-reader plan assertions. Prefix,
similar brand, similar ingredient and GTIN executed in 0.692, 15.392, 25.459 and
0.301 ms respectively. The maximum large-node tuple count, including index
rechecks and filtered rows, was 51; neither similarity case used a large
sequential scan, and both used the intended trigram indexes. These are individual
synthetic executions, not production or p95 acceptance. The integrated source
job 145754331664/run 47545901001 also passed these assertions and the complete
Global API/source/wire suite on merge checkout `edceb0c` containing `c773bbd1`.
The unchanged owner bound additionally covers the derived
product-key table. No planner flag, arbitrary candidate cap or weaker assertion
is introduced. Licensed content and qualified
clinical/full supported-model acceptance remain open.
