# Faster Go CI (#1962)

Issue: #1962. Slice 1 of 3; the other two slices are listed below.

## Measured

PR run 47430738416: `go-test` shards ran 36, 37 and 49 min. Package time was 1766s, 1696s and 2266s; `internal/globalapi` alone took 1622s, so no package-granular shard count could finish below about 27 min.

## Change

- `coverage-gate.sh` splits any package heavier than `COVERAGE_SPLIT_TARGET` (400s, from `coverage-shard-weights.txt`) into `ceil(weight/target)` parts by test name. Parts use the compiler's own `go test -list` order, partitioned by position, and run with an anchored `-run`.
- The merged check fails unless every unsplit package, every part, and every top-level test of a split package ran exactly once, and the shards agree on each package's test count.
- Coverage basis is unchanged: same `-race -coverpkg=./...`, same profile merge, same 70% floor.
- CI runs six shards. Weights are refreshed from run 47430738416; simulated load is 963-964s per shard.

## Not covered by this slice

- Narrowing `-coverpkg` or separating race from coverage: changes the coverage basis and needs its own proof.
- Merge queue to drop the duplicate main run: changes the release flow.
- Sharding web and e2e (about 28-32 min): the next floor once Go is under 25 min.

## Acceptance

Critical path of at most 25 min on three runs, floor and race unchanged. Measured results are recorded on the PR.
