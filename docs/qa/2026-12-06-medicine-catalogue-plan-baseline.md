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

The next diagnostic logs the installed similarity operator's leakproof flag and
the table's actual RLS/forced-RLS state, then compares the same query as the
existing source approver on the same entirely synthetic database. This comparison
can distinguish an RLS/planner restriction from missing indexes or estimates.
Only the unchanged application-reader plan decides acceptance: no role,
permission, RLS setting, leakproof flag, owner bound or production query changes.
The already required similar-candidate index and bounded-owner assertions remain.

The source database still owns published facts; approximate spelling never
implies therapeutic equivalence or authorizes dispensing. A performance fix must
preserve current publication, exact same-ingredient filtering, scoped API
admission, source-version adoption and the source lock through the outlet commit.
Any projection/function/migration design remains unimplemented and must follow
those invariants rather than weakening protections for an index plan. Licensed
content and qualified clinical/full supported-model acceptance remain open.
