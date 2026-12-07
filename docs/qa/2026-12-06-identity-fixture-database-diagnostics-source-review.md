# Isolated identity fixture database diagnostics source review

The SDK replacement changes from `78129ace21fe` to `ad59dfeebeef`.
The module dependency manifest is byte-identical. The complete source diff is
limited to customer email-proof ordering and its tests/ADR, plus the isolated
identity fixture's database tracer, tests and pool-constructor wiring.

The customer/staff wire contracts, identity-projection implementation and native
organization verifier are byte-identical. No Staff MFA implementation changes
are present. The nine Workforce MFA route reviews retain their classifications,
exact resource scope, independent reviewer/native-proof requirements and all
outstanding runtime obligations. Their whole-file dependency pins are refreshed
after that source comparison; this is not new runtime acceptance.

The tracer is compiled only with `identityfixture`, inside the existing guarded
local-runtime command. It observes pool acquisition and query completion without
changing SQL, pool limits, deadlines, authorization or retry behavior. Active
caller failures emit only a fixed message, acquisition/query stage, an allowlisted
cause, a shaped PostgreSQL SQLSTATE and the logger's event time. SQL, arguments,
DSNs, identities, credentials and raw error strings are excluded. Ordinary missing
rows and abandoned callers produce no new diagnostic event.

Hosted test-first evidence: the initial fixture contract test failed for missing
diagnostics in job `145879490306`; the implemented fixture passed contracts and
PostgreSQL-backed Go quality in run `47585998174`. The safe consumer filter failed
its new contract in focused run `47586189510` (eight existing tests passed), then
passed focused run `47586763698`. The exact tested filter files are promoted;
the temporary focused-test workflow is not part of the consumer change.

The CI collector emits its bounded, validated metadata in every run so an
intermittent identity read failure remains observable even when a flow recovers.
This adds no raw-log output path. Root cause of the two retained E2E failures is
not established. Native signup interruption cases remain open in story #2071;
these diagnostics do not activate a release or establish live native acceptance.
