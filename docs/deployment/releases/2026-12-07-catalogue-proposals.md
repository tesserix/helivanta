# Pharmacy proposal release — 7 December 2026

Production revision `229128816da4d164fa2b5e41311577acd640bbe3` was explicitly
approved by the user with migrations0084–0087 and deployed through
[Release47805700769](https://github.com/tesserix/helivanta/actions/runs/47805700769).
No feature availability or professional authority was enabled by this approval.
The new proposal APIs and panel remain canonically `unreleased`.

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
