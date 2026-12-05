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
is implemented in draft #2062 at `43ca1c4e`. The first projection run stopped at
schema classification; the corrected exact global-table registration and forced
RLS on the projections remain unverified. New regression-first
publication/ACL/upgrade cases and the actual improved reader plan still await
hosted verification. The unchanged owner bound additionally covers the derived
product-key table; no passing improvement is inferred from implementation.
Licensed content and qualified
clinical/full supported-model acceptance remain open.
