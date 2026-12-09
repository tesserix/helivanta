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


## Live infrastructure verification, 9 December 2026

The initial source `b361f905` created the transport but AWS rejected the topic
policy's `sns:*` TLS-deny action. Source `54c37dc8` replaced it with supported
explicit publish/subscribe actions, added a regression assertion, and applied
the reviewed one-policy create. Final Terraform plan returned 0 (no drift).
Read-only AWS metadata independently verified all 76 delivery queues, 76 DLQs,
76 exact-subject/raw subscriptions, encryption, retention, visibility and source
policies. A synthetic unmatched-subject publication from the SSO operator was
rejected by explicit resource-policy deny. No business event was published.

Private evidence is under
`~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-messaging/`, including
the original failure, corrected saved plan/apply, post-plan, complete metadata
report and negative publisher probe. Live delivery and downstream effects
remain pending; resource creation does not implement the consumers.
