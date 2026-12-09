# Development outbox publication permission

Approved and applied on 9 December 2026. This is a separate named database migration, not a
request Lambda or application availability claim. The default operator uses
server-enforced read-only sessions and reads only target/schema/ACL metadata.

Target: account `737498657979`, Mumbai `ap-south-1`, shared RDS
`development-shared-postgres` (`db-3JVMXNZ43HN2PRVLUOVJWQSAQU`), product database
`helivanta_development`. The existing `helivanta_outbox_dispatcher` role retains
its one-connection ceiling; no credentials, logins, database roles, network,
feature flags, business records or other-product grants are changed.

Exact migration `0001_aws_outbox_publication`:

```sql
SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
GRANT SELECT, UPDATE ON TABLE public.outbox_events TO helivanta_outbox_dispatcher;
```

SQL SHA256:
`0bf8dc54692e6f58f3bc02525017cb98d6655b4f81ab01ac4e7a4c783a25d6c2`.
Before-checkpoint SHA256:
`b0b0deccd496cc71935e788d75c179e0f0fc25fa2701223a1b31f345d16bc351`.
The checkpoint moves from 410 to 411 ledger entries with 543 user relations.
It includes all 408 original migrations, release policy and the approved IAM
subject-discovery policy. Completed initialization/tasks must not be replayed.

The operator refuses a wrong digest before AWS access, unknown ledger entries,
repeat apply, an administrative or unbounded publisher, inherited memberships,
DDL rights, foreign table/column access, default grants and grant options. It
checks the complete checkpoint under the migration session lock and verifies
RLS/directed-provenance lints after applying the grant. Runtime independently
checks effective privileges using the actual publisher credential.

From `backend/`, with the existing approved SSM forwarding tunnel:

```sh
go run ./cmd/aws-dev-outbox --manifest-only
AWS_PROFILE=tesserix-development go run ./cmd/aws-dev-outbox
```

Only after the owner's named approval, build from clean reviewed source and run:

```sh
AWS_PROFILE=tesserix-development ./aws-dev-outbox --apply \
  --expect-schema=0bf8dc54692e6f58f3bc02525017cb98d6655b4f81ab01ac4e7a4c783a25d6c2
```

Keep the pre-apply catalog report, exact SQL/source revision and saved evidence
privately. Initial live read-only inspection passed: 410 entries, no outbox
SELECT/UPDATE, bounded role and no other access. Private reports are under
`~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-publication/`.
All inspection sessions and the SSM tunnel were closed afterward.

PostgreSQL 17.9 tests apply the real grant, authenticate the publisher through
the runtime capability probe, refuse foreign column privileges, grant options,
read-only application and repeated migration. Scratch-only REVOKE proves the
grant can be removed and the runtime then refuses. Live reversal is a separate
approved rollback: stop publication through its owning deployment first,
revoke these two grants, and preserve the applied ledger/evidence rather than
editing history or resetting the database.

The grant does not activate event publication. Real consumers, SNS delivery
horizon/idempotency, current authorization, workflow adapters, queue recovery
and alarms must pass before a scheduled publisher can be enabled. See the
[messaging stage](../../messaging/README.md).


## Verified live execution

The owner approved the exact SQL digest above. Clean-source artifact
`b361f905f467792d881b2e2e605a9b8e1d946427` (VCS modified=false), native SHA256
`f4f9072f52af235e8597a96cb6059286d26a10f4d5998c7c990db94d09fcfa96`, applied
successfully after a fresh read-only 410-entry checkpoint check. Independent
post-apply read-only inspection confirms 411 entries, both intended grants,
bounded role and no other access. RLS/directed-provenance lints passed, with
543 relations unchanged. The database pools and SSM tunnel are closed. The
completed checkpoint must not be replayed.

Private safe reports: `before-approved-grant.json`, `approved-grant.json` and
`after-approved-grant-read-only.json` in the evidence directory above. Hosted
application `48241699402`, database `48241699503` and infrastructure
`48241699403` checks passed for the source revision. This grant does not start
a scheduled publisher or make the application available.
