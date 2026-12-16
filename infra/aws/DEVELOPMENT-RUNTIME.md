# Helivanta development start and stop

Open this repository's **Actions → Development start / stop → Run workflow**.
Use the default branch and choose `start`, `stop`, or `status`. Each repository
controls only its own resources in AWS development account `737498657979`,
region `ap-south-1`. Co-parenting has no scheduled shutdown.

The workflow requests shutdown at **1:07 AM Sydney time**, with two hourly
attempts around the AEST/AEDT UTC offsets (`7 14-16 * * *`). The controller
permits scheduled stops only from 1 AM until 7 AM in `Australia/Sydney`,
including daylight saving. Delayed daytime runs return a skipped result without
changing AWS. GitHub may delay or drop all attempts, so this is best-effort,
not an exact-time shutdown guarantee. Manual start, stop and status remain
available. There is no automatic start. `DEV_AUTO_SHUTDOWN=false` pauses
scheduled stops. Co-parenting, the blog and AWS foundation are excluded from sleep controls.

## What changes

Targets are declared in [dev-runtime.json](dev-runtime.json). Stop saves a
recovery snapshot, blocks the selected Lambda invocations with zero reserved
concurrency, suspends ECS autoscaling, and scales this product's ECS services
to zero. Start restores the saved autoscaling settings, waits for ECS stability,
then restores each Lambda's exact previous reservation, including unreserved
functions. Helivanta has no ECS service to stop; its four Lambdas are throttled.

Static and cached pages may remain visible while APIs are stopped. Mark8ly mail,
queue subscribers, revalidation seeders and alerts remain available to preserve
accepted messages. Shared RDS, NAT, ALB, DNS, Cognito, buckets, queues, databases,
backups and credentials remain intact. Their fixed costs continue. Accepted
in-flight requests may finish; newly throttled HTTP requests fail until start.
Suspending the Helivanta outbox defers publication from its durable database.

## Recovery and concurrency

Recovery metadata is stored as a non-secret standard SSM String at
`/platform/development-runtime/helivanta`. It contains only names and original
capacity settings, never application secrets. GitHub serializes controls per
repository; Mark8ly and Roamie use their existing deployment concurrency group.
A deployment may wake or replace resources. Re-run stop afterward if needed.

A partial failure leaves a `stopping` or `starting` checkpoint and retains the
original limits. Fix the reported AWS error and rerun the same action. Repeated
stop does not overwrite the original limits with zeros. Start skips functions
that a later deployment deleted. A subsequent stop discovers new functions.
If a target prefix, ECS cluster or autoscaling target is replaced, update its
manifest and foundation's exact IAM resource allowlist together.

The `status` action reads current Lambda reservations and ECS counts. Its
checkpoint describes the last workflow operation. Start without a saved stop
does not guess limits or alter a runtime stopped outside this workflow.

## Access and verification

The workflow uses GitHub OIDC with dedicated role
`github-development-runtime-helivanta`, not the administrator deployment role.
Its `development-runtime` GitHub environment permits only the main branch.
The AWS role and policy are owned by
`tesserix/aws-foundation/shared/development/runtime-control`.

Local checks:

```sh
node --check infra/aws/scripts/dev-runtime.mjs
node --test infra/aws/scripts/dev-runtime.test.mjs
actionlint .github/workflows/dev-sleep.yml
```

Live status is read-only. Run it only using the verified development identity:

```sh
AWS_PROFILE=tesserix-development node infra/aws/scripts/dev-runtime.mjs status
```

The new workflow must be committed and present on the default branch before
GitHub can schedule or dispatch it. Read-only discovery and IAM simulation do
not prove a hosted OIDC login or a real stop/start. Use the workflow run summary
and current AWS observations to confirm a requested change completed.
