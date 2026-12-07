# Pharmacy proposal release — 7 December 2026

Production revision `229128816da4d164fa2b5e41311577acd640bbe3` was explicitly
approved by the user with migrations0084–0087 and deployed through
[Release47805700769](https://github.com/tesserix/helivanta/actions/runs/47805700769).
No feature availability or professional authority was enabled by that approval.
The proposal APIs and panel initially remained canonically `unreleased`; the
subsequent user-requested activation is recorded below.

The target was namespace `helivanta` in project `tesseracthub-480811`, context
`gke_tesseracthub-480811_asia-south1_tesseract-prod-in-gke`. Read-only discovery
verified the active operator credentials and the previous354f74ea runtime before
approval. The superseded pending782d7e36 request was cancelled without rollout.

## Signed release and runtime observations

The release script verified both images' exact revision and main-workflow
signatures before advancing `release/prod` at11:05:28 UTC:

| Image           | Approved digest                                                           |
| --------------- | ------------------------------------------------------------------------- |
| API and workers | `sha256:b0d43ecc39916ed3535bed886670d4922c19665e38dbfd14928699d4627f9e5f` |
| Shell           | `sha256:9d0965a13781aa1a29af6b0c784132ca79949f837c2bcf87bbef5fd445ad18e3` |

Kargo Freight `233cce90b2ab4abb15bdba05a3a8087cd35562ec` pins that revision,
both digests and chart revision `3fbe72f728879570181b20c68657a4fcacc06666`.
Promotion `prod.01m98306t7pyx098zv5efv96d8.233cce9` succeeded. The migration job
used the approved API digest, logged `migrations applied` at11:08:18 UTC and
completed at11:08:33. The Freight entered prod at11:08:52 and was verified at
11:12:21. Kargo then reported Ready=true, Healthy and Freight verified.

API, Global API, Shell, Document worker, Emergency worker, Pharmacy evidence
worker and Supply evidence worker each reached desired/updated/ready2/2/2 on 22912881. Actual pod image IDs matched the approved digests:12/12 API/worker
containers and2/2 Shell containers ready, with zero restarts. All three application
Argo resources were Synced/Healthy with successful operations. During normal
rollout API briefly had one ready replica before reaching two; no rollback or
imperative workload change was performed. The public login flow at
`https://helivanta.app/login` returned final HTTP200 after its canonical redirect.

## Validation and limits

[Focused owner run47805538149](https://github.com/tesserix/helivanta/actions/runs/47805538149)
on exact22912881 passed real owner/Global API, strict input, Unicode HTTP/SQL,
races, audit rollback, RLS/immutability, mapping retirement, editor-loss/read-
revocation, source withdrawal, populated0086-to0087 upgrade and retained receipt
recovery. Reorder/eight hospital-seal cases, the complete architecture package and
scoped golangci-lint passed. Actual logs and restored caches were inspected.

[Web run47802583741](https://github.com/tesserix/helivanta/actions/runs/47802583741)
on2541132b passed206 SDK/account and53 browser/controller/component tests,
generators, no-emit checks and scoped lint. Application/package/contract sources
are byte-identical through22912881. The final actual hosted contract artifacts
were applied verbatim; the0087 SQL digest changed after its Unicode correction.
Regenerated Staff inventory/check records1409 surfaces and1239 unclassified;
four proposal surfaces are source-reviewed, with runtime obligations retained.

[Native signup/licence acceptance](../../qa/retail01/native-recovery-20261207/README.md)
passed onf6a9dbb9 with verified cleanup. The native row-proposal browser journey
has not been exercised; component, SDK and real routed-owner proofs are separate.
Production business UI/Global API acceptance for the unreleased proposal feature
was not run. No release flag or temporary professional grant was changed.
Full Domains01/02, licensed source rights, qualified content acceptance and the
remaining importer matching/normalization/review/sign-off/commit/reconciliation
work remain incomplete. Synthetic records establish none of those approvals.

Migration0087 appends immutable evidence and preserves prior operating/hospital
seals. It has no evidence-erasing down migration. No rollback was attempted;
future roll-forward, rollback or activation requires its own authorized scope.

## Dedicated proposal activation — 12:05 UTC

The user subsequently requested release of the proposal feature. Signed revision
`526cf34a400aacb9ba4937eb13a309fda75b9aa7` was published by
[Images47814914012](https://github.com/tesserix/helivanta/actions/runs/47814914012)
and approved through
[Release47815086210](https://github.com/tesserix/helivanta/actions/runs/47815086210).
The release script verified both signatures and advanced `release/prod` at12:00:27.
This introduced no migration beyond the previously approved0084–0087. The normal
migration check logged `migrations applied` at12:03:46 and completed at12:03:51.

| Image | Released digest |
| --- | --- |
| API and workers | `sha256:4dbbfd703edc9bc332aca35aadb01e51683a06d23b0278ccb9d939d06fdf7c03` |
| Shell | `sha256:07c1e78549875f4f2c8f087c467327c401a5d5ab3aa3008e3937c67207864859` |

Kargo Freight `e01ce7f106de156ae644520e004f4e6593ef3679`, promotion
`prod.01m9862p06jhskz9anh2kc92vy.e01ce7f`, retained chart pin
`3fbe72f728879570181b20c68657a4fcacc06666` and verified at12:05:36.
All seven deployments reached desired/updated/ready2/2/2; actual image IDs matched
the approved digests for12/12 API/worker and2/2 Shell containers, zero restarts.
The three application Argo resources were Synced/Healthy.

[GitOps PR1791](https://github.com/tesserix/tesserix-k8s/pull/1791) merged as
`feede382dbb00f0e60c9d9e0b99f96592fd876ef`. The owning onboarding Application
reconciled its ConfigMap after an Argo refresh request; no provider or workload
override was applied. The12:05 scheduled catalogue job reported `created:1`,
`preserved:27`, policy `2026-12-07.pharmacy-catalogue-proposals.v1`.
Both repositories remained public.

Console enabled only `helivanta.release.pharmacy_catalogue_proposals` through
confirmed command `cd8032aa-87ea-4066-9a55-40c2cff89fac` at12:05 UTC, with the
release/run reference and user-request reason. A subsequent refresh showed the
flag on and **Available**,28 definitions and the matching policy. Existing desired
values, including old pilot values, were preserved. Broad Catalogue/Stock were
not released by this change; their expired pilot policies remain enforced.
The12:10 scheduled reconciliation then reported `created:0`, `preserved:28`
under the same policy. Console continued to show the proposal switch on and
Available after that reconciliation.

Live browser verification used the existing synthetic Test Pharmacy/Test Owner
session and selected synthetic QA outlet. Both direct navigation and the
PharmaConnect Inventory navigation displayed **Catalogue proposals**. The page
showed source preparation controls and successfully loaded the empty retained
source history. No source was uploaded, medicine proposed, professional grant
added or stock changed. The complete native upload/preview/selection/recovery
journey, live foreign-scope denial and independent reader session were not run;
hosted API/component proofs do not stand in for those checks.

Exact-revision hosted
[owner47814951777](https://github.com/tesserix/helivanta/actions/runs/47814951777)
passed routed candidate lookup, original-actor/scope and audit/cutoff cases,
populated migration recovery, release dependency evaluation, existing hospital
seals, architecture and scoped lint. Actual logs showed restored Go caches.
[Web47814956891](https://github.com/tesserix/helivanta/actions/runs/47814956891)
passed206 SDK/account and163 component/controller cases, canonical generators,
API/Shell no-emit checks and scoped lint; pnpm cache restoration was verified.
The actual hosted route references were applied verbatim before release; the
Staff inventory now records1410 surfaces and1239 unclassified. Full Domains01/02,
licensed/qualified data acceptance and importer completion remain unfinished.

## Exact staged price concerns — 13:15 UTC

Under the user's continuing Domain01/02 main-delivery authorization,
[Release47827190294](https://github.com/tesserix/helivanta/actions/runs/47827190294)
deployed signed `d9611479291ca2110ee9bd0ac0f7e2d9a6ab2ea9` from
[Images47826259982](https://github.com/tesserix/helivanta/actions/runs/47826259982).
New previews retain explicit concerns for missing, fractional/formatted,
out-of-bound or non-scalar mapped minor-unit prices. Original raw values and
immutable receipts remain; no price, stock or financial effect is created.
See [validation evidence](../../qa/2026-12-07-catalogue-staged-prices.md).

| Image | Verified digest |
| --- | --- |
| API and workers | `sha256:ee59e9cbf72d775b9e0827cfaf6fea8a184267ee7617556684bcd75c8e9c6fbc` |
| Shell | `sha256:d9465c5814c58e7e7012ae44c6ba703d2aca7e444480bd01f06787186c2d8ee6` |

Freight `9a6f0d7e32d9b214d134a6574c132997fefc098a`, promotion
`prod.01m98a2xphcs4kg260psav77n1.9a6f0d7`, retained the existing chart pin.
Kargo became Healthy/Ready/Verified at13:15:53 UTC. All seven deployments were
desired/updated/ready2/2/2;12/12 API/worker and2/2 Shell containers matched actual
approved image IDs and were ready with zero restarts. Public login returned200.

No SQL migration or migration registration changed. The routine migrator logged
`migrations applied` at13:13:07 and completed at13:13:22; no new migration was
introduced. No provider value changed; the13:15 scheduled catalogue reconciliation
reported `created:0`, `preserved:28` under the unchanged proposal policy.
Both repositories were verified public before release. No rollback or imperative
workload edit was performed. Production source/price writes were not exercised;
qualified content, complete importer sign-off/commit/reconciliation and full
Domain01/02 acceptance remain open.


## Responsive proposal details — revision2f425a07

[Release47831737190](https://github.com/tesserix/helivanta/actions/runs/47831737190)
succeeded for signed `2f425a0713c32180230c3491353959d3fa18ec12` from
[Images47830432363](https://github.com/tesserix/helivanta/actions/runs/47830432363).
The selected proposal now fits narrow screens and receives/restores keyboard focus.
Exact-revision hosted browser and web checks passed; see the
[browser evidence](../../qa/2026-12-07-catalogue-proposal-browser.md).

| Image | Verified running digest |
| --- | --- |
| API and workers | `sha256:eb06443df7b9a65f96eaf7e055ba0c07f3548fa0e102f8dc17b6f60014c2f10f` |
| Shell | `sha256:9c45ae276272b38c7df1d8245002e2765a409de316213ca2b31e56abe21b1ac1` |

Freight `e7e4a3078692d898f4c0112bca1666cc88007039`, promotion
`prod.01m98bntccs9e8f93qxsq8rtn1.e7e4a30`, retained the existing chart pin.
Kargo became Healthy/Ready/Verified at13:42:25 UTC.
Read-only observation verified all seven deployments desired/updated/ready2/2/2,
and14 running containers ready with the approved actual image IDs and zero
restarts. Public login followed its redirect and returned200. The routine
migrator logged `migrations applied` at13:39:34 UTC and completed at13:39:36.
This revision adds no migration or flag change. Both repositories remain public.

Broad CI47830432352 was still pending at observation; no broad-CI success is
claimed. Production source writes were not exercised. Full Domain01/02 and the
remaining importer/source/qualified-review acceptance remain incomplete.


## Staged GTIN concerns — revision6903dcc8

[Release47835593841](https://github.com/tesserix/helivanta/actions/runs/47835593841)
succeeded for signed `6903dcc84fac9cea578e197e7c34ba8ca42f285d` from
[Images47834520884](https://github.com/tesserix/helivanta/actions/runs/47834520884).
New retained previews identify malformed or non-scalar mapped GTINs without
rewriting raw evidence. Blank GTINs still permit structured matching. No match,
review approval or product/stock effect is inferred. See
[GTIN evidence](../../qa/2026-12-07-catalogue-staged-gtin.md).

| Image | Approved digest |
| --- | --- |
| API and workers | `sha256:9ffc9e1cfaaf2ac64a1fa29cd13b1c7a5a51ecba7922cacf7a3b97f8ad21ba1a` |
| Shell | `sha256:5cf8ae8f7cc54b5cbd10bd1df616e3f7a3bf6f323961b2c73f912975011d778d` |

Freight `334a728f944f80b7ba9377ea7f5bd9c13eda616e`, promotion
`prod.01m98cxd3qmerspgfa5ckhg0z6.334a728`, retained the existing chart pin.
The routine migrator completed at14:02:17 UTC. No migration, route, schema shape,
permission or flag change was introduced. Both repositories were verified public.
Kargo became Healthy/Ready/Verified at14:04:43 UTC for the exact6903dcc8 freight.
All seven deployments were desired/updated/ready2/2/2. All14 running containers
matched the approved actual image IDs, were ready and had zero restarts. All three
Argo applications were Synced/Healthy. Public login followed its redirect to200.
The migrator logged `migrations applied` at14:02:03 UTC. No imperative workload
edit, rollback or production source command was performed.

Exact-revision focused input/contract and owner/Global API/seal/lint checks passed.
Broad CI47834520782 found script lint and a historical public-prose secret-scan
false positive. Correctione381871c passed local scoped lint/format,15 release tests,
syntax and full-history secret scanning. Its broad CI47836659386 was queued while
the earlier broad run continued. No broad-CI success is claimed. No production
source/GTIN write was exercised; full importer and Domain01/02 acceptance remain open.
