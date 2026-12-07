# Built proposal recovery acceptance — 7 December 2026

This acceptance extends the owner/API and component coverage recorded in
[row selection QA](2026-12-07-catalogue-row-selections.md). It uses the built
production Shell, same-origin browser API requests routed to Global API, signed
fixture sessions, actual owner handlers, scoped database transactions and real
catalogue publication. GCS and scanner protocols are isolated test infrastructure.
The existing processor scans/parses the uploaded synthetic CSV before the browser
opens its retained preview. This is not the complete browser upload/worker-queue
journey or native identity/MFA acceptance.

The two cases use independent pharmacy and hospital-owned pharmacy records.
Workforce's customer-workspace initializer establishes their verified Pharmacy
and Hospital context; it does not use a mocked context response. Their browser
viewports are1440×1000 and390×844 respectively. Current editor/reader permissions
and exact outlet grants are explicit fixture authority, not professional review.

The test requires proposal navigation, retained source/preview inspection and
original-row candidate search. It records a deliberate published-pack proposal,
drops its actual successful response, reloads, and recovers the original command
without issuing another write. History must contain exactly that one receipt and
the original pack/formulation versions. The unresolved empty-local-code concern
must remain. Reader/original-actor and foreign-tenant denials remain asserted;
broad Catalogue APIs stay locked. Owner persistence must contain one proposal,
zero catalogue products and zero stock movements.

## Attempts and corrections

- [47819160932](https://github.com/tesserix/helivanta/actions/runs/47819160932),
  a87c0034: Shell build passed. Both cases failed before browser execution because
  the fixture omitted the required local-code column binding; owner returned400.
  Added an empty Code cell and canonical binding, preserving the unresolved row
  concern. Corrected the search to the publisher fixture's actual TEST Stock name.
- [47820552245](https://github.com/tesserix/helivanta/actions/runs/47820552245),
  ca57839a: Shell build, scan, source preparation and preview persistence passed.
  Both browsers failed the proposal navigation assertion. Downloaded logs and
  both failure screenshots were inspected: source history loaded, while the shell
  withheld pharmacy navigation because the fixture had no verified workspace.
  Added Workforce and its real workspace initializer, retained the navigation
  assertion, and opened the narrow-screen menu explicitly. Actual Go/pnpm cache
  restoration was verified; the failure was an assertion, not a cache diagnosis.
- [47822331586](https://github.com/tesserix/helivanta/actions/runs/47822331586),
  63dad64f: Shell build passed; the workspace initializer refused the existing
  signed fixture owner under the new-signup owner contract (`invalid customer
  signup`). Corrected the input to the supported existing-owner continuation and
  added explicit canonical `Workspace.Validate` before initialization. No owner
  validation was changed and no browser result is inferred from this attempt.
- [47823676568](https://github.com/tesserix/helivanta/actions/runs/47823676568),
  7f3d27e2: verified workspace, desktop/mobile navigation and source inspection
  passed; both cases then failed on the script's nonexistent `Inspect preview`
  label. The actual control is `Show retained rows`. Inspected both components
  and the downloaded screenshot, then corrected every remaining selection/search/
  reason/row-panel locator to the actual visible UI. No assertion was removed.

Local checks: `gofmt`, `node --check scripts/verify-catalogue-proposals.mjs`,
`actionlint .github/workflows/catalogue-proposal-browser.yml`, `git diff --check`.
Root `pnpm exec eslint` was unavailable; no successful ESLint result is asserted.
No local application, database, container runtime, Go test or build was started.

No product behavior, API/schema, migration, professional grant or release flag
changed in this acceptance work. Production remains on the signed526cf34a
[activated release](../deployment/releases/2026-12-07-catalogue-proposals.md).
Qualified source/classification review, full native import journey, sign-off,
atomic row effects/retry, reconciliation, performance/customer metrics and full
Domain01/02 acceptance remain open.
