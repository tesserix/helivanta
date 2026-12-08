# Shared AWS development continuation

The owner's latest request is to deploy a fresh Helivanta application to
`https://dev.helivanta.app` after Roamie, sharing the existing development VPC
and RDS with Mark8ly and Roamie. Legacy Helivanta resources remain retired.
No production patient/staff data copy is authorized.

## Applied shared foundation

Foundation source: `tesserix/aws-foundation` commit `c8f54e2097479884c1610b0651b404f173142a97`.
Hosted infrastructure checks passed in run `48065271747`.

- Account/profile: `737498657979` / `tesserix-development`; region `ap-south-1`.
- VPC: `vpc-0bdd0f13b1cb22fdd`.
- RDS: `development-shared-postgres`, immutable resource `db-3JVMXNZ43HN2PRVLUOVJWQSAQU`.
- Endpoint: `development-shared-postgres.cjyq4ycy6k97.ap-south-1.rds.amazonaws.com`.
- Helivanta client group: `sg-04bd446d22b9175eb`.
- Connection allocations: Mark8ly 20, Roamie 8, Helivanta 8.

Parallel and canonical metadata applies succeeded. The plan created one client
group and metadata, updated database ingress and budget metadata, and contained
no deletion/replacement or RDS/VPC lifecycle change. Private saved plans/logs:
`~/.local/state/tesserix-parallel-dev/2026-12-08/shared-client-cleanup/helivanta-reactivation.*`
and `canonical-contract/helivanta-client.*`. Never publish their raw contents.

## Application status

The application migration remains incomplete. The Go Global API streaming
adapter, private SigV4 owner transport and ingress role binding exist. No fresh
Helivanta owner Lambda, application DB/schema, Cognito pool or public dev edge
has been deployed by this continuation. DNS/TLS and a real browser-to-owner
journey remain unverified.

`events.NewSQSHandler` adds a bounded standard-queue consumer adapter with raw
SNS subject attributes, an exact queue/region/consumer binding, partial batch
failure responses, existing atomic inbox/effect handling, directed tenant scope
and required AfterCommit retries. It is source preparation, not a deployed bus.
The event envelope and registered subject/consumer manifest are unchanged.

Local validation on this slice: the first test failed for the missing SQS
constructor, then passed with the adapter. All `pkg/events` tests passed under
`go test -race -count=1 -timeout=5m ./pkg/events` using isolated PostgreSQL/NATS
containers. Focused SQS cases cover post-commit retry, conflicting duplicate,
transaction rollback, partial batch failure, foreign-source/malformed refusal
and directed destination isolation. `go vet ./pkg/events`, `go build ./pkg/events`,
`golangci-lint run ./pkg/events/...`, contract generation/check and workflow
`actionlint` passed. This is not live AWS SQS delivery acceptance.

Deployment must generate one queue/subscription/DLQ per durable consumer, enable
`ReportBatchItemFailures`, cap batch size at ten, set visibility timeout for the
Lambda timeout/retry budget, restrict queue publishing to the exact SNS topic,
and restrict function invocation to its intended operators/runtime. Event
metadata validation cannot authenticate an arbitrary direct Lambda invocation.
Retention/redrive/replay must preserve the inbox ledger's deduplication window;
do not deploy AWS queues whose retention exceeds that ledger's supported window.

Still required: bounded SNS outbox delivery, deployed event-source mappings,
audited DLQ recovery, authoritative revocation without ephemeral broadcasts,
Postgres authorization/flags, Cognito/onboarding, private S3/KMS and scanning,
seven workflow-family replacements, request-only owner boot and migrations/
workers split, Next.js hosting, DNS/TLS and end-to-end acceptance. Follow the
[component checklist](../deployment/2026-12-08-aws-application-migration.md).

Use local controlled synthetic fixtures and focused hosted checks. Keep protected
recovery assets and shared backend state. An ingress allocation or passing test
does not establish application, clinical or human sign-in acceptance.
