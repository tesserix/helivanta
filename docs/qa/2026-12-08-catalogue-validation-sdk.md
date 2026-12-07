# Account-bound catalogue validation SDK

The SDK now connects the existing six compiled-unreleased preparation, chunk,
progress and row resources. Pharmacy remains the writer of private validation
records and Drug Master remains the source owner. No route, permission, migration,
professional authority or production availability is added by this SDK change.

Preparation and chunk recovery references retain original intent and a SHA256
binding to tenant, subject, pharmacy, outlet, batch, preview and validation. They
contain no raw source cells, product payload or reason. GET recovery checks the
original resource, actor and intent. Explicit retries reuse that command and body;
there is no automatic write retry. Existing account-scoped transport provides
expected-account preconditions, no-store reads and aborts across account changes.

Counts, offsets, unique source-ordered rows and matched-source evidence must agree.
Progress cannot fabricate completion, erase source/input invalidation or claim
review approval. Deliberate proposal matches remain distinct from bounded search
candidates. The canonical preparation tenant field now accepts any nonzero UUID,
matching the actual owner fixture's tenant; command/resource IDs retain UUIDv7.
The Go output is unchanged. No generated model was edited by hand.

Failure-first tests observed the missing client, then six accepted inconsistent
accounting cases, absent recovery/progress methods and four unsupported matched
identities before their corrections. Preparation integration also reproduced the
canonical tenant UUID mismatch before regeneration. No failed assertion was removed.

Local validation passed38 SDK cases;95 cases across the SDK, preparation/wire,
account request and preview-client suites. Commands: focused `pnpm --filter
@helivanta/api exec vitest run`, `tsc --noEmit`, scoped ESLint, Prettier,
`node scripts/generate-pharmacy-contract.mjs --check`,
`node scripts/generate-catalogue-import-validation.mjs --check`,
`actionlint .github/workflows/medicine-identity.yml`, and `git diff --check`.
Local Node26.14 differs from required Node24; focused hosted validation is pending.
No local application, database, container, Go test or build ran.

These transport tests mock only HTTP responses and establish client behavior,
including conformance to retained actual synthetic owner chunk/row/progress wires.
They do not prove browser orchestration, current production flag availability,
licensed/qualified content, normalization, review/sign-off, complete importer timing
or consequential effects/reconciliation. Migration0088 remains unapplied in
production; Domains01/02 remain incomplete.
