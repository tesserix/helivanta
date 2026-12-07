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
   architecture, SDK/UI and static checks on the integrated slice.
   Record exact tested/merged/released revisions and all remaining acceptance.

## Delivered bounded slice

Main22912881 passed final real owner/Global API/architecture/lint checks; its
unchanged UI/package/contract sources have hosted206 SDK and53 component/controller
cases. Actual hosted contract artifacts and final source inventory are aligned.
[Approved release22912881](../../deployment/releases/2026-12-07-catalogue-proposals.md)
applied0084–0087 and reached Kargo Ready/Healthy/Verified, seven deployments2/2
and14 ready containers with zero restarts. Earlier candidate and pending evidence
above is chronological. No feature availability changed.

Hosted built-Shell proposal acceptance now passes both ownership models, retained
lost-response recovery and narrow-screen/focus checks; the released proposal flag
is enabled. See [browser evidence](../../qa/2026-12-07-catalogue-proposal-browser.md)
and the release record above. Native identity/MFA and the full upload/queue journey
remain separate acceptance gaps.

Still required for broader delivery: additional publication/mapping-origin race
coverage where relevant, full importer matching,
non-drug/private identity, commercial/unit normalization, qualified classification
review, all-row sign-off, atomic commit/reconciliation,5k-row budgets and licensed
source/qualified supported-model acceptance. This bounded delivery closes none of
#619/#2012 or the complete Domains01/02 matrices.
