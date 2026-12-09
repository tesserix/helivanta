# Publication-only development Lambda

This stack deploys the real `cmd/outbox-lambda` binary behind alias `live`.
It creates no schedule, Function URL, public ingress or queue consumer. It must
remain unscheduled until actual consumer/retry/recovery acceptance is complete.
The request API and website remain separate unfinished application components.

Use only account `737498657979`, Mumbai `ap-south-1`, existing shared VPC
`vpc-0bdd0f13b1cb22fdd`, its three verified private subnets and product client
security group `sg-04bd446d22b9175eb`. Function concurrency one, memory 256 MiB,
150-second timeout, ARM64 and no provisioned capacity bound development cost.
No database connection exists while the function is idle; the handler closes
its single publication connection after each valid invocation.

The execution role may read only existing secret `helivanta/development/outbox`,
publish only to the product topic, use SNS's managed encryption key only via SNS
in the target account, and write its own seven-day log group. Lambda can manage
its VPC ENIs; an explicit source-function deny blocks EC2 SDK calls by the code.
There is no database-owner/master credential, arbitrary secret access, workload
assumption or other-product publish permission. Terraform reads secret metadata
only; values never enter Terraform or environment settings.

Inputs are a downloaded hosted ZIP path and its independently checked SHA256.
Do not point the deployment at a build directory. Verify the exact source run,
ZIP checksum, only `bootstrap` plus the pinned RDS CA, Linux ARM64 ELF metadata
and CA SHA256 before the private saved plan. Source `b361f905` passed hosted
application run `48241699402`; its publication ZIP SHA256 is
`3fa3a664bf39f64fc77d85a2db6619fd3ba0c9e79d9523018b1e32751dc18658`.

The test input `tests/not-a-deployment.txt` is deliberately not an executable or
ZIP. It is used only by mocked Terraform tests without AWS credentials and must
never be passed to a real deployment. Tests cover target account, private
subnets, single concurrency, architecture and changed artifact refusal.

The independently approved publication grant is already applied at ledger 411;
see [the execution record](../application/outbox/README.md). Never replay it.
A live invocation with invalid scheduler metadata must be rejected before any
secret retrieval or business event access. Do not send a valid scheduler event
before consumer acceptance: it can publish real committed events. Operator
privileges are not evidence of the eventual EventBridge-only invoke boundary.

The current stack deliberately creates no EventBridge permission or trigger.
When activation is ready, bind the exact named rule/account to the alias, bound
retry/age behavior and validate live publication, downstream effects, DLQ
recovery, freshness and workload-origin denial. Runtime preparation is not full
application or human sign-in acceptance.


## Live deployment verification, 9 December 2026

Infrastructure source `d62dfcae` applied a reviewed five-create plan (no
updates/replacements/deletes). The existing hosted `b361f905` ZIP above is live
as immutable version **1** and alias `live`. AWS confirms Active/Successful,
ARM64, 256 MiB, 150 seconds, the shared VPC and reserved concurrency one. The
post-apply Terraform plan returned 0 (no drift). Hosted infrastructure check
`48244636851` passed.

An invocation of alias `live` with invalid scheduler metadata was rejected with
the expected static refusal. No valid schedule event was sent, no business
publication was tested, and there are no event-source mappings or EventBridge
rules targeting this alias. This verifies the negative invocation path; it is
not positive publisher or application acceptance. Private plan/apply/probe
reports are under
`~/.local/state/tesserix-parallel-dev/2026-12-09/helivanta-outbox-lambda/`.
