# Template reader and production rollout — 2026-12-06

## Verified production revision

- Revision: `d624bfee272d645c20d034d4d44b341edfed4b08`.
- Signed images: run 47636023564; both build/sign jobs completed successfully.
- Deploy selector advanced normally (no force) after both image jobs passed;
  the equivalent Actions step was still queued. Production environment approved
  under the owner's explicit rollout instruction. Release run 47636103795 then
  completed the existing digest/revision/signer verification and advanced
  `release/prod`. No protected key was exposed or replaced.
- Target: project `tesseracthub-480811`, cluster `tesseract-prod-in-gke`, application
  namespace `helivanta`, Kargo project namespace `kargo-helivanta`, stage `prod`.
- Kargo's last promotion succeeded. API generation/observed 313/313, Global API
  132/132 and shell 288/288 each had 2 updated, ready and available replicas of 2.
  All three deployment image specifications match the exact requested revision.
- Migration job created 2026-12-06T11:32:23Z succeeded once on the API image digest
  `7608b6081e15e89a52f1c7185ee43b3970dc22597d907428c2c47194b5ca8f03`.
  Shell digest: `f60f0336c709808486bde408f308a692ff30564928c2b97bc3ae23d8e3ba1f38`.
- Evidence came from workflow/job state, `kubectl get stage`, deployment
  generation/replica/image fields and the migration job. No real tenant records,
  contacts, kubeconfig, tokens or environment values are included here.

This proves that revision's deployment, not the later main revisions, full native
onboarding, professional policy, clinical eligibility or complete domain acceptance.
The repository was verified public and remains public. Feature desired values,
independent review and source-rights/operating approvals were not overridden.

## Template reader

The existing catalogue page now contains a separately classified `pharmacy.templates`
panel bound to canonical `unreleased` availability. It fetches only after matching
current account, parent catalogue availability and current read permission. Its
private queries include tenant/subject/pharmacy/outlet and are removed on unmount.
It supports bounded discovery, version paging, original requirement descriptions
and recorded reasons/accounts/times; it does not calculate clinical eligibility,
select brands or convert issue units into dose units.

Feature-off, transition, mismatched account and permission withdrawal unmount
private data. Refreshing hides previous detail facts; a scope refusal hides the
whole workspace. Recheck obtains a fresh authorized collection and clears old
selection/cache before restoring access. Late old-version or old-outlet responses
cannot replace the current view. Unavailable data is not rendered as an empty
collection. Account labels use the existing privacy-aware account-name component.

All 15 reader cases plus the 9 existing catalogue cases passed (24 total), along
with shell `tsc --noEmit`, scoped ESLint, formatting and diff checks. These were
hermetic local component/static checks on Node 26, not a Next/application build or
live browser run. Hosted Node 24 and enabled-feature browser acceptance remain.
Creation/editing and durable uncertain-command UI recovery are still required.

Copied current API metadata from contractdocs artifact 15985400536, run
47642924897: generation/check succeeded before the stale committed-output diff.
No current route/migration metadata was hand-authored. Dependent Staff inventory
and canonical release checks are rerun locally; these do not prove payload or
runtime authority acceptance. No further API/schema/migration change is introduced
by this UI integration.
