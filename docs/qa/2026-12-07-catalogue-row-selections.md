# Catalogue row-selection implementation evidence

Related #619/#2012; [design](../superpowers/specs/2026-12-07-catalogue-row-selections.md)
and [remaining implementation](../superpowers/plans/2026-12-07-catalogue-row-selections.md).
This is a candidate in development, not a completed importer or active API.

## Contract/SDK stage

The new canonical input generates Pharmacy Go/Zod proposal models and composes
Drug Master's existing canonical `CatalogueProduct` via qualified references;
there is no independently copied source payload. The SDK prepares `proposed`
row selections under an exact current account/outlet/batch/preview/row scope,
checks full source/version correspondence and retains uncertain outcomes for
explicit original receipt recovery/retry. No automatic write retry is added.

TDD evidence:

- Missing SDK module: `/private/tmp/catalogue-row-selections-sdk-red.log`.
- A swapped command with otherwise identical input initially recovered the wrong
  fake receipt: one intended failure/23 passing cases in
  `/private/tmp/catalogue-row-selection-command-binding-red.log`. Including the
  command ID in the request fingerprint closes that ambiguity.
- Reload could not reconstruct the original source/version intent using hashes
  alone: one intended failure/24 passing cases in
  `/private/tmp/catalogue-row-selection-reload-reference-red.log`. Retain only the
  four opaque source/preview version references and counters along with command
  identity and scope/input fingerprints. IDs are recovery references, not copied
  source contents or authority. This corrects the initial over-restrictive fixture
  that excluded even source IDs; reason, raw staged cells, source names and
  source contents remain withheld. Matching reason re-entry is still required.
- The current 25 selection SDK tests pass. They include wrong account/outlet/row,
  canonical source/DTO mismatch, unknown state/fields, original command/input
  binding, opaque references, reload re-entry and completed account transitions.
- Four affected SDK files pass 121 tests:
  `/private/tmp/catalogue-row-selections-api-suite.log`. API no-emit typecheck,
  scoped ESLint and generator checks passed at the first SDK stage; repeat after
  the final recovery-reference refinements and in hosted CI.

The strict Go JSON input tests deliberately precede their decoder implementation.
Their hosted RED is still pending; no local Go build/test ran. No server route,
migration or publication/stock effect exists in this candidate. New owner
persistence, current-source/preview fences, privacy/source review, UI, real
Global API and final hosted acceptance remain to implement. The new focused
workflow target separates SDK/static checks from the strict-input TDD step.

Native signup scope diagnosis continues independently on main revision 119883a5.
Neither this candidate nor the native diagnostic work closes Domains 01/02,
licensed-source rights/reviewer decisions or named production migration approval.
