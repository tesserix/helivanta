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
- [47826273364](https://github.com/tesserix/helivanta/actions/runs/47826273364),
  d9611479: hospital-owned case passed, including persistence/no-effect checks.
  Independent browser assertions and screenshot completed, but context shutdown
  disposed an API request while a route callback was active; that case remained
  failed. Teardown now waits for all route callbacks rather than ignoring errors.
  Reader assertions additionally await the allowed retained preview, then verify
  absent upload/proposal controls. Candidate/receipt actor denials are unchanged.
- [47827675461](https://github.com/tesserix/helivanta/actions/runs/47827675461),
  99dfba9a: both ownership models passed in34.27s, zero case retries. Real owner
  rows retained one original proposal each and zero catalogue products/stock
  movements. Logs and allowlisted screenshots were inspected. Browser evidence
  remains separate from native identity/MFA, full upload/queue acknowledgement,
  qualified content, import review/sign-off and production transaction acceptance.

## Narrow-screen regression

The successful recovery screenshot exposed proposal details clipped by the
staged-rows table's horizontal width. New layout assertion
[RED47828007112](https://github.com/tesserix/helivanta/actions/runs/47828007112)
on03c440fb passed the independent case and failed the390px hospital-owned case
with `Proposal details must fit the viewport independently of the source table`.

The correction keeps original cells in their horizontally scrollable table and
renders the selected proposal immediately after that table. The named detail
region receives focus when opened; closing restores its original row trigger.
Proposal text wraps, and account/source/actor/release checks plus retained recovery
references are unchanged. The native regression now also checks text overflow and
focus in/out. Both affected component suites passed25 tests locally; Shell no-emit,
scoped ESLint, Node syntax and actionlint passed. Exact-revision [GREEN47830432366](https://github.com/tesserix/helivanta/actions/runs/47830432366)
on2f425a07 passed both ownership cases in36.72s with zero retries, including
viewport/text bounds, focus restoration, lost-response recovery, actor/scope
denials and persisted no-product/no-stock effects. Both screenshots were visually
reviewed; see the [retained artifacts](retail02/proposal-recovery-20261207/README.md).
Exact-revision [web47830439442](https://github.com/tesserix/helivanta/actions/runs/47830439442)
also passed206 SDK/account and163 component/controller cases, generators,
no-emit checks and scoped lint. Actual Go/pnpm cache restoration was inspected.

Local checks: `gofmt`, `node --check scripts/verify-catalogue-proposals.mjs`,
`actionlint .github/workflows/catalogue-proposal-browser.yml`, `git diff --check`.
Root `pnpm exec eslint` was unavailable; no successful ESLint result is asserted.
No local application, database, container runtime, Go test or build was started.

The layout correction changes proposal presentation only. No API/schema,
migration, professional grant or release flag changes. The separately accepted
price-concern update deployed signed d9611479 through the
[release record](../deployment/releases/2026-12-07-catalogue-proposals.md).
Qualified source/classification review, full native import journey, sign-off,
atomic row effects/retry, reconciliation, performance/customer metrics and full
Domain01/02 acceptance remain open.
