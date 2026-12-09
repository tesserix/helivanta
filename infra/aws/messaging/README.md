# Development event transport

This stage provisions the real encrypted SNS topic and one standard SQS queue,
DLQ and exact-subject subscription for each of the 76 durable consumers in the
[generated inventory](../../../docs/api/reference/inventory.json). The existing
contractdocs check binds that inventory to the owning Go registry. No manual
parallel consumer manifest is maintained.

Account `737498657979`, region `ap-south-1`, independent state key
`products/helivanta/development/messaging.tfstate` in the existing protected
backend. Shared networking, RDS and other products are untouched. Empty queues
have no compute allocation or Lambda polling; SNS/SQS/encryption are billed by
usage. There is no per-consumer always-running service.

The topic accepts publication only from the dedicated dispatcher role. Queues
accept sends only from that exact product topic/account, retain raw original
envelopes/subject attributes and refuse direct message injection. Topic and
queues encrypt at rest. The topic and delivery-queue policies require TLS for
workload access; DLQs retain their exact-source redrive allow policy. A queue can redrive
only into its own DLQ, after five receives. Queues/DLQs retain messages for 24
hours; consumer visibility is 900 seconds for a maximum 150-second Lambda with
zero batching window. Future mappings must use batches of at most ten and
`ReportBatchItemFailures`.

This stack creates **no publisher, schedule, event-source mapping or consumer
runtime**. Publication must remain off until all actual consumers and their
owner-side effects, AfterCommit retries, workflow transitions, IAM isolation,
queue failure alarms and audited replay are ready. OpenFGA-specific consumers
also need their database-owned replacements; allocating a queue does not
implement those handlers.

SNS may retry failed SQS delivery for much longer than the existing 48-hour
inbox ledger. Before publication activation, resolve that delivery horizon and
late/uncertain retry behavior against the ledger's pruning contract, including
expired/private payload handling. The HTTP-only SNS retry policy must not be
misrepresented as a configurable SQS retry bound. A 24-hour queue retention
setting alone does not solve late SNS delivery. No automatic DLQ replay is
created. Live delivery acceptance remains pending.

Local validation:

```sh
terraform init -backend=false -input=false -lockfile=readonly
terraform fmt -check -recursive
terraform validate
terraform test
```

Real deployment uses the existing SSO profile, a private saved plan and a
reviewed create-only resource summary. Never print raw state or protected
plans. Verify the active development account before apply. Never infer a
working application, sign-in or business delivery from queue creation.
