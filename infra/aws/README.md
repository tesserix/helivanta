# Helivanta shared AWS development migration

The owner subsequently requested a fresh Helivanta application on the shared dev
VPC/RDS, with its own Lambda runtime and `https://dev.helivanta.app`. The client
group and connection budget are applied. Application adapters/runtime and the
public application remain pending. Foundation has restored the dev DNS delegation
and verified it publicly; the service alias, certificate and real runtime remain
pending. Follow the [current continuation](../../docs/handoffs/2026-12-08-aws-development-continuation.md).

## Retired legacy platform and retained recovery assets

The owner explicitly requested deleting the legacy Helivanta AWS development
resources on 8 December 2026. The dedicated RDS, runtime/database security
groups, empty document buckets, empty ECR repositories and database log groups
were removed through the owning Terraform state. No AWS runtime was deployed.

`development/` now owns recovery material only: the protected encrypted source
snapshot `helivanta-development-retirement-20261208`, storage KMS key and alias.
The additional final snapshot is `helivanta-development-final`. The immutable
retired database ID is `db-WCLJA66UK636ITMBQ23MAFBO5M`.

The foundation repository owns the shared VPC/RDS and the shared state backend.
The obsolete product bootstrap configuration was removed to prevent a second
owner or accidental teardown of state used by other products. Public dev DNS
retirement is represented in the foundation's product DNS state. Production
and GCP workloads are outside this cleanup.

Private state/configuration captures and the reviewed plans are under
`~/.local/state/tesserix-parallel-dev/2026-12-08/helivanta-retirement/`.
The three document buckets had zero versions/delete markers and all three image
repositories were empty before deletion. Recovery snapshots require the retained
storage KMS key `ccbc5794-bbdd-4796-8786-31c8bce86a67`.

Checks:

```sh
terraform -chdir=infra/aws/development init -backend=false -input=false
terraform -chdir=infra/aws/development validate
terraform -chdir=infra/aws/development test
```

The AWS infrastructure workflow validates this recovery-only stack. Any future
AWS development runtime must use the foundation-owned shared VPC/RDS and its
product isolation contract, with separately reviewed application adapters.
Local development builds/tests and direct verified dev deployment remain
owner-authorized; named destructive-action approvals still apply.
