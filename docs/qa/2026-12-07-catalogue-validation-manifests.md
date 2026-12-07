# Durable validation manifest preparation

Candidate branch: `feat/catalogue-validation-manifests-20261207`.
This is the initial durable identity for the full #619/#2012 importer, not completed
all-row matching, review/sign-off, import effects or Domain01/02 acceptance.
Production remains on6903dcc8 with Catalogue proposals enabled. Migration0088 is
new, unapproved for production and not applied there. The new PUT/GET validation
routes are both compiled-unreleased. No flag or qualified-review authority changes.

The owner command binds the exact immutable preview/upload fingerprints, all
retained rows and original actor/outlet. Its historical receipt says `prepared`
and all initial processing counts are zero. It schedules no worker or row effect.
Canonical input/output live in `contracts/pharmacy.json`; Go/Zod are regenerated.
The [design](../superpowers/specs/2026-12-07-catalogue-validation.md) retains complete
processing, classification, non-drug/private, sign-off, atomic commit and recovery
requirements. Preparation alone is deliberately not an import-ready state.

## Failure-first evidence

- [Owner RED47838440377](https://github.com/tesserix/helivanta/actions/runs/47838440377)
  onac7d4ecb: actual scanned-source owner request returned404 rather than201.
- [Input RED47839275460](https://github.com/tesserix/helivanta/actions/runs/47839275460)
  on45912d57: duplicate/missing/null/unsafe versions were accepted by plain decoding.
  The existing strict object parser now requires only the two exact safe integers.
- Local SDK contract RED: a prepared receipt accepted fabricated processing counts.
  Canonical maxima now require zero; both SDK cases pass after regeneration.
- Candidate47840832360 on24fae753 passed initial manifest persistence/replay, SDK
  contracts and scoped lint, then failed the registered single-resource GET
  inventory. The exact endpoint now has a bounded-header rationale. Hosted
  `contractdocs` artifacts were copied byte-for-byte to committed references;
  generated release bindings explicitly keep both new routes unreleased.
- [Admission RED47842115833](https://github.com/tesserix/helivanta/actions/runs/47842115833)
  on06c59967: a valid direct insert control passed, but a different request hash
  could poison replay. Migration0088 now binds the hash to exact canonical version
  input. A fixture expectation was also corrected from403 to its intentional404
  for read-only outlet write admission; the guard itself was not weakened.

## Verification

[Input GREEN47840838171](https://github.com/tesserix/helivanta/actions/runs/47840838171)
on24fae753 passed the strict input matrix. Local two-case Vitest, API no-emit,
scoped ESLint, formatting, generators, actionlint and diff checks passed; local
Node26.14 differs from required Node24, so hosted verification is separate.

[Selection/authority GREEN47842121651](https://github.com/tesserix/helivanta/actions/runs/47842121651)
on06c59967 passed actual private proposal/replay history, release dependency and
compiled-unreleased checks, existing hospital/operating authority tamper tests and
architecture/collection registration checks. Actual logs and cache restoration
were inspected. Seven existing staff authority review hashes were renewed only
after checking their pinned declarations/routes were unchanged, or that their
registration file differed solely by the two separately gated additions. The
inventory remains1412 surfaces/1241 unclassified; this grants no new staff authority.

Final exactbcb6b926 [owner47842949715](https://github.com/tesserix/helivanta/actions/runs/47842949715)
passed its owner, SDK contract and scoped lint jobs. The overall run failed only
because the changed SQL constraint updated migration0088's generated digest;
the exact hosted `contractdocs` artifact was copied byte-for-byte. Documentation-only recheck47844207373 passed on7389446a. The owner job covers real Postgres/GCS/scanner owner persistence, identical command
and next-version races, immutable replay after later previews, audit refusal and
rollback, tenant/actor/outlet hiding, forced SQL isolation/immutability and forged
parent/count/hash/state rejection. Its valid SQL control must insert before a
forced rollback, so guard failures cannot masquerade as useful negative evidence.

No local Go compilation/test/build, application, database or container runtime was
started. These checks do not establish5000-row runtime budgets, a complete worker,
UI/Global API validation acceptance, licensed sources, qualified classifications,
clinical policy or live customer readiness. Complete processing remains next.

## Earlier production CI follow-up

Broad6903dcc8 run47834520782 completed with only the known script-lint and historical
public-prose secret-scan failures; its Go test shards, Go static checks and e2e passed.
Main5f62d6e1 run47837802356 is still running after the CI correction; its secret scan
passed. Overall broad-CI success is not yet claimed. No broad run was restarted
merely for an observation timeout.
