# Catalogue row-selection delivery

See the [specification](../specs/2026-12-07-catalogue-row-selections.md).
Keep the full Domain 02 requirements and licensed/qualified-review gates open.

1. Define the private proposed-selection contract, composing the existing
   `stockproduct.CatalogueProduct` source type. Observe missing SDK behavior;
   prove account/row/command-bound opaque recovery, original retry, canonical
   source conformance, pagination and account-transition refusal.
2. Observe hosted strict-input failures before implementing the decoder. Reject
   duplicate/unknown/missing keys, null/invalid IDs, unsafe versions, invalid UTF-8
   and invalid/bounded reasons before any source resolution.
3. Append migration 0087 and real owner persistence. Reuse current outlet/actor,
   preview/upload/mapping and published-source guards through commit; preserve
   existing operating/hospital seals and original receipt recovery. Test races,
   replay/restart, source/cutoff/audit failures, cross-scope refusal and zero
   catalogue/stock/event effects through real owner and Global API boundaries.
4. Implement the staged-row selection/history UI and opaque held-outcome recovery.
   Use named canonical source choices; selecting a source creates only a pending
   proposal. Keep concerns visible and hold unsafe navigation/account responses.
5. Register explicit unreleased API/panel bindings, regenerate actual contract
   references and review current Staff source inventory. Run focused hosted owner,
   architecture, SDK/UI and static checks on the final slice before main delivery.
   Record exact tested/merged/released revisions and all remaining acceptance.

The candidate now contains the canonical contract/SDK, strict decoder, append-only
0087, private head/receipt/history and proposal creation/recovery. Hosted owner
92e6ed5f and browser616ef7a0 passed their focused checks. The controller has12
recovery cases; named candidate/history UI is now wired into retained rows behind
its own canonical unreleased panel classification. Main
workspace-readiness fixf6a9dbb9 is integrated at7f7f7429, with219 SDK and65 combined
UI cases passing locally and unchanged tested backend bytes.

Before main delivery, finish the following within the original requirements:

- Finish hosted acceptance of the named source choice, retained concerns,
  proposal/history, navigation guards and unknown/refused recovery controls.
- Finish the hosted Unicode input/HTTP parity check. The installed Zod minimum
  counts code points; the strict Go decoder previously counted bytes. The canonical
  schema now also bounds UTF-8 bytes, and the decoder uses rune count. Local SDK
  regressions pass; original strict-input failures were observed in run47801009067.
- Complete real Global API, multi-page history and mapping/source/current-duty
  cutoffs; retain all existing audit/replay/version/race/seal checks.
- Re-review the final Staff source inventory. Its current check refuses changed
  `backend/internal/modules/pharmacy/module.go` source basis (0087 registration),
  first reported on the existing purchase-tax surface. This is unresolved source
  inventory evidence, not a runtime authority failure; do not bypass the check.
- Apply the final actual hosted contract references and run focused acceptance on
  the integrated UI/server slice. Migration0087 has no production approval.

No API availability, independent sign-off, import completion or full Domain02
acceptance follows from the candidate or its narrow green checks.
