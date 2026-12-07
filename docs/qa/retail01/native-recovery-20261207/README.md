# Hosted native recovery acceptance — 7 December 2026

[Run47795359899](https://github.com/tesserix/helivanta/actions/runs/47795359899),
Helivanta revision `f6a9dbb98eb84b6df9c4c569c76f521a05a4d0a7`.
Related #2058/#2059/#2071/#2011. This is isolated hosted synthetic acceptance;
production and qualified professional/source acceptance remain separate.

The original two reviewer journeys passed. The licence race retained one decision
(200/409); both reviewers recovered that same decision after an actual API and
Global API restart. The seven native signup cases passed without automatic case
retries: lost signup response, lost committed email proof, foreign-owner receipt
denial, used email link, lost committed password proof, used password link and
paused provisioning. Exact original IAM/context/owner/profile/outlet assertions
remain; lost-proof login waits for the visible verified workspace overview.

The allowlisted [result](result.json) records one runtime attempt, exact candidate
runtime services, licence race/restart, reviewer and signup success and verified
cleanup. Actual Go/Node cache restoration and workflow logs were inspected.
Earlier failed runs and the bounded initialization diagnosis remain linked in
[the complete journal](../../2026-12-07-native-diagnostic-attempts.md).
Credentials, proof values and private runtime logs are excluded.

These three allowlisted images were visually reviewed. They show labelled TEST
fixtures, independent review required after clean scan, and the same approved
licence in both reviewer contexts after restart. The declared professional source
remains explicitly unverified; QA evidence grants no professional authority.
The images do not independently prove every API/audit or signup assertion; those
are exercised by the unchanged native cases and the accepted runtime evidence.

- [Maker: independent review remains required](maker-clean-evidence-and-independent-review-required.png).
- [Reviewer one: original approval after restart](reviewer-1-original-decision-after-restart.png).
- [Reviewer two: original approval after restart](reviewer-2-original-decision-after-restart.png).

Onboarding owner revision e6819635b2c3 is tree-identical to parent25201fa88f01.
[Owner PR71](https://github.com/tesserix/onboarding-service/pull/71) merged as
`8b36f08133df297a0cf5e8fc1c059edca52e3965`; its main CI47801982316 is green.
Helivanta's readiness changes and this evidence do not close either full domain.
