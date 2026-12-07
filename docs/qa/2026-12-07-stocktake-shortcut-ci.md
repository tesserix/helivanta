# Stocktake dashboard fixture repair

Main5f62d6e1 broad CI47837802356 passed lint/format/type checks, then failed all five
`stocktake-work-shortcut.test.tsx` cases. The test mounts the actual Dashboard,
whose verified-workspace gate correctly refuses business shortcuts while the
server-owned Workforce workspace context is missing. The fixture had no response
for `/workforce/workspace-context`; this was not a release-provider cache issue.

Local reproduction produced5/5 failures before the change. Added only that missing
account/tenant-bound fixture response, using the pharmacy kind for independent work
and hospital kind for the hospital continuation case. Runtime gates, permissions,
directory data, expected baseline availability and all assertions are unchanged.
The fixture still refuses unexpected requests and does not enable general Stock.

Local affected/adjacent run:3 files/27 cases passed, including account transition,
failed directory refresh, no-duty, continued hospital/independent duty and dashboard
workspace/release guards. Scoped ESLint, formatting and diff checks passed. Local
Node26.14 differs from required Node24; hosted focused web validation is separate.
No application, database, container runtime, local build or release flag was started
or changed. No production deployment is needed for this test-only correction.

The broader Domains01/02 and catalogue-validation candidate remain unfinished.
