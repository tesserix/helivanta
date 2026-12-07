# Published catalogue snapshots for all-row validation

Development branch only; no new source data, release flags or migrations applied
in production. The method serves the pending bounded processing consumer. Full
Domain01/02 and all-row processing/review/commit are still incomplete.

[RED47845964495](https://github.com/tesserix/helivanta/actions/runs/47845964495)
on76856b55 reproduced the missing snapshot interface through the actual Drug Master
owner. The implementation refactors existing search into one transaction helper;
public search keeps its existing validation, ranking, filters and truncation.

Candidate47847423323 on91fe6c45 passed ordered-query/single-connection behavior but
found fixture assumptions: a missing owner dependency intentionally returns nil,
and publishing an identical pack retains original pack provenance. Tests now keep
that nil boundary and change the synthetic manufacturer's value to exercise a real
new pack version, at the current India effective date. Publication blocking is
observed through the waiting advisory lock in the actual database.

[GREEN47848726615](https://github.com/tesserix/helivanta/actions/runs/47848726615)
on7d506745 passed all three snapshot tests, the full Drug Master suite108.606s,
source reference wire tests and privileged-pool architecture checks. It covers
ordered GTIN/name/empty results; the India date/source fingerprint; no-data and
invalid-bound refusal; cancellation and consumer errors; one source connection
including a nested current-product guard; actual blocked publication; and a new
publication changing the fingerprint and returned pack provenance. Existing
published search, composition, filters, fuzzy ranking, role boundaries and query
plans/latency regressions passed. Actual logs/cache restoration were inspected.

No local Go compile/test/build, database, application or container runtime ran.
The source returns published reviewed data; this is not evidence of licensed
production content, qualified pharmacist authority or clinical/regulatory approval.

Manifest contract documentation check47844207373 also passed on7389446a. The next
processing regression first hit an incorrect scan-contract import in47849149882;
that compile error was corrected before evaluating missing-handler behavior.
Corrected owner run47849784254 reached the intended behavioral RED: the actual
101-row fixture returned404 rather than201 at the missing chunk endpoint. Manifest
behavior remains covered; chunk processing/progress/report routes are not yet
implemented. Do not report this intentionally failing development head as green. The detailed next implementation is
[recorded here](../superpowers/plans/2026-12-07-catalogue-validation-processing.md).

Independent main-branch CI follow-up: fixed the stale verified-workspace fixture
as a62b70c4; local3 files/27 tests passed. Focused hosted stocktake web47848325481 passed on exacta62b70c4; actual logs/cache
restoration were inspected. That main correction is merged into this development
branch as well. No runtime gate was relaxed and this test-only change needs no
production deployment. Main's broader CI remains separate; no overall green is
claimed while pending.
