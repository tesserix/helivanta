# Browser command retention for catalogue identity checks

The new controller consumes the existing account-bound Pharmacy SDK. Pharmacy
retains its private preview/validation/chunk records; Drug Master retains source
identity and its publication/calendar rules. Consulted Pharmacy domain, canonical
Pharmacy/validation schemas and compiled-unreleased release classifications. No
route, payload, permission, clinical decision or availability is changed here.

A session reference binds the original tenant/subject/pharmacy/outlet/batch/preview
and validation through the SDK fingerprint. It retains original preparation and
pending-chunk intent before writes and verifies storage reads/writes. Account and
resource IDs namespace the session key; raw source cells, catalogue payloads and
upload/preview hashes are not retained. Corrupt or replaced storage blocks new
work. Account changes abort in-flight work and hide the old binding immediately.

Read-only load distinguishes empty history from unknown/unavailable status. A new
browser discovers and adopts the owner's immutable latest receipt instead of
guessing version zero. Original preparation/chunk recovery performs reads; explicit
retry first checks status/parent access, then reuses only the same ID and intent.
A definite domain409 remains refused until original absence and current access
are verified. Transport/auth/unavailable errors never become discard permission.
An explicit recheck uses a freshly read owner version after a known terminal or
invalidated generation. No uncertain operation is replaced with a new identity.

Processing reads current progress and handles at most100 bounded chunks per user
action. Each chunk is retained before PUT. Its acknowledged next offset must be
confirmed by owner progress before clearing pending state; interruption keeps the
original reference. Stop waiting does not cancel/erase a possibly accepted command.
Source/input invalidation and review-required results remain explicit. There is
no import approval, product/stock effect, automatic write retry or fabricated
completion in this controller.

Failure-first local tests observed the missing hook and missing process/retry/
stop/refusal/load behavior, then caught idle-stop locking and unknown-versus-loaded
state errors before their corrections.24 controller cases and52 with neighboring
preview/selection suites now pass. Shell no-emit, scoped ESLint/Prettier,
`actionlint .github/workflows/medicine-identity.yml` and `git diff --check` passed.
No local app, database, container, Go test or build ran. Local Node26 differs from
required Node24. Exact candidate5526cbd8 passed hosted Node24
[run47883948973](https://github.com/tesserix/helivanta/actions/runs/47883948973):
205 importer UI cases across14 suites,218 SDK/contract cases across11 suites,
full shell no-emit, scoped shell lint, API generators/no-emit/lint/format and release
parity. Actual logs and pnpm cache restoration were inspected. These are focused
DOM/SDK checks; broad main CI remains separate.

The tests use jsdom and mock the SDK I/O boundary; real SDK transport, scopes,
wire parsing and native owner SQL are separately evidenced in adjacent QA notes.
The subsequent [retained-preview panel](2026-12-08-catalogue-validation-panel.md)
now mounts this controller behind its canonical compiled-unreleased, permission
and actor gates with bounded results. Actual browser/Global API acceptance remains
pending. Full import
normalization/classification/review/sign-off/effects/reconciliation, qualified
content, migration0088 approval/application and Domains01/02 remain incomplete.
