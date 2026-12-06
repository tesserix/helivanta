# Independent native suite evidence — 2026-12-07

Goal remains full Domain 01/02 delivery; neither domain is complete.

Native runs [47667940976](https://github.com/tesserix/helivanta/actions/runs/47667940976)
and [47668122285](https://github.com/tesserix/helivanta/actions/runs/47668122285)
both passed the existing RET01-02A committed-signup-response-loss browser case.
Both failed the reviewer regression and licence restart suites. Their overall
acceptance remains failed. RET01-02B–F and the full current-account, independent
review and supported-model matrices remain open. Candidate and actual runtime
image/source metadata, private cleanup and earlier-attempt failures must stay
separate; a passing signup does not establish full native acceptance.

The second run exposed that the collector retained only the newest private browser
attempt, which was the successful signup. Its known source coordinate was the
signup test declaration, not either failed suite's assertion. Read bounded browser
summaries from every retained attempt (at most 64) in chronological order, while
preserving the latest dependency summaries and per-suite exit results. Strip terminal
formatting before extracting only known source names and bounded line/column
numbers. Export no raw logs, selectors, messages, absolute paths, cookies or proof
values. Existing owner-only file/mode and no-symlink checks apply to every read.

Two regressions first failed on the absent earlier-browser summaries and coloured
coordinates. After correction all 22 focused diagnostic/evidence tests passed.
Ran Prettier and git diff --check; no local app, Go build/test, database or container
runtime was started.

Main CI [47669079388](https://github.com/tesserix/helivanta/actions/runs/47669079388)
reported one remaining gofmt issue in csv_test.go. The installed Go version is
1.27.4, matching hosted CI. Plain gofmt produced no diff; gofmt -s identified one
redundant byte-slice literal type. Applied that true one-line formatting correction
with gofmt -s, preserving the test bytes and assertion. Hosted lint remains the
verification gate; no cache problem is inferred from this formatter diagnostic.
